package api

import (
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/httplog/v3"

	"github.com/zontiqlabs/tourgarden/internal/db"
	"github.com/zontiqlabs/tourgarden/internal/inbound"
)

// Server implements the contract.
type Server struct {
	store   *db.Store
	inbound *inbound.Receiver
	log     *slog.Logger
}

var _ StrictServerInterface = (*Server)(nil)

type Deps struct {
	Store           *db.Store
	MasterKey       string
	InboundEmailKey string
	Log             *slog.Logger
}

// NewHandler returns the HTTP handler of the whole API.
func NewHandler(d Deps) (http.Handler, error) {
	srv := &Server{
		store:   d.Store,
		inbound: inbound.NewReceiver(d.Store),
		log:     d.Log,
	}
	validate, err := newValidator(d.Store, d.MasterKey, d.InboundEmailKey, d.Log)
	if err != nil {
		return nil, err
	}

	r := chi.NewRouter()
	r.Use(middleware.RequestID)
	r.Use(httplog.RequestLogger(d.Log, &httplog.Options{
		Level:         slog.LevelInfo,
		Schema:        httplog.SchemaECS,
		RecoverPanics: true,
	}))
	r.Use(logRequestID)
	r.Use(middleware.RequestSize(maxBodySize))
	r.Use(withAuthState)
	r.Use(validate)
	// The validator answers unknown routes first; these only keep chi's fallbacks in problem+json.
	r.NotFound(func(w http.ResponseWriter, _ *http.Request) { writeProblem(w, http.StatusNotFound, "") })
	r.MethodNotAllowed(func(w http.ResponseWriter, _ *http.Request) { writeProblem(w, http.StatusMethodNotAllowed, "") })

	badRequest := func(w http.ResponseWriter, _ *http.Request, err error) {
		writeProblem(w, http.StatusBadRequest, err.Error())
	}
	strict := NewStrictHandlerWithOptions(srv, nil, StrictHTTPServerOptions{
		RequestErrorHandlerFunc:  badRequest,
		ResponseErrorHandlerFunc: errorResponder,
	})
	return HandlerWithOptions(strict, ChiServerOptions{BaseRouter: r, ErrorHandlerFunc: badRequest}), nil
}

// logRequestID adds chi's request ID to the request log line.
func logRequestID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		httplog.SetAttrs(r.Context(), slog.String("http.request.id", middleware.GetReqID(r.Context())))
		next.ServeHTTP(w, r)
	})
}
