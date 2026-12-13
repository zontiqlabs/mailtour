package api_test

import (
	"bytes"
	"fmt"
	"net/http"
	"testing"

	"github.com/zontiqlabs/tourgarden/internal/api"
)

// passed is the mail receiver's Authentication-Results header for an email forwarded by
// forwarder@example.com (as Gmail sends it), with the given extra results.
func passed(results string) string {
	return "Authentication-Results: mx.cloudflare.net;\r\n" +
		"\tspf=pass (mx.cloudflare.net: domain of forwarder@example.com designates 192.0.2.1 as permitted sender)" +
		" smtp.mailfrom=\"forwarder+caf_=bookings=inbound.example.com@example.com\";" + results + "\r\n"
}

func rawEmail(subject string) []byte {
	return []byte(passed("") + fmt.Sprintf("From: =?UTF-8?B?R2V0WW91ckd1aWRl?= <no-reply@example.com>\r\n"+
		"Subject: %s\r\nMessage-ID: <%s@example.com>\r\n\r\nBooking details.\r\n", subject, subject))
}

// allow makes forwarder@example.com an allowed sender of the tenant with this key.
func (c *client) allow(key string) {
	c.t.Helper()
	c.expect(201, c.do("POST", "/v1/allowed-senders", key, map[string]any{"email": "Forwarder@example.com"}))
}

// failedEmail returns the tenant's failed email with this subject.
func (c *client) failedEmail(key, subject string) api.Email {
	c.t.Helper()
	var page api.EmailPage
	c.expect(200, c.do("GET", "/v1/emails?status=failed", key, nil)).json(c.t, &page)
	for _, e := range page.Items {
		if e.Subject == subject && e.FailureReason != nil {
			return e
		}
	}
	c.t.Fatalf("no failed email %q in %+v", subject, page.Items)
	return api.Email{}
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
	c.allow(key)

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
	c.expect(401, c.do("POST", "/v1/inbound-emails", adminKey, raw,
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
		email.EnvelopeFrom != "forwarder@example.com" || email.Status != api.Pending ||
		email.MessageId != "<Booking-1@example.com>" {
		t.Errorf("email %+v", email)
	}

	id := email.Id.String()
	c.expect(404, c.do("GET", "/v1/emails/"+id, otherKey, nil))
	r := c.expect(200, c.do("GET", "/v1/emails/"+id+"/raw", key, nil))
	if !bytes.Equal(r.body, raw) || r.header.Get("Content-Type") != "message/rfc822" {
		t.Errorf("raw email %q (%s)", r.body, r.header.Get("Content-Type"))
	}
	c.expect(404, c.do("GET", "/v1/emails/"+id+"/raw", otherKey, nil))
	if email.FailureReason != nil || email.ProcessedAt != nil {
		t.Errorf("pending email %+v", email)
	}

	// Filter by status.
	c.expect(200, c.do("GET", "/v1/emails?status=pending", key, nil)).json(t, &page)
	if len(page.Items) != 2 {
		t.Errorf("%d pending emails, want 2", len(page.Items))
	}
	c.expect(200, c.do("GET", "/v1/emails?status=failed", key, nil)).json(t, &page)
	if len(page.Items) != 0 {
		t.Errorf("%d failed emails, want 0", len(page.Items))
	}
	c.expect(400, c.do("GET", "/v1/emails?status=lost", key, nil))
	c.expect(404, c.do("POST", "/v1/emails/"+id+"/retry", key, nil)) // no retry
}

func TestInboundEmailDisabledTenant(t *testing.T) {
	c := newClient(t)
	tenant, _ := c.newTenant()
	c.expect(http.StatusOK, c.do("PATCH", "/v1/tenants/"+tenant.Id.String(), adminKey, map[string]any{"disabled": true}))
	if status, res := c.receive(tenant.InboundTag, rawEmail("x")); status != 202 || res.Result != api.Stored {
		t.Fatalf("receive: %d %s", status, res.Result)
	}

	// Re-enable to read it back: stored as failed, with the reason.
	c.expect(200, c.do("PATCH", "/v1/tenants/"+tenant.Id.String(), adminKey, map[string]any{"disabled": false}))
	var rotated api.NewTenantKey
	c.expect(200, c.do("POST", "/v1/tenants/"+tenant.Id.String()+"/rotate-key", adminKey, nil)).json(t, &rotated)
	var page api.EmailPage
	c.expect(200, c.do("GET", "/v1/emails?status=failed", rotated.Key, nil)).json(t, &page)
	if len(page.Items) != 1 {
		t.Fatalf("emails %+v", page.Items)
	}
	if e := page.Items[0]; e.Status != api.Failed || e.FailureReason == nil ||
		*e.FailureReason != "the tenant was disabled" || e.ProcessedAt == nil {
		t.Errorf("email %+v", e)
	}
}

func TestInboundEmailMessageID(t *testing.T) {
	c := newClient(t)
	tenant, key := c.newTenant()
	c.allow(key)

	noID := []byte(passed("") + "From: a@example.com\r\nSubject: x\r\n\r\nHi\r\n")
	r := c.expect(400, c.do("POST", "/v1/inbound-emails", inboundKey, noID, "Content-Type", "message/rfc822",
		"X-Envelope-To", "bookings+"+tenant.InboundTag+"@x", "X-Envelope-From", "c@d"))
	if !bytes.Contains(r.body, []byte("Message-ID")) {
		t.Errorf("body %s", r.body)
	}

	// A retried delivery with other added headers is still a duplicate.
	if status, res := c.receive(tenant.InboundTag, rawEmail("Same")); status != 202 || res.Result != api.Stored {
		t.Fatalf("receive: %d %s", status, res.Result)
	}
	retried := append([]byte("Received: from somewhere\r\n"), rawEmail("Same")...)
	if status, res := c.receive(tenant.InboundTag, retried); status != 200 || res.Result != api.Duplicate {
		t.Errorf("retry: %d %s", status, res.Result)
	}
}

func TestInboundEmailChecks(t *testing.T) {
	c := newClient(t)
	tenant, key := c.newTenant()

	// No allowed senders yet.
	if status, res := c.receive(tenant.InboundTag, rawEmail("Confirm forwarding")); status != 202 || res.Result != api.Stored {
		t.Fatalf("receive: %d %s", status, res.Result)
	}
	want := "forwarded by forwarder+caf_=bookings=inbound.example.com@example.com, which is not an allowed sender"
	if e := c.failedEmail(key, "Confirm forwarding"); *e.FailureReason != want || e.ProcessedAt == nil {
		t.Errorf("email %+v %q", e, *e.FailureReason)
	}

	// A platform's email must be signed by the platform.
	c.allow(key)
	gyg := func(subject, results string) []byte {
		return []byte(passed(results) + "From: GetYourGuide <do-not-reply@notification.getyourguide.com>\r\n" +
			"Subject: " + subject + "\r\nMessage-ID: <" + subject + "@getyourguide.com>\r\n\r\nBooking\r\n")
	}
	c.receive(tenant.InboundTag, gyg("Signed", "\r\n\tdkim=pass header.i=@notification.getyourguide.com header.s=s1;"+
		"\r\n\tdkim=pass header.d=sendgrid.info"))
	c.receive(tenant.InboundTag, gyg("Unsigned", "\r\n\tdkim=pass header.d=sendgrid.info"))
	if e := c.failedEmail(key, "Unsigned"); *e.FailureReason != "not signed (DKIM) by getyourguide.com" {
		t.Errorf("reason %q", *e.FailureReason)
	}
	var page api.EmailPage
	c.expect(200, c.do("GET", "/v1/emails?status=pending", key, nil)).json(t, &page)
	if len(page.Items) != 1 || page.Items[0].Subject != "Signed" {
		t.Errorf("pending %+v", page.Items)
	}
}
