// Package inbound stores emails handed over by the mail receiver.
package inbound

import (
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jhillyerd/enmime/v2"

	"github.com/zontiqlabs/tourgarden/internal/db"
)

// Outcome is what happened to a received email.
type Outcome int

const (
	Stored Outcome = iota
	Duplicate
	UnknownRecipient
)

// Email statuses, as stored in the database.
const (
	StatusPending   = "pending"
	StatusProcessed = "processed"
	StatusFailed    = "failed"
)

type Receiver struct {
	store *db.Store
	now   func() time.Time
}

func NewReceiver(store *db.Store) *Receiver {
	return &Receiver{store: store, now: time.Now}
}

var tagPattern = regexp.MustCompile(`^[a-z2-7]{10}$`)

// TenantTag returns the inbound tag in an envelope recipient such as "bookings+k7f3q6x2mz@example.com",
// or "" if it has none.
func TenantTag(envelopeTo string) string {
	addr := strings.TrimSpace(envelopeTo)
	addr = strings.TrimSuffix(strings.TrimPrefix(addr, "<"), ">")
	at := strings.LastIndexByte(addr, '@')
	if at < 0 {
		return ""
	}
	_, tag, ok := strings.Cut(addr[:at], "+")
	if !ok {
		return ""
	}
	tag = strings.ToLower(tag)
	if !tagPattern.MatchString(tag) {
		return ""
	}
	return tag
}

// Receive stores body for the tenant named by envelopeTo.
func (r *Receiver) Receive(ctx context.Context, envelopeTo, envelopeFrom string, body io.Reader) (Outcome, error) {
	tag := TenantTag(envelopeTo)
	if tag == "" {
		return UnknownRecipient, nil
	}
	tenant, err := r.store.GetTenantByInboundTag(ctx, tag)
	if db.IsNotFound(err) {
		return UnknownRecipient, nil
	}
	if err != nil {
		return 0, fmt.Errorf("find tenant: %w", err)
	}

	raw, err := io.ReadAll(body)
	if err != nil {
		return 0, fmt.Errorf("read email: %w", err)
	}
	sum := sha256.Sum256(raw)
	id, err := uuid.NewV7()
	if err != nil {
		return 0, err
	}
	from, subject := headers(raw)
	now := r.now().UTC()
	params := db.InsertEmailParams{
		ID:           id,
		TenantID:     tenant.ID,
		ReceivedAt:   now,
		EnvelopeFrom: envelopeFrom,
		FromHeader:   from,
		Subject:      subject,
		Status:       StatusPending,
		Sha256:       sum[:],
		Size:         int64(len(raw)),
	}
	if tenant.Disabled {
		reason := "the tenant was disabled"
		params.Status, params.FailureReason, params.ProcessedAt = StatusFailed, &reason, &now
	}

	outcome := Stored
	err = r.store.WithTx(ctx, func(q *db.Queries) error {
		_, err := q.InsertEmail(ctx, params)
		if db.IsNotFound(err) {
			outcome = Duplicate
			return nil
		}
		if err != nil {
			return fmt.Errorf("insert email: %w", err)
		}
		if err := q.InsertEmailRaw(ctx, db.InsertEmailRawParams{EmailID: id, Data: raw}); err != nil {
			return fmt.Errorf("insert raw email: %w", err)
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	return outcome, nil
}

// headers returns the decoded From and Subject headers of a raw email. Either is "" if missing or
// unreadable: a malformed email is still stored. Encoded words in an unknown charset are kept as is.
func headers(raw []byte) (from, subject string) {
	h, err := enmime.DecodeHeaders(raw)
	if err != nil {
		return "", ""
	}
	return h.Get("From"), h.Get("Subject")
}
