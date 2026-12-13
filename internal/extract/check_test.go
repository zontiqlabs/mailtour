package extract

import (
	"encoding/json"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

var helsinki = mustLocation("Europe/Helsinki")

func mustLocation(name string) *time.Location {
	loc, err := time.LoadLocation(name)
	if err != nil {
		panic(err)
	}
	return loc
}

// testTours is the test tenant's tour list, with fixed IDs.
var testTours = []Tour{
	{uuid.MustParse("00000000-0000-0000-0000-000000000001"), "Northern Lights Hunting"},
	{uuid.MustParse("00000000-0000-0000-0000-000000000002"), "Ranua Zoo"},
	{uuid.MustParse("00000000-0000-0000-0000-000000000003"), "Korouoma Canyon"},
	{uuid.MustParse("00000000-0000-0000-0000-000000000004"), "Reindeer Farm"},
}

func ptr[T any](v T) *T { return &v }

// jsonNames lists a struct's JSON field names.
func jsonNames(t reflect.Type) []string {
	var names []string
	for f := range t.Fields() {
		names = append(names, strings.Split(f.Tag.Get("json"), ",")[0])
	}
	slices.Sort(names)
	return names
}

func schemaNames(s map[string]any) []string {
	var names []string
	for name := range s["properties"].(map[string]any) {
		names = append(names, name)
	}
	slices.Sort(names)
	return names
}

func TestSchemaMatchesStructs(t *testing.T) {
	cases := []struct {
		name   string
		schema map[string]any
		typ    reflect.Type
	}{
		{"answer", answerSchema, reflect.TypeFor[answer]()},
		{"action", actionSchema, reflect.TypeFor[answerAction]()},
		{"match", matchSchema, reflect.TypeFor[answerMatch]()},
		{"values", valuesSchema, reflect.TypeFor[answerValues]()},
		{"tickets", ticketsSchema, reflect.TypeFor[answerTickets]()},
	}
	for _, c := range cases {
		if got, want := schemaNames(c.schema), jsonNames(c.typ); !slices.Equal(got, want) {
			t.Errorf("%s: schema has %v, struct has %v", c.name, got, want)
		}
	}
}

func TestUserMessage(t *testing.T) {
	msg := userMessage(Input{
		Location:   helsinki,
		ReceivedAt: time.Date(2027, 12, 7, 12, 54, 0, 0, time.UTC),
		From:       "Airbnb <automated@airbnb.com>",
		Subject:    "Reservation canceled",
		Markdown:   "# Mei canceled their reservation",
		Tours:      testTours[:2],
	})
	for _, want := range []string{
		"Operator time zone: Europe/Helsinki\n",
		"Email received: Tuesday, 2027-12-07 14:54\n", // local time, with the weekday for year guessing
		"1. Northern Lights Hunting\n2. Ranua Zoo\n",
		"From: Airbnb <automated@airbnb.com>\nSubject: Reservation canceled\n\n# Mei canceled their reservation",
	} {
		if !strings.Contains(msg, want) {
			t.Errorf("message lacks %q:\n%s", want, msg)
		}
	}
	if !strings.Contains(userMessage(Input{Location: time.UTC}), "(none)") {
		t.Error("an empty tour list should say so")
	}
}

func input() Input {
	return Input{Location: helsinki, Tours: testTours}
}

func encode(t *testing.T, actions ...answerAction) []byte {
	t.Helper()
	if actions == nil {
		actions = []answerAction{}
	}
	raw, err := json.Marshal(answer{Actions: actions})
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func gygCreate() answerAction {
	return answerAction{
		Action: "create", Reference: ptr("GYGT3ST1QW7M"),
		TourName: ptr("Rovaniemi: Trip to Ranua Zoo with Tickets"), Summary: "New booking",
		Set: answerValues{
			Tour: ptr(2), Time: ptr("2026-10-18T10:00"),
			Tickets:      &answerTickets{Adults: 2, Children: 1},
			CustomerName: ptr("Rahul Mehta"), CustomerPhone: ptr(" "),
		},
	}
}

func TestParseCreate(t *testing.T) {
	got, err := parse(encode(t, gygCreate()), input(), getYourGuide)
	if err != nil {
		t.Fatal(err)
	}
	want := Action{
		Type: ActionCreate, Platform: "getyourguide", Reference: "GYGT3ST1QW7M",
		TourName: "Rovaniemi: Trip to Ranua Zoo with Tickets", Summary: "New booking",
		Set: Values{
			TourID:       &testTours[1].ID,
			ActivityTime: ptr(time.Date(2026, 10, 18, 10, 0, 0, 0, helsinki)),
			Tickets:      &Tickets{Adults: 2, Children: 1},
			CustomerName: ptr("Rahul Mehta"), // a blank phone becomes nil
		},
	}
	if len(got) != 1 || !reflect.DeepEqual(got[0], want) {
		t.Fatalf("got %+v\nwant %+v", got, want)
	}
	if got := got[0].Set.ActivityTime.UTC(); got != time.Date(2026, 10, 18, 7, 0, 0, 0, time.UTC) {
		t.Errorf("10:00 in Helsinki in summer is 07:00 UTC, got %v", got)
	}
}

func TestParseNoActions(t *testing.T) {
	got, err := parse(encode(t), input(), getYourGuide)
	if err != nil || len(got) != 0 {
		t.Fatalf("got %v, %v", got, err)
	}
}

func TestParseCancelByMatch(t *testing.T) {
	a := answerAction{
		Action: "cancel", TourName: ptr("Spot auroras"),
		Match: &answerMatch{Tour: ptr(1), Time: ptr("2028-01-21T19:00"), Guests: ptr(1), CustomerName: ptr("Mei")},
		Set:   answerValues{Tour: ptr(1)}, // ignored: a cancellation changes nothing else
	}
	got, err := parse(encode(t, a), input(), airbnb)
	if err != nil {
		t.Fatal(err)
	}
	c := got[0]
	if c.Platform != "airbnb" || c.Reference != "" || c.Set != (Values{}) || *c.Match.TourID != testTours[0].ID || *c.Match.Guests != 1 ||
		!c.Match.ActivityTime.Equal(time.Date(2028, 1, 21, 17, 0, 0, 0, time.UTC)) { // winter: UTC+2
		t.Fatalf("unexpected %+v %+v", c, c.Match)
	}
}

func TestParseDateOnly(t *testing.T) {
	a := gygCreate()
	a.Set.Time = ptr("2027-12-23")
	got, err := parse(encode(t, a), input(), getYourGuide)
	if err != nil {
		t.Fatal(err)
	}
	if want := time.Date(2027, 12, 23, 0, 0, 0, 0, helsinki); !got[0].Set.ActivityTime.Equal(want) {
		t.Errorf("a date alone is 00:00 local, got %v", got[0].Set.ActivityTime)
	}
}

func TestParseCreateIgnoresMatch(t *testing.T) {
	a := gygCreate()
	a.Match = &answerMatch{Tour: ptr(1)}
	got, err := parse(encode(t, a), input(), getYourGuide)
	if err != nil || got[0].Match != nil {
		t.Fatalf("got %+v, %v", got, err)
	}
}

func TestParseRejects(t *testing.T) {
	cases := []struct {
		name   string
		change func(*answerAction)
		reason string
	}{
		{"create without reference", func(a *answerAction) { a.Reference = nil }, "a new booking without a reference"},
		{"no tour", func(a *answerAction) { a.Set.Tour = nil },
			`no tour matches "Rovaniemi: Trip to Ranua Zoo with Tickets"`},
		{"tour out of range", func(a *answerAction) { a.Set.Tour = ptr(5) }, "tour 5 is not in the list"},
		{"tour zero", func(a *answerAction) { a.Set.Tour = ptr(0) }, "tour 0 is not in the list"},
		{"no time", func(a *answerAction) { a.Set.Time = nil }, "a new booking without a date"},
		{"bad time", func(a *answerAction) { a.Set.Time = ptr("24 Dec 2026") }, `time "24 Dec 2026" is not`},
		{"no tickets", func(a *answerAction) { a.Set.Tickets = nil }, "a new booking without tickets"},
		{"zero tickets", func(a *answerAction) { a.Set.Tickets = &answerTickets{} }, "a new booking without tickets"},
		{"negative tickets", func(a *answerAction) { a.Set.Tickets.Infants = -1 }, "negative ticket count"},
		{"unknown action", func(a *answerAction) { a.Action = "delete" }, `unknown action "delete"`},
		{"cancel without reference or match", func(a *answerAction) {
			a.Action, a.Reference = "cancel", nil
		}, "no booking reference and no date to find the booking by"},
		{"cancel by match without tour", func(a *answerAction) {
			a.Action, a.Reference = "cancel", nil
			a.Match = &answerMatch{Time: ptr("2026-10-18T10:00")}
		}, `no booking reference, and no tour matches "Rovaniemi: Trip to Ranua Zoo with Tickets"`},
		{"update without changes", func(a *answerAction) {
			a.Action, a.Set = "update", answerValues{}
		}, "a change that changes nothing"},
		{"zero guests", func(a *answerAction) {
			a.Action, a.Match = "cancel", &answerMatch{Guests: ptr(0)}
		}, "0 guests"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			a := gygCreate()
			c.change(&a)
			_, err := parse(encode(t, a), input(), getYourGuide)
			var rejected *RejectedError
			if !errors.As(err, &rejected) || !strings.HasPrefix(rejected.Reason, c.reason) {
				t.Fatalf("got %v, want rejection %q", err, c.reason)
			}
		})
	}
}

func TestParseNamesTheFailingAction(t *testing.T) {
	bad := gygCreate()
	bad.Set.Tour = ptr(9)
	_, err := parse(encode(t, gygCreate(), bad), input(), getYourGuide)
	if err == nil || !strings.Contains(err.Error(), "action 2: ") {
		t.Fatalf("got %v", err)
	}
}

func TestParseInvalidJSON(t *testing.T) {
	var rejected *RejectedError
	if _, err := parse([]byte("{"), input(), getYourGuide); !errors.As(err, &rejected) {
		t.Fatalf("got %v", err)
	}
}
