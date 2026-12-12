package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"

	"github.com/go-chi/httplog/v3"
)

// HTTPError is an error a handler returns to answer with problem details. Handlers return it only with
// statuses their operation declares.
type HTTPError struct {
	Status int
	Detail string
}

func (e *HTTPError) Error() string { return fmt.Sprintf("%d: %s", e.Status, e.Detail) }

func badRequest(format string, args ...any) error {
	return &HTTPError{Status: http.StatusBadRequest, Detail: fmt.Sprintf(format, args...)}
}

func notFound(what string) error {
	return &HTTPError{Status: http.StatusNotFound, Detail: what + " does not exist"}
}

func conflict(format string, args ...any) error {
	return &HTTPError{Status: http.StatusConflict, Detail: fmt.Sprintf(format, args...)}
}

// writeProblem writes RFC 9457 problem details.
func writeProblem(w http.ResponseWriter, status int, detail string) {
	p := Problem{Status: int32(status), Title: http.StatusText(status)}
	if detail != "" {
		p.Detail = &detail
	}
	w.Header().Set("Content-Type", "application/problem+json")
	w.Header().Del("Content-Length")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(p)
}

// errorResponder answers an error from a handler: an *HTTPError as is, anything else as a 500 that
// hides the details. The error goes into the request's log line.
func errorResponder(w http.ResponseWriter, r *http.Request, err error) {
	var httpErr *HTTPError
	if errors.As(err, &httpErr) {
		writeProblem(w, httpErr.Status, httpErr.Detail)
		return
	}
	httplog.SetError(r.Context(), err)
	writeProblem(w, http.StatusInternalServerError, "")
}
