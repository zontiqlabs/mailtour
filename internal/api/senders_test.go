package api_test

import (
	"testing"

	"github.com/zontiqlabs/tourgarden/internal/api"
)

func TestAllowedSenders(t *testing.T) {
	c := newClient(t)
	_, key := c.newTenant()
	_, otherKey := c.newTenant()

	var created api.AllowedSender
	c.expect(201, c.do("POST", "/v1/allowed-senders", key, map[string]any{"email": " Jane.Doe@Example.com "})).json(t, &created)
	if created.Email != "jane.doe@example.com" || created.CreatedAt.IsZero() {
		t.Errorf("created %+v", created)
	}
	c.expect(409, c.do("POST", "/v1/allowed-senders", key, map[string]any{"email": "JANE.DOE@example.com"}))
	// Another tenant may allow the same mailbox.
	c.expect(201, c.do("POST", "/v1/allowed-senders", otherKey, map[string]any{"email": "jane.doe@example.com"}))

	for _, bad := range []string{"jane+bookings@example.com", "Jane <jane@example.com>", "jane", "jane@", "a@b@c", ""} {
		c.expect(400, c.do("POST", "/v1/allowed-senders", key, map[string]any{"email": bad}))
	}

	var list api.AllowedSenderList
	c.expect(200, c.do("GET", "/v1/allowed-senders", key, nil)).json(t, &list)
	if len(list.Items) != 1 || list.Items[0].Id != created.Id {
		t.Errorf("list %+v", list.Items)
	}

	id := created.Id.String()
	c.expect(404, c.do("DELETE", "/v1/allowed-senders/"+id, otherKey, nil))
	c.expect(204, c.do("DELETE", "/v1/allowed-senders/"+id, key, nil))
	c.expect(404, c.do("DELETE", "/v1/allowed-senders/"+id, key, nil))
	c.expect(200, c.do("GET", "/v1/allowed-senders", key, nil)).json(t, &list)
	if len(list.Items) != 0 {
		t.Errorf("list after delete %+v", list.Items)
	}
	c.expect(401, c.do("GET", "/v1/allowed-senders", adminKey, nil))
}
