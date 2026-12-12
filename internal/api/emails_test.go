package api_test

import (
	"bytes"
	"fmt"
	"net/http"
	"testing"

	"github.com/zontiqlabs/tourgarden/internal/api"
)

func rawEmail(subject string) []byte {
	return []byte(fmt.Sprintf("From: =?UTF-8?B?R2V0WW91ckd1aWRl?= <no-reply@example.com>\r\n"+
		"Subject: %s\r\nMessage-ID: <%s@example.com>\r\n\r\nBooking details.\r\n", subject, subject))
}

func (c *client) receive(tag string, body []byte) (int, api.InboundEmailResult) {
	c.t.Helper()
	r := c.do("POST", "/v1/inbound-emails", inboundKey, body,
		"Content-Type", "message/rfc822",
		"X-Envelope-To", "bookings+"+tag+"@inbound.example.com",
		"X-Envelope-From", "forwarder@example.com",
	)
	var result api.InboundEmailResult
	if r.status < 300 {
		r.json(c.t, &result)
	}
	return r.status, result
}

func TestInboundEmails(t *testing.T) {
	c := newClient(t)
	tenant, key := c.newTenant()
	_, otherKey := c.newTenant()

	raw := rawEmail("Booking-1")
	if status, res := c.receive(tenant.InboundTag, raw); status != 202 || res.Result != api.Stored {
		t.Fatalf("receive: %d %s", status, res.Result)
	}
	if status, res := c.receive(tenant.InboundTag, raw); status != 200 || res.Result != api.Duplicate {
		t.Errorf("duplicate: %d %s", status, res.Result)
	}
	// The tag is case-insensitive.
	if status, res := c.receive(string(bytes.ToUpper([]byte(tenant.InboundTag))), rawEmail("Booking-2")); status != 202 || res.Result != api.Stored {
		t.Errorf("upper-case tag: %d %s", status, res.Result)
	}
	if status, res := c.receive("zzzzzzzzzz", raw); status != 200 || res.Result != api.UnknownRecipient {
		t.Errorf("unknown tag: %d %s", status, res.Result)
	}

	// Auth, content type and size.
	c.expect(401, c.do("POST", "/v1/inbound-emails", masterKey, raw,
		"Content-Type", "message/rfc822", "X-Envelope-To", "a@b", "X-Envelope-From", "c@d"))
	c.expect(400, c.do("POST", "/v1/inbound-emails", inboundKey, raw,
		"Content-Type", "text/plain", "X-Envelope-To", "a@b", "X-Envelope-From", "c@d"))
	c.expect(400, c.do("POST", "/v1/inbound-emails", inboundKey, raw, "Content-Type", "message/rfc822"))
	c.expect(413, c.do("POST", "/v1/inbound-emails", inboundKey, make([]byte, 10<<20+1),
		"Content-Type", "message/rfc822", "X-Envelope-To", "bookings+"+tenant.InboundTag+"@x", "X-Envelope-From", "c@d"))

	// Listing and paging, newest first.
	var page api.EmailPage
	c.expect(200, c.do("GET", "/v1/emails?limit=1", key, nil)).json(t, &page)
	if len(page.Items) != 1 || page.Items[0].Subject != "Booking-2" || page.NextCursor == nil {
		t.Fatalf("first page %+v", page)
	}
	c.expect(200, c.do("GET", "/v1/emails?limit=1&cursor="+*page.NextCursor, key, nil)).json(t, &page)
	if len(page.Items) != 1 || page.NextCursor != nil {
		t.Fatalf("second page %+v", page)
	}
	email := page.Items[0]
	if email.Subject != "Booking-1" || email.From != "GetYourGuide <no-reply@example.com>" ||
		email.EnvelopeFrom != "forwarder@example.com" || email.Status != api.Pending {
		t.Errorf("email %+v", email)
	}

	id := email.Id.String()
	c.expect(404, c.do("GET", "/v1/emails/"+id, otherKey, nil))
	r := c.expect(200, c.do("GET", "/v1/emails/"+id+"/raw", key, nil))
	if !bytes.Equal(r.body, raw) || r.header.Get("Content-Type") != "message/rfc822" {
		t.Errorf("raw email %q (%s)", r.body, r.header.Get("Content-Type"))
	}
	c.expect(404, c.do("GET", "/v1/emails/"+id+"/raw", otherKey, nil))

	// Pending emails cannot be retried.
	c.expect(409, c.do("POST", "/v1/emails/"+id+"/retry", key, nil))
	c.expect(404, c.do("POST", "/v1/emails/0190c3a0-0000-7000-8000-000000000000/retry", key, nil))
}

func TestInboundEmailDisabledTenant(t *testing.T) {
	c := newClient(t)
	tenant, _ := c.newTenant()
	c.expect(http.StatusOK, c.do("PATCH", "/v1/tenants/"+tenant.Id.String(), masterKey, map[string]any{"disabled": true}))
	if status, res := c.receive(tenant.InboundTag, rawEmail("x")); status != 202 || res.Result != api.Stored {
		t.Fatalf("receive: %d %s", status, res.Result)
	}

	// Re-enable to read it back: stored as failed, and a failed email can be retried.
	c.expect(200, c.do("PATCH", "/v1/tenants/"+tenant.Id.String(), masterKey, map[string]any{"disabled": false}))
	var rotated api.TenantApiKey
	c.expect(200, c.do("POST", "/v1/tenants/"+tenant.Id.String()+"/rotate-key", masterKey, nil)).json(t, &rotated)
	var page api.EmailPage
	c.expect(200, c.do("GET", "/v1/emails", rotated.ApiKey, nil)).json(t, &page)
	if len(page.Items) != 1 || page.Items[0].Status != api.Failed {
		t.Fatalf("emails %+v", page.Items)
	}
	var retried api.Email
	c.expect(200, c.do("POST", "/v1/emails/"+page.Items[0].Id.String()+"/retry", rotated.ApiKey, nil)).json(t, &retried)
	if retried.Status != api.Pending {
		t.Errorf("status %s after retry", retried.Status)
	}
}
