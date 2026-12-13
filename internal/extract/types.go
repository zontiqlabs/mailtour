// Package extract reads booking actions out of an email with one LLM call.
//
// Go decides the platform from the sender and gives the LLM that platform's notes. The LLM only
// reports what the email says; Go checks the answer (tour, times, what each action needs) and turns
// it into Actions. Finding and changing bookings is up to the caller.
package extract

import (
	"context"
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

type ActionType string

const (
	ActionCreate ActionType = "create"
	ActionUpdate ActionType = "update"
	ActionCancel ActionType = "cancel"
)

// Tour is one of the tenant's tours.
type Tour struct {
	ID   uuid.UUID
	Name string
}

// Input is one email and what the LLM needs to read it.
type Input struct {
	Location   *time.Location // the tenant's time zone
	ReceivedAt time.Time
	From       string
	Subject    string
	Markdown   string // from emailtext.Markdown
	Tours      []Tour
}

// Action is one change to one booking. Nil fields mean the email doesn't say.
type Action struct {
	Type ActionType
	// Platform is the platform that sent the email, such as "viator".
	Platform string
	// Reference is the platform's booking reference, or "" when the email has none (Airbnb
	// cancellations): the booking must then be found by Match.
	Reference string
	// Match describes the booking as it was before this email. Nil for create.
	Match *Match
	// Set holds the new values: all of them for create, only what changed for update, none for cancel.
	Set Values
	// TourName is the tour as the email names it, for messages.
	TourName string
	// Summary is one sentence about what happened, written by the LLM.
	Summary string
}

type Match struct {
	TourID       *uuid.UUID
	ActivityTime *time.Time
	Guests       *int
	CustomerName *string
}

type Values struct {
	TourID        *uuid.UUID
	ActivityTime  *time.Time
	Tickets       *Tickets
	CustomerName  *string
	CustomerPhone *string
	CustomerEmail *string
	PickupAddress *string
}

type Tickets struct {
	Adults   int `json:"adults"`
	Children int `json:"children"`
	Infants  int `json:"infants"`
	Seniors  int `json:"seniors"`
}

func (t Tickets) Total() int { return t.Adults + t.Children + t.Infants + t.Seniors }

// Result is what one email produced. No actions means the email changes no booking.
type Result struct {
	Actions []Action
	// Raw is the LLM's answer as received, kept so an email's reading can be inspected later.
	Raw   json.RawMessage
	Usage Usage
}

// Usage is what one call consumed. Thinking tokens count as output tokens, as they are billed.
type Usage struct {
	Model        string
	InputTokens  int64
	OutputTokens int64
}

// Extractor reads one email. A *RejectedError means the email can't be used and retrying won't
// help; any other error is temporary. Raw and Usage are filled whenever the LLM answered, even
// with an error.
type Extractor interface {
	Extract(ctx context.Context, in Input) (Result, error)
}

// RejectedError says why an email can't be used.
type RejectedError struct {
	Reason string
}

func (e *RejectedError) Error() string { return "email rejected: " + e.Reason }
