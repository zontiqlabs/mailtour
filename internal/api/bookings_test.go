package api_test

import (
	"fmt"
	"net/url"
	"testing"
	"time"

	"github.com/zontiqlabs/tourgarden/internal/api"
)

func TestBookings(t *testing.T) {
	c := newClient(t)
	_, key := c.newTenant()
	_, otherKey := c.newTenant()
	tour := c.newTour(key, "Sintra")
	otherTour := c.newTour(otherKey, "Porto")

	var b api.Booking
	c.expect(201, c.do("POST", "/v1/bookings", key, map[string]any{
		"tourId":        tour.Id,
		"activityTime":  "2027-03-01T09:00:00Z",
		"tickets":       map[string]any{"adults": 2, "children": 1},
		"customer":      map[string]any{"name": "Ana", "phone": "+351000"},
		"pickupAddress": "Hotel A",
	})).json(t, &b)
	if b.Status != api.Active || b.Tickets.Adults != 2 || b.Tickets.Children != 1 || b.Source != nil {
		t.Errorf("created %+v", b)
	}
	if b.Customer == nil || *b.Customer.Name != "Ana" || b.Customer.Email != nil {
		t.Errorf("customer %+v", b.Customer)
	}

	// Validation and business rules.
	c.expect(400, c.do("POST", "/v1/bookings", key, map[string]any{
		"tourId": tour.Id, "activityTime": "2027-03-01T09:00:00Z", "tickets": map[string]any{},
	}))
	c.expect(400, c.do("POST", "/v1/bookings", key, map[string]any{
		"tourId": tour.Id, "activityTime": "2027-03-01T09:00:00Z", "tickets": map[string]any{"adults": -1},
	}))
	c.expect(400, c.do("POST", "/v1/bookings", key, map[string]any{ // another tenant's tour
		"tourId": otherTour.Id, "activityTime": "2027-03-01T09:00:00Z", "tickets": map[string]any{"adults": 1},
	}))
	c.expect(404, c.do("GET", "/v1/bookings/"+b.Id.String(), otherKey, nil))

	// Merge patch: null clears, absent keeps, objects merge.
	var patched api.Booking
	c.expect(200, c.do("PATCH", "/v1/bookings/"+b.Id.String(), key, map[string]any{
		"status":        "canceled",
		"tickets":       map[string]any{"children": 0},
		"customer":      map[string]any{"phone": nil, "email": "ana@example.com"},
		"pickupAddress": nil,
	})).json(t, &patched)
	if patched.Status != api.Canceled || patched.Tickets.Adults != 2 || patched.Tickets.Children != 0 {
		t.Errorf("patched %+v", patched)
	}
	if patched.Customer == nil || *patched.Customer.Name != "Ana" || patched.Customer.Phone != nil ||
		*patched.Customer.Email != "ana@example.com" || patched.PickupAddress != nil {
		t.Errorf("patched customer %+v, pickup %v", patched.Customer, patched.PickupAddress)
	}
	c.expect(200, c.do("PATCH", "/v1/bookings/"+b.Id.String(), key, map[string]any{"customer": nil})).json(t, &patched)
	if patched.Customer != nil {
		t.Errorf("customer not cleared: %+v", patched.Customer)
	}
	c.expect(400, c.do("PATCH", "/v1/bookings/"+b.Id.String(), key, map[string]any{
		"tickets": map[string]any{"adults": 0},
	}))
	c.expect(400, c.do("PATCH", "/v1/bookings/"+b.Id.String(), key, map[string]any{"tourId": otherTour.Id}))
	c.expect(400, c.do("PATCH", "/v1/bookings/"+b.Id.String(), key, map[string]any{"status": "lost"}))

	c.expect(204, c.do("DELETE", "/v1/bookings/"+b.Id.String(), key, nil))
	c.expect(404, c.do("GET", "/v1/bookings/"+b.Id.String(), key, nil))
}

func TestBookingPaging(t *testing.T) {
	c := newClient(t)
	_, key := c.newTenant()
	tour := c.newTour(key, "Sintra")
	other := c.newTour(key, "Porto")

	start := time.Date(2027, 5, 1, 9, 0, 0, 0, time.UTC)
	for i := range 7 {
		c.expect(201, c.do("POST", "/v1/bookings", key, map[string]any{
			"tourId": tour.Id,
			// Two bookings share each time, to exercise the (time, id) cursor.
			"activityTime": start.Add(time.Duration(i/2) * time.Hour),
			"tickets":      map[string]any{"adults": 1},
		}))
	}
	c.expect(201, c.do("POST", "/v1/bookings", key, map[string]any{
		"tourId": other.Id, "activityTime": start, "tickets": map[string]any{"adults": 1},
	}))

	var all []api.Booking
	query := url.Values{"limit": {"3"}, "tourId": {tour.Id.String()}}
	for pages := 0; ; pages++ {
		if pages > 5 {
			t.Fatal("too many pages")
		}
		var page api.BookingPage
		c.expect(200, c.do("GET", "/v1/bookings?"+query.Encode(), key, nil)).json(t, &page)
		all = append(all, page.Items...)
		if page.NextCursor == nil {
			break
		}
		query.Set("cursor", *page.NextCursor)
	}
	if len(all) != 7 {
		t.Fatalf("%d bookings, want 7", len(all))
	}
	seen := map[string]bool{}
	for i, b := range all {
		if seen[b.Id.String()] {
			t.Errorf("booking %s twice", b.Id)
		}
		seen[b.Id.String()] = true
		if i > 0 && b.ActivityTime.Before(all[i-1].ActivityTime) {
			t.Errorf("not sorted at %d", i)
		}
	}

	var window api.BookingPage
	q := url.Values{
		"activityFrom": {start.Add(time.Hour).Format(time.RFC3339)},
		"activityTo":   {start.Add(3 * time.Hour).Format(time.RFC3339)},
	}
	c.expect(200, c.do("GET", "/v1/bookings?"+q.Encode(), key, nil)).json(t, &window)
	if len(window.Items) != 4 {
		t.Errorf("%d bookings in window, want 4", len(window.Items))
	}

	c.expect(400, c.do("GET", "/v1/bookings?cursor=garbage!", key, nil))
	c.expect(400, c.do("GET", fmt.Sprintf("/v1/bookings?limit=%d", 201), key, nil))
}
