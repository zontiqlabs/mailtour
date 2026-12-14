package api

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/zontiqlabs/mailtour/internal/db"
)

const defaultPageLimit = 50

func pageLimit(limit *int32) int32 {
	if limit == nil {
		return defaultPageLimit
	}
	return *limit
}

// Cursors are opaque to clients: base64url-encoded JSON of the last item's sort key.

// bookingCursor is the last booking of a page: its sort key and ID. Sort is empty for
// activityTime, as in cursors from before bookings could be sorted otherwise.
type bookingCursor struct {
	Sort BookingSort `json:"s,omitempty"`
	Time time.Time   `json:"t"`
	ID   uuid.UUID   `json:"id"`
}

type emailCursor struct {
	ID uuid.UUID `json:"id"`
}

func encodeCursor(v any) *string {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	s := base64.RawURLEncoding.EncodeToString(b)
	return &s
}

func decodeCursor(s *string, v any) error {
	if s == nil {
		return nil
	}
	b, err := base64.RawURLEncoding.DecodeString(*s)
	if err != nil || json.Unmarshal(b, v) != nil {
		return badRequest("query parameter \"cursor\": not a cursor returned by this API")
	}
	return nil
}

func toTenant(t db.Tenant) Tenant {
	return Tenant{
		Id:         t.ID,
		Name:       t.Name,
		TimeZone:   t.TimeZone,
		InboundTag: t.InboundTag,
		Disabled:   t.Disabled,
		CreatedAt:  t.CreatedAt,
	}
}

func toTour(t db.Tour) Tour {
	return Tour{Id: t.ID, Name: t.Name, CreatedAt: t.CreatedAt}
}

func toAllowedSender(a db.AllowedSender) AllowedSender {
	return AllowedSender{Id: a.ID, Email: a.Email, CreatedAt: a.CreatedAt}
}

func toBooking(b db.Booking) Booking {
	out := Booking{
		Id:           b.ID,
		Platform:     b.Platform,
		Reference:    b.Reference,
		TourId:       b.TourID,
		Status:       BookingStatus(b.Status),
		ActivityTime: b.ActivityTime,
		Tickets: Tickets{
			Adults:   b.Adults,
			Children: b.Children,
			Infants:  b.Infants,
			Seniors:  b.Seniors,
		},
		PickupAddress: b.PickupAddress,
		CreatedAt:     b.CreatedAt,
		UpdatedAt:     b.UpdatedAt,
	}
	if b.CustomerName != nil || b.CustomerPhone != nil || b.CustomerEmail != nil {
		out.Customer = &Customer{Name: b.CustomerName, Phone: b.CustomerPhone, Email: b.CustomerEmail}
	}
	return out
}

func toEmail(e db.Email) Email {
	return Email{
		Id:            e.ID,
		ReceivedAt:    e.ReceivedAt,
		MessageId:     e.MessageID,
		EnvelopeFrom:  e.EnvelopeFrom,
		From:          e.FromHeader,
		Subject:       e.Subject,
		Status:        EmailStatus(e.Status),
		FailureReason: e.FailureReason,
		ProcessedAt:   e.ProcessedAt,
	}
}

func toBookingChange(c db.BookingChange) (BookingChange, error) {
	out := BookingChange{
		EmailId:   c.EmailID,
		Action:    BookingAction(c.Action),
		Summary:   c.Summary,
		CreatedAt: c.CreatedAt,
	}
	if err := json.Unmarshal(c.Fields, &out.Fields); err != nil {
		return BookingChange{}, fmt.Errorf("booking change %s: fields: %w", c.ID, err)
	}
	if out.Fields == nil {
		out.Fields = []FieldChange{}
	}
	return out, nil
}

func mapSlice[T, U any](in []T, f func(T) U) []U {
	out := make([]U, len(in))
	for i, v := range in {
		out[i] = f(v)
	}
	return out
}
