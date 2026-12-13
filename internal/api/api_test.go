package api_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/testcontainers/testcontainers-go"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"

	"github.com/zontiqlabs/tourgarden/internal/api"
	"github.com/zontiqlabs/tourgarden/internal/db"
)

const (
	masterKey  = "test-master-key-000000000000000000000"
	inboundKey = "test-inbound-key-00000000000000000000"
)

var pool *pgxpool.Pool

func TestMain(m *testing.M) {
	os.Exit(runTests(m))
}

func runTests(m *testing.M) int {
	ctx := context.Background()
	container, err := tcpostgres.Run(ctx, "postgres:18",
		tcpostgres.WithDatabase("tourgarden"),
		tcpostgres.BasicWaitStrategies(),
	)
	if err != nil {
		fmt.Fprintln(os.Stderr, "start postgres (is Docker running?):", err)
		return 1
	}
	defer func() {
		if err := testcontainers.TerminateContainer(container); err != nil {
			fmt.Fprintln(os.Stderr, "terminate postgres:", err)
		}
	}()

	dsn, err := container.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	pool, err = pgxpool.New(ctx, dsn)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	defer pool.Close()
	if err := db.Migrate(ctx, pool); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	return m.Run()
}

// client calls the API in-process. Tests share one database, so each creates its own tenants.
type client struct {
	t       *testing.T
	handler http.Handler
}

func newClient(t *testing.T) *client {
	t.Helper()
	h, err := api.NewHandler(api.Deps{
		Store:           db.NewStore(pool),
		MasterKey:       masterKey,
		InboundEmailKey: inboundKey,
		Log:             slog.New(slog.NewTextHandler(t.Output(), &slog.HandlerOptions{Level: slog.LevelWarn})),
	})
	if err != nil {
		t.Fatal(err)
	}
	return &client{t: t, handler: h}
}

type response struct {
	status int
	header http.Header
	body   []byte
}

// json decodes the body into v, which is reset first: fields absent from the body must not keep
// values from an earlier response.
func (r response) json(t *testing.T, v any) {
	t.Helper()
	reflect.ValueOf(v).Elem().SetZero()
	if err := json.Unmarshal(r.body, v); err != nil {
		t.Fatalf("decode %s: %v", r.body, err)
	}
}

// do sends body as JSON unless it is a []byte, which is sent as is with the given content type.
func (c *client) do(method, path, key string, body any, headers ...string) response {
	c.t.Helper()
	var reader io.Reader
	contentType := "application/json"
	if method == http.MethodPatch {
		contentType = "application/merge-patch+json"
	}
	switch b := body.(type) {
	case nil:
	case []byte:
		reader = bytes.NewReader(b)
	case string:
		reader = strings.NewReader(b)
	default:
		data, err := json.Marshal(b)
		if err != nil {
			c.t.Fatal(err)
		}
		reader = bytes.NewReader(data)
	}
	req := httptest.NewRequest(method, path, reader)
	if reader != nil {
		req.Header.Set("Content-Type", contentType)
	}
	if key != "" {
		req.Header.Set("Authorization", "Bearer "+key)
	}
	for i := 0; i+1 < len(headers); i += 2 {
		req.Header.Set(headers[i], headers[i+1])
	}
	rec := httptest.NewRecorder()
	c.handler.ServeHTTP(rec, req)
	return response{status: rec.Code, header: rec.Header(), body: rec.Body.Bytes()}
}

func (c *client) expect(want int, r response) response {
	c.t.Helper()
	if r.status != want {
		c.t.Fatalf("status %d, want %d: %s", r.status, want, r.body)
	}
	if want >= 400 && r.header.Get("Content-Type") != "application/problem+json" {
		c.t.Fatalf("error content type %q, want application/problem+json", r.header.Get("Content-Type"))
	}
	return r
}

// newTenant creates a tenant and returns it with its key.
func (c *client) newTenant() (api.Tenant, string) {
	c.t.Helper()
	var nt api.NewTenant
	c.expect(201, c.do("POST", "/v1/tenants", masterKey, map[string]any{
		"name": "Acme Tours", "timeZone": "Europe/Lisbon",
	})).json(c.t, &nt)
	return nt.Tenant, nt.ApiKey
}

func (c *client) newTour(key, name string) api.Tour {
	c.t.Helper()
	var tour api.Tour
	c.expect(201, c.do("POST", "/v1/tours", key, map[string]any{"name": name})).json(c.t, &tour)
	return tour
}

// Bookings and their changes are made only by reading emails, so tests insert them directly.

// insertBooking inserts an active booking for one adult.
func insertBooking(t *testing.T, tenantID, tourID uuid.UUID, platform, reference string, at time.Time) db.Booking {
	t.Helper()
	b, err := db.New(pool).CreateBooking(context.Background(), db.CreateBookingParams{
		ID:           uuid.Must(uuid.NewV7()),
		TenantID:     tenantID,
		TourID:       tourID,
		Status:       string(api.Active),
		ActivityTime: at,
		Adults:       1,
		Platform:     platform,
		Reference:    reference,
	})
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// insertEmail inserts a processed email.
func insertEmail(t *testing.T, tenantID uuid.UUID) db.Email {
	t.Helper()
	id := uuid.Must(uuid.NewV7())
	now := time.Now()
	e, err := db.New(pool).InsertEmail(context.Background(), db.InsertEmailParams{
		ID: id, TenantID: tenantID, ReceivedAt: now, EnvelopeFrom: "a@b", FromHeader: "c@d", Subject: "s",
		Status: "processed", ProcessedAt: &now, Sha256: id[:], Size: 1,
	})
	if err != nil {
		t.Fatal(err)
	}
	return e
}

func insertChange(t *testing.T, b db.Booking, emailID uuid.UUID, action, summary, fields string) {
	t.Helper()
	_, err := db.New(pool).InsertBookingChange(context.Background(), db.InsertBookingChangeParams{
		ID: uuid.Must(uuid.NewV7()), TenantID: b.TenantID, BookingID: b.ID, EmailID: emailID,
		Action: action, Summary: summary, Fields: []byte(fields),
	})
	if err != nil {
		t.Fatal(err)
	}
}
