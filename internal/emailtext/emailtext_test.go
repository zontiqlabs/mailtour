package emailtext

import (
	"errors"
	"flag"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

var update = flag.Bool("update", false, "rewrite testdata/**/*.md from the current output")

// emails holds the test emails, one folder per platform, shared with other packages' tests.
const emails = "../../testdata/emails"

// TestGolden converts every test email and compares the result with testdata/<platform>/<name>.md.
// A new email needs its .md: create it with -update and review it. Run
// `go test ./internal/emailtext -update` after a deliberate change, then review the diff.
func TestGolden(t *testing.T) {
	var names []string // relative to emails, without .eml
	err := filepath.WalkDir(emails, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || filepath.Ext(path) != ".eml" {
			return err
		}
		rel, err := filepath.Rel(emails, path)
		names = append(names, strings.TrimSuffix(rel, ".eml"))
		return err
	})
	if err != nil || len(names) == 0 {
		t.Fatalf("no test emails: %v", err)
	}
	for _, name := range names {
		t.Run(name, func(t *testing.T) {
			raw, err := os.ReadFile(filepath.Join(emails, name+".eml"))
			if err != nil {
				t.Fatal(err)
			}
			got, err := Markdown(raw)
			if err != nil {
				t.Fatal(err)
			}
			golden := filepath.Join("testdata", name+".md")
			if *update {
				if err := os.MkdirAll(filepath.Dir(golden), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(golden, []byte(got+"\n"), 0o644); err != nil {
					t.Fatal(err)
				}
				return
			}
			want, err := os.ReadFile(golden)
			if err != nil {
				t.Fatal(err)
			}
			if got+"\n" != string(want) {
				t.Errorf("output differs from %s; run with -update and review the diff:\n%s", golden, got)
			}
		})
	}

	// A .md without its email is left over from a renamed or deleted email.
	goldens, err := filepath.Glob(filepath.Join("testdata", "*", "*.md"))
	if err != nil {
		t.Fatal(err)
	}
	for _, golden := range goldens {
		name := strings.TrimSuffix(strings.TrimPrefix(golden, "testdata"+string(filepath.Separator)), ".md")
		if _, err := os.Stat(filepath.Join(emails, name+".eml")); err != nil {
			t.Errorf("%s has no test email; delete it", golden)
		}
	}
}

// The real platform emails must shrink to about the size of the booking without losing it.
func TestRealEmails(t *testing.T) {
	cases := map[string][]string{
		"getyourguide/new-booking-1.eml": {
			"GYGT3ST1QW7M", "October 21, 2027, 9:45 AM", "2 x** Adults", "2 x** Children",
			"Rahul Mehta\ncustomer-1111111111111111@reply.getyourguide.com", "+123456789392",
			"Glass Resort, Tähtikuja 16",
		},
		"airbnb/new-booking.eml": {
			"HMTEST01", "Thu, December 23, 2027 · 8:30 PM – 11:30 PM EET", "2 adults",
			"Spot auroras and savor Finnish barbeque",
		},
		"getyourguide/new-booking-2.eml": {
			"GYGT3ST2BKXQ", "January 6, 2028, 9:45 AM", "2 x** Adults", "Mariana Costa", "+5511900000000",
			"Apukka Resort, Tutkijantie 28",
		},
		"viator/new-booking.eml": {
			"Booking Reference: BR-1000000001", "Travel Date: Mon, Sep 04, 2028",
			"Tour Grade: Reindeer Sleigh Ride in Rovaniemi 10:30", "Lead Traveler Name: john michael doe",
			"Travelers: 1 Adult", "GB+44 7700900123", "Hotel Pickup: Hotelli Aakenus",
		},
		"viator/booking-request.eml": {
			"Booking Request", "Booking Reference: BR-1000000002", "Travel Date: Mon, Dec 14, 2026",
			"Traveler Names: peter Smith, Emily Brown", "Travelers: 2 Adults", "Special Requirements: Vegetarian one person",
			"Hotel Pickup: Santa Claus Village",
		},
		"getyourguide/cancellation.eml": {
			"GYGT3ST3CNXL was cancelled", "Customer: **Laura Bianchi**",
			"Tour: **Rovaniemi: Northern Lights Hunt with Campfire BBQ & Snacks**", "Date: **December 8, 2027, 8:00 PM**",
			"Cancellation reason: **Bad weather conditions**",
		},
		// Airbnb cancellations have no confirmation code: only the guest, tour, date, time and guest count.
		"airbnb/guest-cancellation.eml": {
			"# Mei canceled their reservation", "Spot auroras and savor Finnish barbeque",
			"Friday, January 21 7:00 PM · 1 guest",
		},
		"airbnb/host-cancellation.eml": {
			"# You canceled this reservation", "Walk frozen waterfalls in Korouoma Canyon",
			"Sunday, December 12 10:00 AM · 2 guests",
		},
		// GetYourGuide shows a changed value as the new one followed by the old one crossed out.
		"getyourguide/change-date.eml": {
			"**GYGT3ST4DPRM**", "December 5, 2027 at 8:00 PM\n\n~~December 6, 2027 at 8:00 PM~~",
			"Number of participants\n\n2",
		},
		"getyourguide/change-date-pickup.eml": {
			"**GYGT3ST5EQSN**", "December 15, 2027 at 8:00 PM\n\n~~December 14, 2027 at 8:00 PM~~",
			"Lordin aukio 1, 96200 Rovaniemi, Finland", "~~Hostel Café Koti, Valtakatu, Rovaniemi, Finland~~",
		},
		// The changes list has the new date; "Travel Date" below it still shows the old one.
		"viator/amendment.eml": {
			"Booking Reference: #BR-1000000003", "Travel date changed from 16 Dec 2027 to 10 Dec 2027.",
			"to DEFAULT1 09:00 (TG2~09:00)", "Lead traveler name: Anna Smith",
		},
		"viator/cancellation.eml": {
			"This booking has been canceled.", "Booking Reference: #BR-1000000004",
			"Tour Option: Reindeer Sleigh Ride in Rovaniemi 10:30", "Travel Date: Wed, Dec 08, 2027",
			"Travelers: 2 Adults", "Lead Traveler Name: Helen Brown",
		},
		"airbnb/reminder.eml": {
			"Walk frozen waterfalls in Korouoma Canyon", "Sun, December 12, 2027 · 10:00 AM – 4:00 PM EET",
			"2 confirmed guests",
		},
		"getyourguide/cancellation-2.eml": {
			"Reference Number:\n\nGYGT3ST6FRTP", "Rossi Chiara Maria", "December 19, 2027, 9:45 AM",
		},
		"getyourguide/customer-message.eml": {
			"GYGT3ST5EQSN", "December 15, 2027, 8:00 PM", "I changed the evening", "Lordin aukio 1, 96200 Rovaniemi",
		},
		"viator/cancellation-2.eml": {
			"Booking Reference: #BR-1000000001", "Tour Option: Reindeer Sleigh Ride in Rovaniemi 10:30",
			"Travel Date: Mon, Sep 04, 2028", "Lead Traveler Name: john michael doe",
		},
		"airbnb/guest-message.eml": {
			"## Marta", "I'm changing my booking to Sunday evening.", "Rantakatu 1 A1, 96200 Rovaniemi, Finland.",
		},
	}
	for name, wants := range cases {
		t.Run(name, func(t *testing.T) {
			raw, err := os.ReadFile(filepath.Join(emails, name))
			if err != nil {
				t.Fatal(err)
			}
			got, err := Markdown(raw)
			if err != nil {
				t.Fatal(err)
			}
			for _, want := range wants {
				if !strings.Contains(got, want) {
					t.Errorf("missing %q", want)
				}
			}
			for _, bad := range []string{"http", "<td", "=3D", "](", "!["} {
				if strings.Contains(got, bad) {
					t.Errorf("contains %q", bad)
				}
			}
			if len(got) > 2000 {
				t.Errorf("%d bytes from %d; expected under 2000", len(got), len(raw))
			}
		})
	}
}

func htmlEmail(body string) []byte {
	return []byte("From: a@example.com\r\nSubject: s\r\nMIME-Version: 1.0\r\n" +
		"Content-Type: text/html; charset=utf-8\r\n\r\n<html><body>" + body + "</body></html>")
}

func TestHTML(t *testing.T) {
	cases := []struct{ name, html, want string }{
		{"link text kept, url dropped", `<a href="https://t.example/c?u=abcdef">Open booking</a>`, "Open booking"},
		{"bold link", `Ref <a href="https://t.example/c"><b>GYG123</b></a>`, "Ref **GYG123**"},
		{"image link dropped", `a <a href="https://t.example/"><img src="https://cdn.example/logo.png" alt="logo"></a> b`, "a b"},
		{"image dropped", `<p><img src="https://cdn.example/x.png" alt="calendar">Date</p>`, "Date"},
		{"url as link text shortened", `<a href="https://t.example/c">https://www.example.com/booking/123?x=1</a>`, "example.com/…"},
		{"mailto shown as text", `<a href="mailto:a@example.com">a@example.com</a>`, "a@example.com"},
		{"mailto added to label", `<a href="mailto:a@example.com?subject=Hi">Email customer</a>`, "Email customer (a@example.com)"},
		{"mailto shown next to link", `<p>Email: a@example.com <a href="mailto:a@example.com">Send an email</a></p>`, "Email: a@example.com Send an email"},
		{"mailto without text", `<a href="mailto:a%40example.com"></a>`, "a@example.com"},
		{"tel added to label", `<a href="tel:+358401234567">Call</a>`, "Call (+358401234567)"},
		{"line break inside link", `Yash<a href="mailto:y@example.com"><br>y@example.com</a>`, "Yash\ny@example.com"},
		{"hidden preheader dropped", `<div style="display: none; max-height:0">Preview text</div><p>Body</p>`, "Body"},
		{"mso hidden dropped", `<p style="mso-hide:all">Outlook only</p><p>Body</p>`, "Body"},
		{"transparent copy dropped", `<a href="https://t.example/"><span style="opacity:0">Message Ann</span><span aria-hidden="true">Message Ann</span></a>`, "Message Ann"},
		{"partly transparent kept", `<p style="opacity: 0.5">Body</p>`, "Body"},
		{"line-through crossed out", `<p style="color:green">Dec 6</p><p style="color:grey; text-decoration: line-through;">Dec 7</p>`, "Dec 6\n\n~~Dec 7~~"},
		{"no escaping", `<p>TG1~10:30 john_doe@example.com *1. # x</p>`, "TG1~10:30 john_doe@example.com *1. # x"},
		{"del crossed out", `<p>Price <del>€90</del> €80</p>`, "Price ~~€90~~ €80"},
		{"hidden attribute dropped", `<p hidden>x</p><p>Body</p>`, "Body"},
		{"comments dropped", `<!-- tracking --><p>Body</p>`, "Body"},
		{"style dropped", `<style>p{color:red}</style><p>Body</p>`, "Body"},
		{"zero font size kept", `<td style="font-size:0"><p>Body</p></td>`, "Body"},
		{"table rows become lines",
			`<table><tr><td><b>Ref</b></td><td>VIA-1</td></tr><tr><td><b>PAX</b></td><td>2 Adult</td></tr></table>`,
			"**Ref** VIA-1\n\n**PAX** 2 Adult"},
		{"invisible padding dropped", "<p>Hi\u034f \u034f\u200b\ufeff there</p>", "Hi there"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := Markdown(htmlEmail(c.html))
			if err != nil {
				t.Fatal(err)
			}
			if got != c.want {
				t.Errorf("got %q, want %q", got, c.want)
			}
		})
	}
}

func TestPlainText(t *testing.T) {
	raw := []byte("Subject: s\r\nContent-Type: text/plain; charset=utf-8\r\n\r\n" +
		"Booking  GYG1\r\n\r\n\r\n\r\nOpen: https://mail.example.com/ls/click?upn=abcdef \r\nSite: https://www.example.com/\r\n")
	got, err := Markdown(raw)
	if err != nil {
		t.Fatal(err)
	}
	if want := "Booking GYG1\n\nOpen: mail.example.com/…\nSite: example.com"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestPrefersHTML(t *testing.T) {
	raw := []byte("Subject: s\r\nMIME-Version: 1.0\r\nContent-Type: multipart/alternative; boundary=b\r\n\r\n" +
		"--b\r\nContent-Type: text/plain\r\n\r\nplain\r\n" +
		"--b\r\nContent-Type: text/html\r\n\r\n<p>html</p>\r\n--b--\r\n")
	got, err := Markdown(raw)
	if err != nil {
		t.Fatal(err)
	}
	if got != "html" {
		t.Errorf("got %q, want the HTML part", got)
	}
}

func TestNoText(t *testing.T) {
	raw := []byte("Subject: s\r\nContent-Type: image/png\r\n\r\nxxx")
	if _, err := Markdown(raw); !errors.Is(err, ErrNoText) {
		t.Errorf("err = %v, want ErrNoText", err)
	}
}

func TestTruncate(t *testing.T) {
	raw := []byte("Subject: s\r\nContent-Type: text/plain; charset=utf-8\r\n\r\n" + strings.Repeat("ä", MaxLen+10))
	got, err := Markdown(raw)
	if err != nil {
		t.Fatal(err)
	}
	if n := len([]rune(got)); n != MaxLen || !strings.HasSuffix(got, Truncated) {
		t.Errorf("%d characters, suffix %q", n, got[len(got)-20:])
	}
}
