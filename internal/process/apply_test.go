package process_test

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/zontiqlabs/tourgarden/internal/db"
	"github.com/zontiqlabs/tourgarden/internal/db/dbtest"
	"github.com/zontiqlabs/tourgarden/internal/extract"
	"github.com/zontiqlabs/tourgarden/internal/process"
)

var pool *pgxpool.Pool

func TestMain(m *testing.M) {
	os.Exit(dbtest.Run(m, &pool))
}

var ctx = context.Background()

// env is one tenant with two tours.
type env struct {
	t           *testing.T
	store       *db.Store
	tenant      db.Tenant
	zoo, canyon uuid.UUID
}

func newEnv(t *testing.T) *env {
	t.Helper()
	store := db.NewStore(pool)
	id := uuid.New()
	tenant, err := store.CreateTenant(ctx, db.CreateTenantParams{
		ID: id, Name: "Example Tours", TimeZone: "Europe/Helsinki", InboundTag: id.String(), KeyHash: id[:],
	})
	if err != nil {
		t.Fatal(err)
	}
	e := &env{t: t, store: store, tenant: tenant}
	e.zoo, e.canyon = e.tour("Ranua Zoo"), e.tour("Korouoma Canyon")
	return e
}

func (e *env) tour(name string) uuid.UUID {
	e.t.Helper()
	tour, err := e.store.CreateTour(ctx, db.CreateTourParams{ID: uuid.New(), TenantID: e.tenant.ID, Name: name})
	if err != nil {
		e.t.Fatal(err)
	}
	return tour.ID
}

func (e *env) email() uuid.UUID {
	e.t.Helper()
	id := uuid.Must(uuid.NewV7())
	_, err := e.store.InsertEmail(ctx, db.InsertEmailParams{
		ID: id, TenantID: e.tenant.ID, ReceivedAt: time.Now(), EnvelopeFrom: "a@b", FromHeader: "c@d",
		Subject: "s", Status: "pending", MessageID: "<" + id.String() + "@test>", Size: 1,
	})
	if err != nil {
		e.t.Fatal(err)
	}
	return id
}

// apply reads a new email with the given actions and returns it as stored afterwards.
func (e *env) apply(actions ...extract.Action) db.Email {
	e.t.Helper()
	id := e.email()
	res := extract.Result{Actions: actions, Raw: json.RawMessage(`{"actions":[]}`),
		Usage: extract.Usage{Model: "claude-test", InputTokens: 100, OutputTokens: 20}}
	out, err := process.Apply(ctx, e.store, e.tenant, id, res, nil)
	if err != nil {
		e.t.Fatal(err)
	}
	email := e.getEmail(id)
	if out.Status != email.Status || out.Reason != deref(email.FailureReason) {
		e.t.Errorf("outcome %+v, stored %s %q", out, email.Status, deref(email.FailureReason))
	}
	return email
}

func (e *env) getEmail(id uuid.UUID) db.Email {
	e.t.Helper()
	email, err := e.store.GetEmail(ctx, db.GetEmailParams{TenantID: e.tenant.ID, ID: id})
	if err != nil {
		e.t.Fatal(err)
	}
	return email
}

func (e *env) booking(platform, reference string) db.Booking {
	e.t.Helper()
	page, err := e.store.ListBookings(ctx, db.ListBookingsParams{
		TenantID: e.tenant.ID, Platform: &platform, Reference: &reference, RowLimit: 2,
	})
	if err != nil || len(page) != 1 {
		e.t.Fatalf("booking %s: %v, %d found", reference, err, len(page))
	}
	return page[0]
}

func (e *env) bookings() []db.Booking {
	e.t.Helper()
	all, err := e.store.ListBookings(ctx, db.ListBookingsParams{TenantID: e.tenant.ID, RowLimit: 100})
	if err != nil {
		e.t.Fatal(err)
	}
	return all
}

type change struct {
	Field string `json:"field"`
	From  any    `json:"from"`
	To    any    `json:"to"`
}

func (e *env) changes(b db.Booking) []db.BookingChange {
	e.t.Helper()
	rows, err := e.store.ListBookingChanges(ctx, db.ListBookingChangesParams{TenantID: e.tenant.ID, BookingID: b.ID})
	if err != nil {
		e.t.Fatal(err)
	}
	return rows
}

func fieldsOf(t *testing.T, c db.BookingChange) []change {
	t.Helper()
	var out []change
	if err := json.Unmarshal(c.Fields, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func wantProcessed(t *testing.T, email db.Email) {
	t.Helper()
	if email.Status != "processed" || email.FailureReason != nil || email.ProcessedAt == nil {
		t.Errorf("email %s, reason %v, want processed", email.Status, deref(email.FailureReason))
	}
}

func wantFailed(t *testing.T, email db.Email, reason string) {
	t.Helper()
	if email.Status != "failed" || deref(email.FailureReason) != reason || email.ProcessedAt == nil {
		t.Errorf("email %s, reason %q, want failed with %q", email.Status, deref(email.FailureReason), reason)
	}
}

func deref[T any](p *T) T {
	var zero T
	if p == nil {
		return zero
	}
	return *p
}

func ptr[T any](v T) *T { return &v }

// at is a time in Helsinki (UTC+2 in winter).
func at(s string) time.Time {
	loc, _ := time.LoadLocation("Europe/Helsinki")
	t, err := time.ParseInLocation("2006-01-02 15:04", s, loc)
	if err != nil {
		panic(err)
	}
	return t
}

func create(ref string, tour uuid.UUID, when string, adults int) extract.Action {
	return extract.Action{
		Type: extract.ActionCreate, Platform: "getyourguide", Reference: ref, TourName: "Ranua Zoo",
		Summary: "New booking.",
		Set: extract.Values{
			TourID: &tour, ActivityTime: ptr(at(when)), Tickets: &extract.Tickets{Adults: adults},
			CustomerName: ptr("Ana Silva"), PickupAddress: ptr("Hotel A"),
		},
	}
}

func TestCreate(t *testing.T) {
	e := newEnv(t)
	email := e.apply(create("GYG1", e.zoo, "2027-12-10 09:00", 2))
	wantProcessed(t, email)
	if deref(email.LlmModel) != "claude-test" || deref(email.LlmInputTokens) != 100 ||
		deref(email.LlmOutputTokens) != 20 || string(email.LlmAnswer) != `{"actions": []}` {
		t.Errorf("llm columns %v %v %v %s", email.LlmModel, email.LlmInputTokens, email.LlmOutputTokens, email.LlmAnswer)
	}

	b := e.booking("getyourguide", "GYG1")
	if b.Status != "active" || b.TourID != e.zoo || !b.ActivityTime.Equal(at("2027-12-10 09:00")) ||
		b.Adults != 2 || deref(b.CustomerName) != "Ana Silva" || deref(b.PickupAddress) != "Hotel A" || b.CustomerPhone != nil {
		t.Errorf("booking %+v", b)
	}
	changes := e.changes(b)
	if len(changes) != 1 || changes[0].Action != "create" || changes[0].EmailID != email.ID || changes[0].Summary != "New booking." {
		t.Fatalf("changes %+v", changes)
	}
	got := fieldsOf(t, changes[0])
	want := []change{
		{Field: "tourId", To: e.zoo.String()},
		{Field: "status", To: "active"},
		{Field: "activityTime", To: "2027-12-10T07:00:00Z"},
		{Field: "tickets.adults", To: float64(2)},
		{Field: "customer.name", To: "Ana Silva"},
		{Field: "pickupAddress", To: "Hotel A"},
	}
	if !equalChanges(got, want) {
		t.Errorf("fields %+v, want %+v", got, want)
	}
	if strings.Contains(string(changes[0].Fields), `"from"`) {
		t.Errorf("a create has no from: %s", changes[0].Fields)
	}

	// The same booking again fails and changes nothing.
	wantFailed(t, e.apply(create("GYG1", e.canyon, "2027-12-11 09:00", 1)), "booking GYG1 already exists")
	if b2 := e.booking("getyourguide", "GYG1"); b2.TourID != e.zoo || len(e.changes(b2)) != 1 {
		t.Errorf("booking changed by a duplicate: %+v", b2)
	}
}

func equalChanges(a, b []change) bool {
	x, _ := json.Marshal(a)
	y, _ := json.Marshal(b)
	return string(x) == string(y)
}

func TestUpdateByReference(t *testing.T) {
	e := newEnv(t)
	e.apply(create("GYG1", e.zoo, "2027-12-10 09:00", 2))
	before := e.booking("getyourguide", "GYG1")

	email := e.apply(extract.Action{
		Type: extract.ActionUpdate, Platform: "getyourguide", Reference: "GYG1", Summary: "Moved and one more child.",
		Match: &extract.Match{ActivityTime: ptr(at("2027-12-10 09:00"))},
		Set: extract.Values{
			ActivityTime: ptr(at("2027-12-12 18:00")), Tickets: &extract.Tickets{Adults: 2, Children: 1},
			CustomerName:  ptr("Ana Silva"), // unchanged: not in the diff
			CustomerPhone: ptr("+358401234567"),
		},
	})
	wantProcessed(t, email)
	b := e.booking("getyourguide", "GYG1")
	if !b.ActivityTime.Equal(at("2027-12-12 18:00")) || b.Children != 1 || deref(b.CustomerPhone) != "+358401234567" ||
		deref(b.PickupAddress) != "Hotel A" || !b.UpdatedAt.After(before.UpdatedAt) {
		t.Errorf("booking %+v", b)
	}
	changes := e.changes(b)
	if len(changes) != 2 || changes[1].Action != "update" || changes[1].EmailID != email.ID {
		t.Fatalf("changes %+v", changes)
	}
	want := []change{
		{Field: "activityTime", From: "2027-12-10T07:00:00Z", To: "2027-12-12T16:00:00Z"},
		{Field: "tickets.children", From: float64(0), To: float64(1)},
		{Field: "customer.phone", To: "+358401234567"},
	}
	if got := fieldsOf(t, changes[1]); !equalChanges(got, want) {
		t.Errorf("fields %+v, want %+v", got, want)
	}

	// The same change again changes nothing: failed.
	wantFailed(t, e.apply(extract.Action{
		Type: extract.ActionUpdate, Platform: "getyourguide", Reference: "GYG1",
		Set: extract.Values{ActivityTime: ptr(at("2027-12-12 18:00"))},
	}), "the email changes nothing in booking GYG1")

	// Unknown reference.
	wantFailed(t, e.apply(extract.Action{
		Type: extract.ActionUpdate, Platform: "getyourguide", Reference: "GYG9",
		Set: extract.Values{ActivityTime: ptr(at("2027-12-12 18:00"))},
	}), "no booking GYG9")
}

func TestCancel(t *testing.T) {
	e := newEnv(t)
	e.apply(create("GYG1", e.zoo, "2027-12-10 09:00", 2))
	cancel := extract.Action{Type: extract.ActionCancel, Platform: "getyourguide", Reference: "GYG1", Summary: "Canceled."}

	wantProcessed(t, e.apply(cancel))
	b := e.booking("getyourguide", "GYG1")
	changes := e.changes(b)
	if b.Status != "canceled" || len(changes) != 2 || changes[1].Action != "cancel" {
		t.Fatalf("booking %+v, changes %+v", b, changes)
	}
	if got, want := fieldsOf(t, changes[1]), []change{{Field: "status", From: "active", To: "canceled"}}; !equalChanges(got, want) {
		t.Errorf("fields %+v", got)
	}

	wantFailed(t, e.apply(cancel), "booking GYG1 is already canceled")
	wantFailed(t, e.apply(extract.Action{
		Type: extract.ActionUpdate, Platform: "getyourguide", Reference: "GYG1",
		Set: extract.Values{PickupAddress: ptr("Hotel B")},
	}), "booking GYG1 is canceled")
}

func TestCancelByMatch(t *testing.T) {
	e := newEnv(t)
	airbnb := func(ref string, adults int, name string) extract.Action {
		a := create(ref, e.zoo, "2028-01-21 19:00", adults)
		a.Platform, a.Set.CustomerName = "airbnb", ptr(name)
		return a
	}
	// Three bookings at the same tour and time: one canceled, two active with different sizes.
	wantProcessed(t, e.apply(airbnb("HMOLD", 3, "Old Guest"), airbnb("HM1", 2, "Ana Silva"), airbnb("HM2", 3, "Bo Chen")))
	wantProcessed(t, e.apply(extract.Action{Type: extract.ActionCancel, Platform: "airbnb", Reference: "HMOLD"}))

	cancel := func(m extract.Match) extract.Action {
		m.TourID, m.ActivityTime = &e.zoo, ptr(at("2028-01-21 19:00"))
		return extract.Action{Type: extract.ActionCancel, Platform: "airbnb", Match: &m, TourName: "Ranua Zoo"}
	}

	// Tour and time alone match two active bookings.
	wantFailed(t, e.apply(cancel(extract.Match{})), "2 bookings match Ranua Zoo at 2028-01-21 19:00")
	// A guest count that fits neither doesn't rule both out.
	wantFailed(t, e.apply(cancel(extract.Match{Guests: ptr(5)})), "2 bookings match Ranua Zoo at 2028-01-21 19:00")
	// Three guests: HM2, not the canceled HMOLD.
	wantProcessed(t, e.apply(cancel(extract.Match{Guests: ptr(3)})))
	if e.booking("airbnb", "HM2").Status != "canceled" || e.booking("airbnb", "HM1").Status != "active" {
		t.Error("the wrong booking was canceled")
	}
	// Now one active booking is left: a differently written name still matches it.
	wantProcessed(t, e.apply(cancel(extract.Match{Guests: ptr(2), CustomerName: ptr("SILVA, ANA")})))
	if e.booking("airbnb", "HM1").Status != "canceled" {
		t.Error("HM1 not canceled")
	}
	wantFailed(t, e.apply(cancel(extract.Match{})), "no booking matches Ranua Zoo at 2028-01-21 19:00")
}

func TestCancelByMatchName(t *testing.T) {
	e := newEnv(t)
	a := func(ref, name string) extract.Action {
		c := create(ref, e.zoo, "2028-01-21 19:00", 2)
		c.Platform, c.Set.CustomerName = "airbnb", ptr(name)
		return c
	}
	wantProcessed(t, e.apply(a("HM1", "Ana Silva"), a("HM2", "Bo Chen")))
	wantProcessed(t, e.apply(extract.Action{Type: extract.ActionCancel, Platform: "airbnb", Match: &extract.Match{
		TourID: &e.zoo, ActivityTime: ptr(at("2028-01-21 19:00")), Guests: ptr(2), CustomerName: ptr("  bo   CHEN "),
	}}))
	if e.booking("airbnb", "HM2").Status != "canceled" || e.booking("airbnb", "HM1").Status != "active" {
		t.Error("the wrong booking was canceled")
	}
}

func TestAllOrNothing(t *testing.T) {
	e := newEnv(t)
	email := e.apply(
		create("GYG1", e.zoo, "2027-12-10 09:00", 2),
		extract.Action{Type: extract.ActionCancel, Platform: "getyourguide", Reference: "GYG404"},
	)
	wantFailed(t, email, "action 2: no booking GYG404")
	if got := e.bookings(); len(got) != 0 {
		t.Errorf("the first action was applied: %+v", got)
	}
	if deref(email.LlmModel) != "claude-test" {
		t.Error("the model's answer is stored for failed emails too")
	}
}

func TestNoActions(t *testing.T) {
	e := newEnv(t)
	wantProcessed(t, e.apply())
}

func TestExtractErrors(t *testing.T) {
	e := newEnv(t)

	// Rejected: failed with the reason. No model call happened, so no LLM columns.
	id := e.email()
	_, err := process.Apply(ctx, e.store, e.tenant, id, extract.Result{}, &extract.RejectedError{Reason: "not from a supported platform (example.com)"})
	if err != nil {
		t.Fatal(err)
	}
	email := e.getEmail(id)
	wantFailed(t, email, "not from a supported platform (example.com)")
	if email.LlmModel != nil || email.LlmAnswer != nil || email.LlmInputTokens != nil {
		t.Errorf("llm columns set: %+v", email)
	}

	// The model's answer isn't JSON: stored as a JSON string.
	id = e.email()
	res := extract.Result{Raw: json.RawMessage("not json"), Usage: extract.Usage{Model: "m"}}
	if _, err := process.Apply(ctx, e.store, e.tenant, id, res, &extract.RejectedError{Reason: "bad answer"}); err != nil {
		t.Fatal(err)
	}
	if email := e.getEmail(id); string(email.LlmAnswer) != `"not json"` {
		t.Errorf("answer %s", email.LlmAnswer)
	}

	// Temporary: returned, and the email stays pending, untouched.
	id = e.email()
	temporary := errors.New("overloaded")
	if _, err := process.Apply(ctx, e.store, e.tenant, id, extract.Result{}, temporary); !errors.Is(err, temporary) {
		t.Errorf("got %v", err)
	}
	if email := e.getEmail(id); email.Status != "pending" || email.ProcessedAt != nil || email.LlmModel != nil {
		t.Errorf("email %+v", email)
	}

	// An email that is not pending is not touched again.
	done := e.apply()
	if _, err := process.Apply(ctx, e.store, e.tenant, done.ID, extract.Result{}, nil); err == nil {
		t.Error("applied a processed email again")
	}
}
