package process

import (
	"time"

	"github.com/google/uuid"

	"github.com/zontiqlabs/tourgarden/internal/db"
	"github.com/zontiqlabs/tourgarden/internal/extract"
)

// fields are the booking values an email can change.
type fields struct {
	TourID                                     uuid.UUID
	Status                                     string
	ActivityTime                               time.Time
	Adults, Children, Infants, Seniors         int32
	CustomerName, CustomerPhone, CustomerEmail *string
	PickupAddress                              *string
}

func fieldsOf(b db.Booking) fields {
	return fields{
		TourID:        b.TourID,
		Status:        b.Status,
		ActivityTime:  b.ActivityTime,
		Adults:        b.Adults,
		Children:      b.Children,
		Infants:       b.Infants,
		Seniors:       b.Seniors,
		CustomerName:  b.CustomerName,
		CustomerPhone: b.CustomerPhone,
		CustomerEmail: b.CustomerEmail,
		PickupAddress: b.PickupAddress,
	}
}

// overlay sets every value the email gives. Tickets replace all four counts.
func (f *fields) overlay(v extract.Values) {
	if v.TourID != nil {
		f.TourID = *v.TourID
	}
	if v.ActivityTime != nil {
		f.ActivityTime = *v.ActivityTime
	}
	if t := v.Tickets; t != nil {
		f.Adults, f.Children, f.Infants, f.Seniors = int32(t.Adults), int32(t.Children), int32(t.Infants), int32(t.Seniors)
	}
	setString(&f.CustomerName, v.CustomerName)
	setString(&f.CustomerPhone, v.CustomerPhone)
	setString(&f.CustomerEmail, v.CustomerEmail)
	setString(&f.PickupAddress, v.PickupAddress)
}

func setString(dst **string, v *string) {
	if v != nil {
		s := *v
		*dst = &s
	}
}

// fieldChange is one entry of a booking change's fields, as the API shows it (FieldChange).
type fieldChange struct {
	Field string `json:"field"`
	From  any    `json:"from,omitempty"`
	To    any    `json:"to,omitempty"`
}

// diff lists the fields that differ between before and after, using the API's field paths. With
// no before (a new booking) it lists every field that is set, without from.
func diff(before *fields, after fields) []fieldChange {
	var b fields
	if before != nil {
		b = *before
	}
	changes := []fieldChange{}
	add := func(field string, changed bool, from, to any) {
		if !changed {
			return
		}
		c := fieldChange{Field: field, To: to}
		if before != nil {
			c.From = from
		}
		changes = append(changes, c)
	}
	add("tourId", b.TourID != after.TourID, optUUID(b.TourID), optUUID(after.TourID))
	add("status", b.Status != after.Status, optString(b.Status), optString(after.Status))
	add("activityTime", !b.ActivityTime.Equal(after.ActivityTime), optTime(b.ActivityTime), optTime(after.ActivityTime))
	add("tickets.adults", b.Adults != after.Adults, b.Adults, after.Adults)
	add("tickets.children", b.Children != after.Children, b.Children, after.Children)
	add("tickets.infants", b.Infants != after.Infants, b.Infants, after.Infants)
	add("tickets.seniors", b.Seniors != after.Seniors, b.Seniors, after.Seniors)
	for _, s := range []struct {
		field         string
		before, after *string
	}{
		{"customer.name", b.CustomerName, after.CustomerName},
		{"customer.phone", b.CustomerPhone, after.CustomerPhone},
		{"customer.email", b.CustomerEmail, after.CustomerEmail},
		{"pickupAddress", b.PickupAddress, after.PickupAddress},
	} {
		add(s.field, deref(s.before) != deref(s.after) || (s.before == nil) != (s.after == nil),
			optPtr(s.before), optPtr(s.after))
	}
	return changes
}

// The opt functions return nil (an absent from or to) for a value that is not set. A typed nil
// must not reach an any, since it would not be omitted.

func optUUID(id uuid.UUID) any {
	if id == uuid.Nil {
		return nil
	}
	return id.String()
}

func optString(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func optTime(t time.Time) any {
	if t.IsZero() {
		return nil
	}
	return t.UTC().Format(time.RFC3339)
}

func optPtr(s *string) any {
	if s == nil {
		return nil
	}
	return *s
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
