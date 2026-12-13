package extract

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"io/fs"
	"mime"
	"net/mail"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/zontiqlabs/tourgarden/internal/emailtext"
)

var update = flag.Bool("update", false, "with EXTRACT_LIVE=1, overwrite testdata/**/*.json with the model's answers (review the diff)")

// emails holds the test emails, one folder per platform, shared with other packages' tests.
const emails = "../../testdata/emails"

// expected is the readable form of an email's result kept in testdata/<platform>/<name>.json:
// tours by name, times in Helsinki local time. Summary and tour name are free text and not kept.
type expected struct {
	Rejected string            `json:"rejected,omitempty"`
	Actions  *[]expectedAction `json:"actions,omitempty"`
}

type expectedAction struct {
	Action    ActionType      `json:"action"`
	Platform  string          `json:"platform"`
	Reference string          `json:"reference,omitempty"`
	Match     *expectedMatch  `json:"match,omitempty"`
	Set       *expectedValues `json:"set,omitempty"`
}

type expectedMatch struct {
	Tour         string  `json:"tour,omitempty"`
	Time         string  `json:"time,omitempty"`
	Guests       *int    `json:"guests,omitempty"`
	CustomerName *string `json:"customerName,omitempty"`
}

type expectedValues struct {
	Tour          string   `json:"tour,omitempty"`
	Time          string   `json:"time,omitempty"`
	Tickets       *Tickets `json:"tickets,omitempty"`
	CustomerName  *string  `json:"customerName,omitempty"`
	CustomerPhone *string  `json:"customerPhone,omitempty"`
	CustomerEmail *string  `json:"customerEmail,omitempty"`
	PickupAddress *string  `json:"pickupAddress,omitempty"`
}

func tourName(id *uuid.UUID) string {
	if id == nil {
		return ""
	}
	for _, t := range testTours {
		if t.ID == *id {
			return t.Name
		}
	}
	return "unknown " + id.String()
}

func localString(t *time.Time) string {
	if t == nil {
		return ""
	}
	return t.In(helsinki).Format("2006-01-02T15:04")
}

func toExpected(actions []Action, err error) (expected, error) {
	var rejected *RejectedError
	if errors.As(err, &rejected) {
		return expected{Rejected: rejected.Reason}, nil
	}
	if err != nil {
		return expected{}, err
	}
	list := []expectedAction{}
	for _, a := range actions {
		e := expectedAction{Action: a.Type, Platform: a.Platform, Reference: a.Reference}
		if m := a.Match; m != nil {
			e.Match = &expectedMatch{
				Tour: tourName(m.TourID), Time: localString(m.ActivityTime),
				Guests: m.Guests, CustomerName: m.CustomerName,
			}
		}
		if s := a.Set; s != (Values{}) {
			e.Set = &expectedValues{
				Tour: tourName(s.TourID), Time: localString(s.ActivityTime), Tickets: s.Tickets,
				CustomerName: s.CustomerName, CustomerPhone: s.CustomerPhone,
				CustomerEmail: s.CustomerEmail, PickupAddress: s.PickupAddress,
			}
		}
		list = append(list, e)
	}
	return expected{Actions: &list}, nil
}

func marshal(e expected) []byte {
	b, err := json.MarshalIndent(e, "", "  ")
	if err != nil {
		panic(err)
	}
	return append(b, '\n')
}

func testEmails(t *testing.T) []string {
	t.Helper()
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
	return names
}

// TestExpectedFiles checks that every test email has a readable expected result and that no expected
// result is left without its email. The results themselves are checked by TestModel.
func TestExpectedFiles(t *testing.T) {
	if *update {
		t.Skip("rewriting the files")
	}
	names := testEmails(t)
	for _, name := range names {
		raw, err := os.ReadFile(filepath.Join("testdata", name+".json"))
		if err != nil {
			t.Errorf("%s: %v (create it with EXTRACT_LIVE=1 go test -run TestModel -update, then review it)", name, err)
			continue
		}
		var e expected
		dec := json.NewDecoder(bytes.NewReader(raw))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&e); err != nil || (e.Rejected == "") == (e.Actions == nil) {
			t.Errorf("%s.json: want either actions or rejected (%v)", name, err)
		} else if !bytes.Equal(marshal(e), raw) {
			t.Errorf("%s.json is not in the form TestModel writes (field order, indent):\n%s", name, marshal(e))
		}
	}
	files, _ := filepath.Glob("testdata/*/*.json")
	for _, f := range files {
		name := strings.TrimSuffix(strings.TrimPrefix(filepath.ToSlash(f), "testdata/"), ".json")
		if _, err := os.Stat(filepath.Join(emails, name+".eml")); err != nil {
			t.Errorf("%s has no email", f)
		}
	}
}

// readEmail returns the input for a test email, as the service would build it.
func readEmail(t *testing.T, name string) Input {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(emails, name+".eml"))
	if err != nil {
		t.Fatal(err)
	}
	msg, err := mail.ReadMessage(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	date, err := msg.Header.Date()
	if err != nil {
		t.Fatal(err)
	}
	var dec mime.WordDecoder
	from, _ := dec.DecodeHeader(msg.Header.Get("From"))
	subject, _ := dec.DecodeHeader(msg.Header.Get("Subject"))
	text, err := emailtext.Markdown(raw)
	if err != nil {
		t.Fatal(err)
	}
	return Input{
		Location: helsinki, ReceivedAt: date, From: from, Subject: subject, Markdown: text, Tours: testTours,
	}
}

// TestModel sends every test email to the real model and compares the result with
// testdata/<platform>/<name>.json. It costs money, so it runs only with EXTRACT_LIVE=1; the model is
// EXTRACT_MODEL (default DefaultModel). Credentials: ANTHROPIC_API_KEY or an `ant auth login` profile.
func TestModel(t *testing.T) {
	if os.Getenv("EXTRACT_LIVE") != "1" {
		t.Skip("set EXTRACT_LIVE=1 to call the model (costs money)")
	}
	ex := NewClaude("", os.Getenv("EXTRACT_MODEL"))

	var (
		mu    sync.Mutex
		total Usage
	)
	t.Cleanup(func() {
		t.Logf("total: %s, %d input + %d output tokens", total.Model, total.InputTokens, total.OutputTokens)
	})
	for _, name := range testEmails(t) {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			in := readEmail(t, name)
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
			defer cancel()
			res, err := ex.Extract(ctx, in)
			mu.Lock()
			total.Model = res.Usage.Model
			total.InputTokens += res.Usage.InputTokens
			total.OutputTokens += res.Usage.OutputTokens
			mu.Unlock()
			t.Logf("%d input + %d output tokens; answer: %s", res.Usage.InputTokens, res.Usage.OutputTokens, res.Raw)

			e, err := toExpected(res.Actions, err)
			if err != nil {
				t.Fatal(err)
			}
			got := marshal(e)
			file := filepath.Join("testdata", name+".json")
			if *update {
				if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(file, got, 0o644); err != nil {
					t.Fatal(err)
				}
				return
			}
			want, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(got, want) {
				t.Errorf("result differs from %s:\ngot:\n%s\nwant:\n%s", file, got, want)
			}
		})
	}
}
