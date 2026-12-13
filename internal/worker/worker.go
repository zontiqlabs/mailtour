// Package worker reads pending emails, one at a time, in the order they were received.
//
// Run a single instance: two workers could read the same email at once. Nothing would be applied
// twice (the second finds the email no longer pending), but the email would be paid for twice.
package worker

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/zontiqlabs/tourgarden/internal/db"
	"github.com/zontiqlabs/tourgarden/internal/emailtext"
	"github.com/zontiqlabs/tourgarden/internal/extract"
	"github.com/zontiqlabs/tourgarden/internal/process"
)

type Worker struct {
	Store     *db.Store
	Extractor extract.Extractor
	Log       *slog.Logger

	// Idle is the wait when no email is pending.
	Idle time.Duration
	// Backoff is the first wait after a temporary error. It doubles after each error in a row, up
	// to MaxBackoff, and the same email is tried again: emails about one booking must be read in
	// order.
	Backoff, MaxBackoff time.Duration
}

// New returns a worker with the default waits.
func New(store *db.Store, extractor extract.Extractor, log *slog.Logger) *Worker {
	return &Worker{
		Store: store, Extractor: extractor, Log: log,
		Idle: 5 * time.Second, Backoff: 30 * time.Second, MaxBackoff: 10 * time.Minute,
	}
}

// Run reads emails until ctx is done.
func (w *Worker) Run(ctx context.Context) {
	backoff := w.Backoff
	for ctx.Err() == nil {
		found, err := w.ProcessNext(ctx)
		var wait time.Duration
		switch {
		case ctx.Err() != nil:
			return
		case err != nil:
			w.Log.ErrorContext(ctx, "reading an email failed; trying again", "error", err, "wait", backoff.String())
			wait = backoff
			backoff = min(2*backoff, w.MaxBackoff)
		case !found:
			wait = w.Idle
			backoff = w.Backoff
		default:
			backoff = w.Backoff
			continue
		}
		select {
		case <-ctx.Done():
		case <-time.After(wait):
		}
	}
}

// ProcessNext reads the oldest pending email, if there is one, and applies what it says. It
// reports whether there was one. An error is temporary: the email stays pending.
func (w *Worker) ProcessNext(ctx context.Context) (bool, error) {
	email, err := w.Store.NextPendingEmail(ctx)
	if db.IsNotFound(err) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("next pending email: %w", err)
	}
	tenant, err := w.Store.GetTenant(ctx, email.TenantID)
	if err != nil {
		return true, fmt.Errorf("email %s: tenant: %w", email.ID, err)
	}

	res, extractErr := w.read(ctx, tenant, email)
	outcome, err := process.Apply(ctx, w.Store, tenant, email.ID, res, extractErr)
	if err != nil {
		return true, fmt.Errorf("email %s: %w", email.ID, err)
	}
	w.Log.InfoContext(ctx, "email read",
		"email", email.ID, "tenant", tenant.ID, "status", outcome.Status, "reason", outcome.Reason,
		"actions", len(res.Actions), "model", res.Usage.Model,
		"input_tokens", res.Usage.InputTokens, "output_tokens", res.Usage.OutputTokens)
	return true, nil
}

// read returns what the email says. A *extract.RejectedError means it can't be used.
func (w *Worker) read(ctx context.Context, tenant db.Tenant, email db.Email) (extract.Result, error) {
	if tenant.Disabled {
		return extract.Result{}, &extract.RejectedError{Reason: "the tenant was disabled"}
	}
	raw, err := w.Store.GetEmailRaw(ctx, db.GetEmailRawParams{TenantID: tenant.ID, ID: email.ID})
	if err != nil {
		return extract.Result{}, fmt.Errorf("raw email: %w", err)
	}
	markdown, err := emailtext.Markdown(raw)
	if err != nil {
		return extract.Result{}, &extract.RejectedError{Reason: "could not read the email: " + err.Error()}
	}
	loc, err := time.LoadLocation(tenant.TimeZone)
	if err != nil {
		return extract.Result{}, fmt.Errorf("tenant time zone: %w", err)
	}
	rows, err := w.Store.ListTours(ctx, tenant.ID)
	if err != nil {
		return extract.Result{}, fmt.Errorf("tours: %w", err)
	}
	tours := make([]extract.Tour, len(rows))
	for i, t := range rows {
		tours[i] = extract.Tour{ID: t.ID, Name: t.Name}
	}
	return w.Extractor.Extract(ctx, extract.Input{
		Location:   loc,
		ReceivedAt: email.ReceivedAt,
		From:       email.FromHeader,
		Subject:    email.Subject,
		Markdown:   markdown,
		Tours:      tours,
	})
}
