package worker_test

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/zontiqlabs/tourgarden/internal/db"
	"github.com/zontiqlabs/tourgarden/internal/db/dbtest"
	"github.com/zontiqlabs/tourgarden/internal/extract"
	"github.com/zontiqlabs/tourgarden/internal/worker"
)

var pool *pgxpool.Pool

func TestMain(m *testing.M) {
	os.Exit(dbtest.Run(m, &pool))
}

var ctx = context.Background()

// env is an empty database with one tenant and one tour. The worker reads emails of every tenant,
// so each test starts from empty tables.
type env struct {
	t      *testing.T
	store  *db.Store
	tenant db.Tenant
	tour   db.Tour
	fake   *extract.Fake
	w      *worker.Worker
}

func newEnv(t *testing.T) *env {
	t.Helper()
	if _, err := pool.Exec(ctx, "TRUNCATE tenants, tours, bookings, emails, email_raw, booking_changes CASCADE"); err != nil {
		t.Fatal(err)
	}
	store := db.NewStore(pool)
	id := uuid.New()
	tenant, err := store.CreateTenant(ctx, db.CreateTenantParams{
		ID: id, Name: "Example Tours", TimeZone: "Europe/Helsinki", InboundTag: id.String(), KeyHash: id[:],
	})
	if err != nil {
		t.Fatal(err)
	}
	tour, err := store.CreateTour(ctx, db.CreateTourParams{ID: uuid.New(), TenantID: tenant.ID, Name: "Ranua Zoo"})
	if err != nil {
		t.Fatal(err)
	}
	fake := &extract.Fake{}
	w := worker.New(store, fake, slog.New(slog.DiscardHandler))
	return &env{t: t, store: store, tenant: tenant, tour: tour, fake: fake, w: w}
}

func readEmail(t *testing.T, name string) []byte {
	t.Helper()
	raw, err := os.ReadFile("../../testdata/emails/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

// email stores a pending email as received at the given time, with the given id.
func (e *env) email(id uuid.UUID, receivedAt time.Time, subject string, raw []byte) uuid.UUID {
	e.t.Helper()
	_, err := e.store.InsertEmail(ctx, db.InsertEmailParams{
		ID: id, TenantID: e.tenant.ID, ReceivedAt: receivedAt, EnvelopeFrom: "fwd@example.com",
		FromHeader: "GetYourGuide <do-not-reply@notification.getyourguide.com>", Subject: subject,
		Status: "pending", MessageID: "<" + id.String() + "@test>", Size: int64(len(raw)),
	})
	if err != nil {
		e.t.Fatal(err)
	}
	if err := e.store.InsertEmailRaw(ctx, db.InsertEmailRawParams{EmailID: id, Data: raw}); err != nil {
		e.t.Fatal(err)
	}
	return id
}

func (e *env) get(id uuid.UUID) db.Email {
	e.t.Helper()
	email, err := e.store.GetEmail(ctx, db.GetEmailParams{TenantID: e.tenant.ID, ID: id})
	if err != nil {
		e.t.Fatal(err)
	}
	return email
}

func (e *env) next() {
	e.t.Helper()
	found, err := e.w.ProcessNext(ctx)
	if err != nil || !found {
		e.t.Fatalf("ProcessNext: %v, %v", found, err)
	}
}

func (e *env) createAction(ref string) extract.Action {
	at := time.Date(2027, 10, 21, 6, 45, 0, 0, time.UTC)
	return extract.Action{
		Type: extract.ActionCreate, Platform: "getyourguide", Reference: ref, Summary: "New booking.",
		Set: extract.Values{TourID: &e.tour.ID, ActivityTime: &at, Tickets: &extract.Tickets{Adults: 2}},
	}
}

func deref(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

func TestProcessNext(t *testing.T) {
	e := newEnv(t)
	received := time.Date(2027, 10, 16, 13, 1, 44, 0, time.UTC)
	id := e.email(uuid.Must(uuid.NewV7()), received, "Booking - S382241 - GYGT3ST1QW7M", readEmail(t, "getyourguide/new-booking-1.eml"))
	e.fake.Result = extract.Result{Actions: []extract.Action{e.createAction("GYGT3ST1QW7M")},
		Raw: []byte(`{"actions": []}`), Usage: extract.Usage{Model: "claude-test", InputTokens: 2700, OutputTokens: 300}}

	e.next()
	if email := e.get(id); email.Status != "processed" || deref(email.LlmModel) != "claude-test" {
		t.Errorf("email %s %q", email.Status, deref(email.FailureReason))
	}
	ref := "GYGT3ST1QW7M"
	if b, err := e.store.ListBookings(ctx, db.ListBookingsParams{TenantID: e.tenant.ID, Reference: &ref, RowLimit: 2}); err != nil || len(b) != 1 {
		t.Errorf("booking: %v, %d", err, len(b))
	}

	if len(e.fake.Inputs) != 1 {
		t.Fatalf("%d calls", len(e.fake.Inputs))
	}
	in := e.fake.Inputs[0]
	if in.Location.String() != "Europe/Helsinki" || !in.ReceivedAt.Equal(received) ||
		in.From != "GetYourGuide <do-not-reply@notification.getyourguide.com>" || in.Subject != "Booking - S382241 - GYGT3ST1QW7M" {
		t.Errorf("input %+v", in)
	}
	if !strings.Contains(in.Markdown, "GYGT3ST1QW7M") || !strings.Contains(in.Markdown, "Ranua Zoo") {
		t.Errorf("markdown:\n%s", in.Markdown)
	}
	if len(in.Tours) != 1 || in.Tours[0].ID != e.tour.ID || in.Tours[0].Name != "Ranua Zoo" {
		t.Errorf("tours %+v", in.Tours)
	}

	// Nothing left.
	if found, err := e.w.ProcessNext(ctx); found || err != nil {
		t.Errorf("empty queue: %v, %v", found, err)
	}
	if len(e.fake.Inputs) != 1 {
		t.Error("the extractor was called for an empty queue")
	}
}

func TestOrder(t *testing.T) {
	e := newEnv(t)
	raw := readEmail(t, "getyourguide/new-booking-1.eml")
	t0 := time.Date(2027, 10, 16, 13, 0, 0, 0, time.UTC)
	// The later email gets the smaller id: the order must come from received_at.
	smaller, larger := uuid.MustParse("01900000-0000-7000-8000-000000000001"), uuid.MustParse("01900000-0000-7000-8000-000000000002")
	later := e.email(smaller, t0.Add(time.Minute), "second", raw)
	earlier := e.email(larger, t0, "first", raw)

	e.next()
	e.next()
	if len(e.fake.Inputs) != 2 || e.fake.Inputs[0].Subject != "first" || e.fake.Inputs[1].Subject != "second" {
		t.Errorf("order %+v", e.fake.Inputs)
	}
	for _, id := range []uuid.UUID{earlier, later} {
		if s := e.get(id).Status; s != "processed" {
			t.Errorf("email %s %s", id, s)
		}
	}
}

func TestFailsWithoutCallingClaude(t *testing.T) {
	e := newEnv(t)
	noBody := e.email(uuid.Must(uuid.NewV7()), time.Now(), "empty", []byte("From: a@b\r\nSubject: empty\r\n\r\n"))
	e.next()
	if email := e.get(noBody); email.Status != "failed" ||
		!strings.HasPrefix(deref(email.FailureReason), "could not read the email: ") {
		t.Errorf("no body: %s %q", email.Status, deref(email.FailureReason))
	}

	if _, err := pool.Exec(ctx, "UPDATE tenants SET disabled = true WHERE id = $1", e.tenant.ID); err != nil {
		t.Fatal(err)
	}
	disabled := e.email(uuid.Must(uuid.NewV7()), time.Now(), "x", readEmail(t, "getyourguide/new-booking-1.eml"))
	e.next()
	if email := e.get(disabled); email.Status != "failed" || deref(email.FailureReason) != "the tenant was disabled" {
		t.Errorf("disabled tenant: %s %q", email.Status, deref(email.FailureReason))
	}
	if len(e.fake.Inputs) != 0 {
		t.Errorf("the extractor was called %d times", len(e.fake.Inputs))
	}
}

func TestTemporaryErrorKeepsTheEmail(t *testing.T) {
	e := newEnv(t)
	first := e.email(uuid.Must(uuid.NewV7()), time.Now().Add(-time.Minute), "first", readEmail(t, "getyourguide/new-booking-1.eml"))
	e.email(uuid.Must(uuid.NewV7()), time.Now(), "second", readEmail(t, "getyourguide/new-booking-1.eml"))

	overloaded := errors.New("overloaded")
	e.fake.Err = overloaded
	if found, err := e.w.ProcessNext(ctx); !found || !errors.Is(err, overloaded) {
		t.Fatalf("got %v, %v", found, err)
	}
	if s := e.get(first).Status; s != "pending" {
		t.Errorf("status %s", s)
	}

	// The same email is read again, not the next one.
	e.fake.Err = nil
	e.next()
	if s := e.get(first).Status; s != "processed" || e.fake.Inputs[1].Subject != "first" {
		t.Errorf("status %s, read %q", s, e.fake.Inputs[1].Subject)
	}
}

func TestRun(t *testing.T) {
	e := newEnv(t)
	e.w.Idle, e.w.Backoff, e.w.MaxBackoff = 10*time.Millisecond, 10*time.Millisecond, 20*time.Millisecond
	id := e.email(uuid.Must(uuid.NewV7()), time.Now(), "s", readEmail(t, "getyourguide/new-booking-1.eml"))

	runCtx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		e.w.Run(runCtx)
		close(done)
	}()
	deadline := time.Now().Add(5 * time.Second)
	for e.get(id).Status == "pending" {
		if time.Now().After(deadline) {
			t.Fatal("the email was not read")
		}
		time.Sleep(10 * time.Millisecond)
	}
	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Run did not stop")
	}
}
