package api_test

import (
	"testing"
	"time"

	"github.com/zontiqlabs/tourgarden/internal/api"
)

func TestTours(t *testing.T) {
	c := newClient(t)
	tenant, key := c.newTenant()
	_, otherKey := c.newTenant()

	tour := c.newTour(key, "Sintra Day Trip")
	c.expect(409, c.do("POST", "/v1/tours", key, map[string]any{"name": "sintra day trip"}))
	c.expect(400, c.do("POST", "/v1/tours", key, map[string]any{"name": ""}))
	// Names are unique per tenant only.
	c.newTour(otherKey, "Sintra Day Trip")

	// Another tenant cannot see the tour.
	c.expect(404, c.do("GET", "/v1/tours/"+tour.Id.String(), otherKey, nil))

	var renamed api.Tour
	c.expect(200, c.do("PATCH", "/v1/tours/"+tour.Id.String(), key, map[string]any{"name": "Sintra"})).json(t, &renamed)
	if renamed.Name != "Sintra" {
		t.Errorf("name %q", renamed.Name)
	}
	other := c.newTour(key, "Lisbon Walk")
	c.expect(409, c.do("PATCH", "/v1/tours/"+other.Id.String(), key, map[string]any{"name": "SINTRA"}))

	var list api.TourList
	c.expect(200, c.do("GET", "/v1/tours", key, nil)).json(t, &list)
	if len(list.Items) != 2 {
		t.Errorf("%d tours, want 2", len(list.Items))
	}

	// A tour with bookings cannot be deleted.
	insertBooking(t, tenant.Id, tour.Id, "getyourguide", "GYG1", time.Date(2027, 1, 1, 10, 0, 0, 0, time.UTC))
	c.expect(409, c.do("DELETE", "/v1/tours/"+tour.Id.String(), key, nil))
	c.expect(204, c.do("DELETE", "/v1/tours/"+other.Id.String(), key, nil))
	c.expect(404, c.do("DELETE", "/v1/tours/"+other.Id.String(), key, nil))
}
