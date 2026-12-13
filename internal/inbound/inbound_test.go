package inbound

import "testing"

func TestTenantTag(t *testing.T) {
	for _, tc := range []struct{ in, want string }{
		{"bookings+k7f3q6x2mz@example.com", "k7f3q6x2mz"},
		{"<bookings+K7F3Q6X2MZ@example.com>", "k7f3q6x2mz"},
		{" bookings+k7f3q6x2mz@example.com ", "k7f3q6x2mz"},
		{"bookings@example.com", ""},
		{"bookings+short@example.com", ""},
		{"bookings+k7f3q6x2mz0@example.com", ""}, // 11 characters
		{"bookings+k7f3q9x2m1@example.com", ""},  // 1 is not in the alphabet
		{"bookings+k7f3q6x2mz", ""},              // no domain
		{"", ""},
	} {
		if got := TenantTag(tc.in); got != tc.want {
			t.Errorf("TenantTag(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestHeaders(t *testing.T) {
	for _, tc := range []struct{ name, raw, from, subject string }{
		{"ascii", "From: Shop <a@example.com>\r\nSubject: New booking\r\n\r\nHi", "Shop <a@example.com>", "New booking"},
		{"windows-1251", "From: =?windows-1251?Q?=C1=F0=EE=ED=FC?= <a@example.com>\nSubject: x\n\nHi", "Бронь <a@example.com>", "x"},
		{"iso-2022-jp", "Subject: =?ISO-2022-JP?B?GyRCJWwlJCU3GyhC?=\n\nHi", "", "レイシ"},
		{"unknown charset", "Subject: =?x-unknown?Q?abc?=\n\nHi", "", "=?x-unknown?Q?abc?="},
		{"no headers", "garbage without headers", "", ""},
		{"empty", "", "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := readHeader([]byte(tc.raw))
			if h.from != tc.from || h.subject != tc.subject {
				t.Errorf("readHeader() = %q, %q, want %q, %q", h.from, h.subject, tc.from, tc.subject)
			}
		})
	}
}
