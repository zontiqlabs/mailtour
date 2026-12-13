package inbound

import (
	"errors"
	"testing"
)

// cloudflare is the mail receiver's header in the format Cloudflare writes it (anonymized).
const cloudflare = "Authentication-Results: mx.cloudflare.net;\r\n" +
	"\tdkim=pass header.i=@t1.viator.com header.s=scph0119 header.b=tGF2fANr;\r\n" +
	"\tdmarc=pass header.from=t1.viator.com policy.dmarc=quarantine;\r\n" +
	"\tspf=none (mx.cloudflare.net: no SPF records found for postmaster@mta.example.net) smtp.helo=mta.example.net;\r\n" +
	"\tspf=pass (mx.cloudflare.net: domain of jane+caf_=bookings=x.example@gmail.com designates 192.0.2.1 as permitted sender) smtp.mailfrom=\"jane+caf_=bookings=x.example@gmail.com\";\r\n" +
	"\tarc=none smtp.remote-ip=192.0.2.1\r\n"

const viatorFrom = "From: Viator <no-reply@t1.viator.com>\r\n"

func TestCheck(t *testing.T) {
	onlyJane := func(m string) (bool, error) { return m == "jane@gmail.com", nil }
	for _, tc := range []struct{ name, raw, want string }{
		{"passes", cloudflare + viatorFrom, ""},
		{"not a platform: no DKIM needed",
			"Authentication-Results: mx.cloudflare.net; spf=pass smtp.mailfrom=jane@gmail.com\r\nFrom: Google <forwarding-noreply@google.com>\r\n", ""},
		{"no header", viatorFrom, "no authentication results from the mail receiver"},
		{"another receiver on top", "Authentication-Results: mx.google.com; spf=pass smtp.mailfrom=jane@gmail.com\r\n" + cloudflare + viatorFrom,
			"no authentication results from the mail receiver"},
		{"forged header below the receiver's",
			"Authentication-Results: mx.cloudflare.net; spf=pass smtp.mailfrom=eve@evil.example\r\n" + cloudflare + viatorFrom,
			"forwarded by eve@evil.example, which is not an allowed sender"},
		{"spf fail", "Authentication-Results: mx.cloudflare.net; spf=fail smtp.mailfrom=jane@gmail.com\r\n" + viatorFrom,
			"SPF did not pass for jane@gmail.com (fail)"},
		{"only a helo pass", "Authentication-Results: mx.cloudflare.net; spf=pass smtp.helo=mail.gmail.com\r\n" + viatorFrom,
			"no SPF result for the envelope sender"},
		{"microsoft srs", "Authentication-Results: mx.cloudflare.net; spf=pass smtp.mailfrom=\"Jane+SRS=abc=12=t1.viator.com=no-reply@gmail.com\"; dkim=pass header.d=viator.com\r\n" + viatorFrom, ""},
		{"not signed by the platform",
			"Authentication-Results: mx.cloudflare.net; spf=pass smtp.mailfrom=jane@gmail.com; dkim=pass header.d=sendgrid.info; dkim=fail header.d=t1.viator.com\r\n" + viatorFrom,
			"not signed (DKIM) by viator.com or tripadvisor.com"},
		{"lookalike domain", "Authentication-Results: mx.cloudflare.net; spf=pass smtp.mailfrom=jane@gmail.com; dkim=pass header.d=evilviator.com\r\n" + viatorFrom,
			"not signed (DKIM) by viator.com or tripadvisor.com"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := check(readHeader([]byte(tc.raw+"Message-ID: <a@b>\r\n\r\nbody")), onlyJane)
			if err != nil || got != tc.want {
				t.Errorf("check() = %q, %v, want %q", got, err, tc.want)
			}
		})
	}

	boom := errors.New("boom")
	if _, err := check(readHeader([]byte(cloudflare+viatorFrom+"\r\n")), func(string) (bool, error) { return false, boom }); !errors.Is(err, boom) {
		t.Errorf("lookup error: %v", err)
	}
}

func TestSenderMailbox(t *testing.T) {
	for _, tc := range []struct{ in, want string }{
		{"jane@gmail.com", "jane@gmail.com"},
		{"<Jane.Doe@Example.com>", "jane.doe@example.com"},
		{"jane+caf_=bookings=inbound.example.com@gmail.com", "jane@gmail.com"},
		{"jane+SRS=Hash=TT=viator.com=no-reply@example.com", "jane@example.com"},
		{"SRS0=hash=tt=viator.com=no-reply@forwarder.example", "srs0=hash=tt=viator.com=no-reply@forwarder.example"},
		{"+tag@example.com", ""},
		{"jane@", ""},
		{"jane", ""},
		{"", ""},
	} {
		if got := senderMailbox(tc.in); got != tc.want {
			t.Errorf("senderMailbox(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}
