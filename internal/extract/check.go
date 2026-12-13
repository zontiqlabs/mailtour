package extract

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
)

func reject(format string, args ...any) error {
	return &RejectedError{Reason: fmt.Sprintf(format, args...)}
}

// parse checks the LLM's answer to an email from platform p and turns it into actions. Every
// problem is a *RejectedError.
func parse(raw []byte, in Input, p platform) ([]Action, error) {
	var a answer
	if err := json.Unmarshal(raw, &a); err != nil {
		return nil, reject("the LLM's answer is not valid JSON: %v", err)
	}
	actions := make([]Action, 0, len(a.Actions))
	for i, aa := range a.Actions {
		action, err := parseAction(aa, in, p)
		var rejected *RejectedError
		if errors.As(err, &rejected) && len(a.Actions) > 1 {
			rejected.Reason = fmt.Sprintf("action %d: %s", i+1, rejected.Reason)
		}
		if err != nil {
			return nil, err
		}
		actions = append(actions, action)
	}
	return actions, nil
}

func parseAction(a answerAction, in Input, p platform) (Action, error) {
	act := Action{
		Type:      ActionType(a.Action),
		Platform:  p.name,
		Reference: deref(a.Reference),
		TourName:  deref(a.TourName),
		Summary:   a.Summary,
	}
	switch act.Type {
	case ActionCreate, ActionUpdate, ActionCancel:
	default:
		return Action{}, reject("unknown action %q", a.Action)
	}

	var err error
	if act.Set, err = parseValues(a.Set, in); err != nil {
		return Action{}, err
	}
	if a.Match != nil && act.Type != ActionCreate {
		if act.Match, err = parseMatch(*a.Match, in); err != nil {
			return Action{}, err
		}
	}

	tour := act.TourName
	if tour == "" {
		tour = "the email's tour"
	}
	switch act.Type {
	case ActionCreate:
		switch {
		case act.Reference == "":
			return Action{}, reject("a new booking without a reference")
		case act.Set.TourID == nil:
			return Action{}, reject("no tour matches %q", tour)
		case act.Set.ActivityTime == nil:
			return Action{}, reject("a new booking without a date")
		case act.Set.Tickets == nil || act.Set.Tickets.Total() == 0:
			return Action{}, reject("a new booking without tickets")
		}
	case ActionUpdate, ActionCancel:
		if act.Type == ActionCancel {
			act.Set = Values{} // a cancellation changes nothing else
		}
		if act.Reference == "" {
			m := act.Match
			switch {
			case m == nil || m.ActivityTime == nil:
				return Action{}, reject("no booking reference and no date to find the booking by")
			case m.TourID == nil:
				return Action{}, reject("no booking reference, and no tour matches %q", tour)
			}
		}
		if act.Type == ActionUpdate && act.Set == (Values{}) {
			return Action{}, reject("a change that changes nothing")
		}
	}
	return act, nil
}

func parseMatch(m answerMatch, in Input) (*Match, error) {
	var (
		out Match
		err error
	)
	if out.TourID, err = tourID(m.Tour, in.Tours); err != nil {
		return nil, err
	}
	if out.ActivityTime, err = localTime(m.Time, in.Location); err != nil {
		return nil, err
	}
	if m.Guests != nil && *m.Guests < 1 {
		return nil, reject("%d guests", *m.Guests)
	}
	out.Guests = m.Guests
	out.CustomerName = nonEmpty(m.CustomerName)
	if out == (Match{}) {
		return nil, nil
	}
	return &out, nil
}

func parseValues(v answerValues, in Input) (Values, error) {
	var (
		out Values
		err error
	)
	if out.TourID, err = tourID(v.Tour, in.Tours); err != nil {
		return Values{}, err
	}
	if out.ActivityTime, err = localTime(v.Time, in.Location); err != nil {
		return Values{}, err
	}
	if t := v.Tickets; t != nil {
		if t.Adults < 0 || t.Children < 0 || t.Infants < 0 || t.Seniors < 0 {
			return Values{}, reject("negative ticket count")
		}
		out.Tickets = &Tickets{Adults: t.Adults, Children: t.Children, Infants: t.Infants, Seniors: t.Seniors}
	}
	out.CustomerName = nonEmpty(v.CustomerName)
	out.CustomerPhone = nonEmpty(v.CustomerPhone)
	out.CustomerEmail = nonEmpty(v.CustomerEmail)
	out.PickupAddress = nonEmpty(v.PickupAddress)
	return out, nil
}

// tourID turns the tour's number in the list given to the LLM back into its ID.
func tourID(n *int, tours []Tour) (*uuid.UUID, error) {
	if n == nil {
		return nil, nil
	}
	if *n < 1 || *n > len(tours) {
		return nil, reject("tour %d is not in the list", *n)
	}
	return &tours[*n-1].ID, nil
}

// localTime reads a time in the tenant's time zone; a date alone is 00:00.
func localTime(s *string, loc *time.Location) (*time.Time, error) {
	if s == nil {
		return nil, nil
	}
	for _, layout := range []string{"2006-01-02T15:04", "2006-01-02"} {
		if t, err := time.ParseInLocation(layout, *s, loc); err == nil {
			return &t, nil
		}
	}
	return nil, reject("time %q is not YYYY-MM-DDTHH:MM", *s)
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return strings.TrimSpace(*s)
}

func nonEmpty(s *string) *string {
	if v := deref(s); v != "" {
		return &v
	}
	return nil
}
