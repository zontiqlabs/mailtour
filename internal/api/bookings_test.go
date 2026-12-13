package api_test

import (
	"context"
	"fmt"
	"net/url"
	"testing"
	"time"

	"github.com/zontiqlabs/tourgarden/internal/api"
)

func TestBookings(t *testing.T) {
	c := newClient(t)
	tenant, key := c.newTenant()
	_, otherKey := c.newTenant()
	tour := c.newTour(key, "Sintra")
	at := time.Date(2027, 3, 1, 9, 0, 0, 0, time.UTC)
	gyg := insertBooking(t, tenant.Id, tour.Id, "getyourguide", "GYG1", at)
	insertBooking(t, tenant.Id, tour.Id, "viator", "BR-1", at)

	var b api.Booking
	c.expect(200, c.do("GET", "/v1/bookings/"+gyg.ID.String(), key, nil)).json(t, &b)
	if b.Platform != "getyourguide" || b.Reference != "GYG1" || b.Status != api.Active ||
		b.Tickets.Adults != 1 || !b.ActivityTime.Equal(at) || !b.UpdatedAt.Equal(b.CreatedAt) || b.Customer != nil {
		t.Errorf("booking %+v", b)
	}
	c.expect(404, c.do("GET", "/v1/bookings/"+gyg.ID.String(), otherKey, nil))

	// Bookings are read-only.
	c.expect(405, c.do("POST", "/v1/bookings", key, map[string]any{}))
	c.expect(405, c.do("PATCH", "/v1/bookings/"+gyg.ID.String(), key, map[string]any{"status": "canceled"}))
	c.expect(405, c.do("DELETE", "/v1/bookings/"+gyg.ID.String(), key, nil))

	list := func(query url.Values) []api.Booking {
		t.Helper()
		var page api.BookingPage
		c.expect(200, c.do("GET", "/v1/bookings?"+query.Encode(), key, nil)).json(t, &page)
		return page.Items
	}
	if got := list(url.Values{"platform": {"viator"}}); len(got) != 1 || got[0].Reference != "BR-1" {
		t.Errorf("platform filter: %+v", got)
	}
	if got := list(url.Values{"platform": {"getyourguide"}, "reference": {"GYG1"}}); len(got) != 1 || got[0].Id != gyg.ID {
		t.Errorf("reference filter: %+v", got)
	}

	// updatedSince: an email changes the GetYourGuide booking later.
	since := b.UpdatedAt.Add(time.Second)
	if got := list(url.Values{"updatedSince": {since.Format(time.RFC3339Nano)}}); len(got) != 0 {
		t.Errorf("updatedSince before any change: %+v", got)
	}
	if _, err := pool.Exec(context.Background(), "UPDATE bookings SET updated_at = $1 WHERE id = $2", since, gyg.ID); err != nil {
		t.Fatal(err)
	}
	if got := list(url.Values{"updatedSince": {since.Format(time.RFC3339Nano)}}); len(got) != 1 || got[0].Id != gyg.ID {
		t.Errorf("updatedSince after a change: %+v", got)
	}
	c.expect(400, c.do("GET", "/v1/bookings?updatedSince=yesterday", key, nil))
}

func TestBookingChanges(t *testing.T) {
	c := newClient(t)
	tenant, key := c.newTenant()
	_, otherKey := c.newTenant()
	tour := c.newTour(key, "Sintra")
	b := insertBooking(t, tenant.Id, tour.Id, "getyourguide", "GYG1", time.Date(2027, 3, 1, 9, 0, 0, 0, time.UTC))
	created, changed := insertEmail(t, tenant.Id), insertEmail(t, tenant.Id)
	insertChange(t, b, created.ID, "create", "New booking for 1 adult.",
		`[{"field": "activityTime", "to": "2027-03-01T09:00:00Z"}, {"field": "tickets.adults", "to": 1}]`)
	insertChange(t, b, changed.ID, "update", "Moved to 10:00, pickup removed.",
		`[{"field": "activityTime", "from": "2027-03-01T09:00:00Z", "to": "2027-03-01T10:00:00Z"}, {"field": "pickupAddress", "from": "Hotel A"}]`)

	var list api.BookingChangeList
	c.expect(200, c.do("GET", "/v1/bookings/"+b.ID.String()+"/changes", key, nil)).json(t, &list)
	if len(list.Items) != 2 {
		t.Fatalf("changes %+v", list.Items)
	}
	first, second := list.Items[0], list.Items[1]
	if first.EmailId != created.ID || first.Action != api.Create || len(first.Fields) != 2 ||
		first.Fields[0].From != nil || first.Fields[1].To != float64(1) {
		t.Errorf("first change %+v", first)
	}
	if second.EmailId != changed.ID || second.Action != api.Update || second.Summary != "Moved to 10:00, pickup removed." ||
		second.Fields[0].From != "2027-03-01T09:00:00Z" || second.Fields[1].From != "Hotel A" || second.Fields[1].To != nil {
		t.Errorf("second change %+v", second)
	}

	// A booking without changes lists none; other tenants' bookings are not found.
	other := insertBooking(t, tenant.Id, tour.Id, "viator", "BR-1", time.Date(2027, 3, 1, 9, 0, 0, 0, time.UTC))
	r := c.expect(200, c.do("GET", "/v1/bookings/"+other.ID.String()+"/changes", key, nil))
	if string(r.body) != `{"items":[]}`+"\n" {
		t.Errorf("no changes: %s", r.body)
	}
	c.expect(404, c.do("GET", "/v1/bookings/"+b.ID.String()+"/changes", otherKey, nil))
}

func TestBookingPaging(t *testing.T) {
	c := newClient(t)
	tenant, key := c.newTenant()
	tour := c.newTour(key, "Sintra")
	other := c.newTour(key, "Porto")

	start := time.Date(2027, 5, 1, 9, 0, 0, 0, time.UTC)
	for i := range 7 {
		// Two bookings share each time, to exercise the (time, id) cursor.
		insertBooking(t, tenant.Id, tour.Id, "getyourguide", fmt.Sprintf("GYG%d", i), start.Add(time.Duration(i/2)*time.Hour))
	}
	insertBooking(t, tenant.Id, other.Id, "getyourguide", "GYG-other", start)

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
