package api

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/getkin/kin-openapi/openapi3filter"
	"github.com/getkin/kin-openapi/routers"
	"github.com/go-chi/httplog/v3"
	nethttpmiddleware "github.com/oapi-codegen/nethttp-middleware"

	"github.com/zontiqlabs/tourgarden/internal/db"
)

// Security scheme names in the contract.
const (
	schemeMaster  = "MasterKey"
	schemeTenant  = "TenantKey"
	schemeInbound = "InboundEmailKey"
)

// maxBodySize is the largest request body: a raw email (the contract allows 10 MB).
const maxBodySize = 10 << 20

func init() {
	// Raw emails are validated as files: this makes the validator check their Content-Type.
	openapi3filter.RegisterBodyDecoder("message/rfc822", openapi3filter.FileBodyDecoder)
}

// authState carries what authentication found. The validator calls authenticate but cannot change the
// request context, so withAuthState puts an empty authState in it beforehand and authenticate fills it.
type authState struct {
	tenant *db.Tenant
	err    error // a failure to check the key, as opposed to a wrong key
}

type authStateKey struct{}

func withAuthState(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), authStateKey{}, &authState{})))
	})
}

func authStateFrom(ctx context.Context) *authState {
	s, _ := ctx.Value(authStateKey{}).(*authState)
	return s
}

// tenantFrom returns the tenant of the request's tenant key. Only operations secured by TenantKey have one.
func tenantFrom(ctx context.Context) db.Tenant {
	s := authStateFrom(ctx)
	if s == nil || s.tenant == nil {
		panic("no tenant in context: operation is not secured by TenantKey")
	}
	return *s.tenant
}

var errInvalidKey = errors.New("invalid key")

// newValidator returns middleware that checks every request against the contract before the
// generated handler sees it: the route must exist (404/405), the key must be valid for the
// operation (401), and the request must match its parameters and body (400, 413).
func newValidator(store *db.Store, masterKey, inboundEmailKey string, log *slog.Logger) (func(http.Handler) http.Handler, error) {
	spec, err := GetSwagger()
	if err != nil {
		return nil, fmt.Errorf("load embedded spec: %w", err)
	}

	authenticate := func(ctx context.Context, input *openapi3filter.AuthenticationInput) error {
		r := input.RequestValidationInput.Request
		key, ok := bearerToken(r)
		if !ok {
			return errInvalidKey
		}
		switch input.SecuritySchemeName {
		case schemeMaster:
			if subtle.ConstantTimeCompare([]byte(key), []byte(masterKey)) == 1 {
				return nil
			}
		case schemeInbound:
			if subtle.ConstantTimeCompare([]byte(key), []byte(inboundEmailKey)) == 1 {
				return nil
			}
		case schemeTenant:
			state := authStateFrom(r.Context())
			tenant, err := store.GetTenantByKeyHash(ctx, hashKey(key))
			if err != nil && !db.IsNotFound(err) {
				state.err = err
				return err
			}
			if err == nil && !tenant.Disabled {
				state.tenant = &tenant
				return nil
			}
		}
		return errInvalidKey
	}

	return nethttpmiddleware.OapiRequestValidatorWithOptions(spec, &nethttpmiddleware.Options{
		Options:              openapi3filter.Options{AuthenticationFunc: authenticate},
		DoNotValidateServers: true,
		ErrorHandlerWithOpts: func(ctx context.Context, err error, w http.ResponseWriter, r *http.Request, opts nethttpmiddleware.ErrorHandlerOpts) {
			writeValidationError(ctx, err, w, r, opts, log)
		},
	}), nil
}

func writeValidationError(ctx context.Context, err error, w http.ResponseWriter, r *http.Request,
	opts nethttpmiddleware.ErrorHandlerOpts, log *slog.Logger,
) {
	if state := authStateFrom(ctx); state != nil && state.err != nil {
		httplog.SetError(ctx, state.err)
		writeProblem(w, http.StatusInternalServerError, "")
		return
	}
	var maxErr *http.MaxBytesError
	if errors.As(err, &maxErr) {
		writeProblem(w, http.StatusRequestEntityTooLarge, fmt.Sprintf("The body is larger than %d bytes.", maxErr.Limit))
		return
	}
	var secErr *openapi3filter.SecurityRequirementsError
	if errors.As(err, &secErr) {
		w.Header().Set("WWW-Authenticate", "Bearer")
		writeProblem(w, http.StatusUnauthorized, "The key is missing or not valid for this request.")
		return
	}
	if opts.MatchedRoute == nil {
		// The router returns new RouteError values, so they are told apart by their reason.
		var routeErr *routers.RouteError
		if errors.As(err, &routeErr) && routeErr.Reason == routers.ErrMethodNotAllowed.Error() {
			writeProblem(w, http.StatusMethodNotAllowed, "")
			return
		}
		writeProblem(w, http.StatusNotFound, "")
		return
	}
	if opts.StatusCode == http.StatusBadRequest {
		writeProblem(w, http.StatusBadRequest, validationDetail(err))
		return
	}
	httplog.SetError(ctx, err)
	log.ErrorContext(ctx, "request validation failed", "error", err)
	writeProblem(w, http.StatusInternalServerError, "")
}

func bearerToken(r *http.Request) (string, bool) {
	scheme, token, ok := strings.Cut(r.Header.Get("Authorization"), " ")
	if !ok || !strings.EqualFold(scheme, "Bearer") {
		return "", false
	}
	token = strings.TrimSpace(token)
	return token, token != ""
}

// hashKey is how tenant keys are stored. Keys are random and long, so a plain SHA-256 is enough.
func hashKey(key string) []byte {
	sum := sha256.Sum256([]byte(key))
	return sum[:]
}

// validationDetail turns a validation error into a short message without schema dumps.
func validationDetail(err error) string {
	var reqErr *openapi3filter.RequestError
	if !errors.As(err, &reqErr) {
		return "The request is invalid."
	}
	reason := reqErr.Reason
	var schemaErr *openapi3.SchemaError
	if errors.As(reqErr.Err, &schemaErr) {
		reason = schemaErr.Reason
		if ptr := schemaErr.JSONPointer(); len(ptr) > 0 {
			reason = fmt.Sprintf("%s: %s", strings.Join(ptr, "."), reason)
		}
	} else if reason == "" && reqErr.Err != nil {
		reason = reqErr.Err.Error()
	}
	switch {
	case reqErr.Parameter != nil:
		return fmt.Sprintf("%s parameter %q: %s", reqErr.Parameter.In, reqErr.Parameter.Name, reason)
	case reqErr.RequestBody != nil:
		return "body: " + reason
	default:
		return reason
	}
}
