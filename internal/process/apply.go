// Package process turns stored emails into bookings.
package process

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/zontiqlabs/tourgarden/internal/db"
	"github.com/zontiqlabs/tourgarden/internal/extract"
)

const (
	statusProcessed = "processed"
	statusFailed    = "failed"
	bookingActive   = "active"
	bookingCanceled = "canceled"

	referenceKey = "bookings_tenant_reference_key"
	tourFK       = "bookings_tour_id_fkey"
)

// failure is a reason the email can't be applied. It rolls back everything the email changed.
type failure struct{ reason string }

func (f *failure) Error() string { return f.reason }

func fail(format string, args ...any) error { return &failure{reason: fmt.Sprintf(format, args...)} }

// Outcome is how reading an email ended.
type Outcome struct {
	Status string // processed or failed
	Reason string // why it failed
}

// Apply records what reading one email produced. A temporary extract error (anything but
// *extract.RejectedError) is returned as is and nothing is written: the email stays pending.
// Otherwise every action is applied and the email becomes processed, or, if one action can't be
// applied, nothing is changed and the email becomes failed with the reason. Both store the model's
// answer and usage. The email must be pending.
func Apply(ctx context.Context, store *db.Store, tenant db.Tenant, emailID uuid.UUID, res extract.Result, extractErr error) (Outcome, error) {
	var rejected *extract.RejectedError
	if extractErr != nil && !errors.As(extractErr, &rejected) {
		return Outcome{}, extractErr
	}
	loc, err := time.LoadLocation(tenant.TimeZone)
	if err != nil {
		return Outcome{}, fmt.Errorf("tenant time zone: %w", err)
	}
	a := applier{tenantID: tenant.ID, emailID: emailID, loc: loc}

	err = store.WithTx(ctx, func(q *db.Queries) error {
		if _, err := q.LockPendingEmail(ctx, db.LockPendingEmailParams{TenantID: tenant.ID, ID: emailID}); err != nil {
			if db.IsNotFound(err) {
				return fmt.Errorf("email %s is not pending", emailID)
			}
			return err
		}
		if rejected != nil {
			return &failure{reason: rejected.Reason}
		}
		for i, action := range res.Actions {
			if err := a.apply(ctx, q, action); err != nil {
				var f *failure
				if errors.As(err, &f) && len(res.Actions) > 1 {
					f.reason = fmt.Sprintf("action %d: %s", i+1, f.reason)
				}
				return err
			}
		}
		return a.finish(ctx, q, res, statusProcessed, nil)
	})
	var f *failure
	if errors.As(err, &f) {
		err = store.WithTx(ctx, func(q *db.Queries) error {
			return a.finish(ctx, q, res, statusFailed, &f.reason)
		})
		if err != nil {
			return Outcome{}, err
		}
		return Outcome{Status: statusFailed, Reason: f.reason}, nil
	}
	if err != nil {
		return Outcome{}, err
	}
	return Outcome{Status: statusProcessed}, nil
}

type applier struct {
	tenantID, emailID uuid.UUID
	loc               *time.Location
}

func (a applier) apply(ctx context.Context, q *db.Queries, action extract.Action) error {
	switch action.Type {
	case extract.ActionCreate:
		return a.create(ctx, q, action)
	case extract.ActionUpdate, extract.ActionCancel:
		return a.change(ctx, q, action)
	default:
		return fail("unknown action %q", action.Type)
	}
}

func (a applier) create(ctx context.Context, q *db.Queries, action extract.Action) error {
	_, err := q.GetBookingByReference(ctx, db.GetBookingByReferenceParams{
		TenantID: a.tenantID, Platform: action.Platform, Reference: action.Reference,
	})
	if err == nil {
		return fail("booking %s already exists", action.Reference)
	}
	if !db.IsNotFound(err) {
		return err
	}
	set := action.Set
	if action.Reference == "" || set.TourID == nil || set.ActivityTime == nil || set.Tickets == nil {
		return fail("the new booking is incomplete")
	}
	f := fields{Status: bookingActive}
	f.overlay(set)
	id, err := uuid.NewV7()
	if err != nil {
		return err
	}
	b, err := q.CreateBooking(ctx, db.CreateBookingParams{
		ID:            id,
		TenantID:      a.tenantID,
		TourID:        f.TourID,
		Status:        f.Status,
		ActivityTime:  f.ActivityTime,
		Adults:        f.Adults,
		Children:      f.Children,
		Infants:       f.Infants,
		Seniors:       f.Seniors,
		CustomerName:  f.CustomerName,
		CustomerPhone: f.CustomerPhone,
		CustomerEmail: f.CustomerEmail,
		PickupAddress: f.PickupAddress,
		Platform:      action.Platform,
		Reference:     action.Reference,
	})
	if db.IsUniqueViolation(err, referenceKey) {
		return fail("booking %s already exists", action.Reference)
	}
	if db.IsForeignKeyViolation(err, tourFK) {
		return fail("the tour no longer exists")
	}
	if err != nil {
		return err
	}
	return a.log(ctx, q, b.ID, action, diff(nil, f))
}

func (a applier) change(ctx context.Context, q *db.Queries, action extract.Action) error {
	b, err := a.find(ctx, q, action)
	if err != nil {
		return err
	}
	if b.Status == bookingCanceled {
		if action.Type == extract.ActionCancel {
			return fail("booking %s is already canceled", b.Reference)
		}
		return fail("booking %s is canceled", b.Reference)
	}
	before := fieldsOf(b)
	after := before
	if action.Type == extract.ActionCancel {
		after.Status = bookingCanceled
	} else {
		after.overlay(action.Set)
	}
	changes := diff(&before, after)
	if len(changes) == 0 {
		return fail("the email changes nothing in booking %s", b.Reference)
	}
	_, err = q.UpdateBooking(ctx, db.UpdateBookingParams{
		TenantID:      a.tenantID,
		ID:            b.ID,
		TourID:        after.TourID,
		Status:        after.Status,
		ActivityTime:  after.ActivityTime,
		Adults:        after.Adults,
		Children:      after.Children,
		Infants:       after.Infants,
		Seniors:       after.Seniors,
		CustomerName:  after.CustomerName,
		CustomerPhone: after.CustomerPhone,
		CustomerEmail: after.CustomerEmail,
		PickupAddress: after.PickupAddress,
	})
	if db.IsForeignKeyViolation(err, tourFK) {
		return fail("the tour no longer exists")
	}
	if err != nil {
		return err
	}
	return a.log(ctx, q, b.ID, action, changes)
}

// find returns the booking an update or cancel is about: by reference when the email has one,
// otherwise the only active booking of the platform for the tour and time, narrowed by guests and
// then by customer name while more than one is left.
func (a applier) find(ctx context.Context, q *db.Queries, action extract.Action) (db.Booking, error) {
	if action.Reference != "" {
		b, err := q.GetBookingByReference(ctx, db.GetBookingByReferenceParams{
			TenantID: a.tenantID, Platform: action.Platform, Reference: action.Reference,
		})
		if db.IsNotFound(err) {
			return db.Booking{}, fail("no booking %s", action.Reference)
		}
		return b, err
	}

	m := action.Match
	if m == nil || m.TourID == nil || m.ActivityTime == nil {
		return db.Booking{}, fail("the email names no booking reference, tour and time")
	}
	candidates, err := q.FindActiveBookings(ctx, db.FindActiveBookingsParams{
		TenantID: a.tenantID, Platform: action.Platform, TourID: *m.TourID, ActivityTime: *m.ActivityTime,
	})
	if err != nil {
		return db.Booking{}, err
	}
	if m.Guests != nil {
		candidates = narrow(candidates, func(b db.Booking) bool {
			return int(b.Adults+b.Children+b.Infants+b.Seniors) == *m.Guests
		})
	}
	if m.CustomerName != nil {
		name := normalizeName(*m.CustomerName)
		candidates = narrow(candidates, func(b db.Booking) bool {
			return b.CustomerName != nil && normalizeName(*b.CustomerName) == name
		})
	}

	where := fmt.Sprintf("%s at %s", action.TourName, m.ActivityTime.In(a.loc).Format("2006-01-02 15:04"))
	switch len(candidates) {
	case 1:
		return candidates[0], nil
	case 0:
		return db.Booking{}, fail("no booking matches %s", where)
	default:
		return db.Booking{}, fail("%d bookings match %s", len(candidates), where)
	}
}

// narrow keeps the bookings that pass keep, but only when there is more than one and keep leaves
// at least one: it never rules out every candidate.
func narrow(bookings []db.Booking, keep func(db.Booking) bool) []db.Booking {
	if len(bookings) < 2 {
		return bookings
	}
	var kept []db.Booking
	for _, b := range bookings {
		if keep(b) {
			kept = append(kept, b)
		}
	}
	if len(kept) == 0 {
		return bookings
	}
	return kept
}

func normalizeName(s string) string {
	return strings.ToLower(strings.Join(strings.Fields(s), " "))
}

func (a applier) log(ctx context.Context, q *db.Queries, bookingID uuid.UUID, action extract.Action, changes []fieldChange) error {
	data, err := json.Marshal(changes)
	if err != nil {
		return err
	}
	id, err := uuid.NewV7()
	if err != nil {
		return err
	}
	_, err = q.InsertBookingChange(ctx, db.InsertBookingChangeParams{
		ID:        id,
		TenantID:  a.tenantID,
		BookingID: bookingID,
		EmailID:   a.emailID,
		Action:    string(action.Type),
		Summary:   action.Summary,
		Fields:    data,
	})
	return err
}

func (a applier) finish(ctx context.Context, q *db.Queries, res extract.Result, status string, reason *string) error {
	params := db.FinishEmailParams{
		TenantID:      a.tenantID,
		ID:            a.emailID,
		Status:        status,
		FailureReason: reason,
		LlmAnswer:     jsonOrString(res.Raw),
	}
	if res.Usage.Model != "" {
		model := res.Usage.Model
		in, out := int32(res.Usage.InputTokens), int32(res.Usage.OutputTokens)
		params.LlmModel, params.LlmInputTokens, params.LlmOutputTokens = &model, &in, &out
	}
	n, err := q.FinishEmail(ctx, params)
	if err != nil {
		return err
	}
	if n == 0 {
		return fmt.Errorf("email %s is not pending", a.emailID)
	}
	return nil
}

// jsonOrString returns raw for a jsonb column: as is when it is JSON, as a JSON string when the
// model answered something else, nil when there is no answer.
func jsonOrString(raw []byte) []byte {
	if len(raw) == 0 {
		return nil
	}
	if json.Valid(raw) {
		return raw
	}
	s, _ := json.Marshal(string(raw)) // never fails for a string
	return s
}
