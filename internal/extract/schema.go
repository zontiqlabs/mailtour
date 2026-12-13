package extract

import "slices"

// The LLM's answer. Every field is always present (structured output requires it); null means the
// email doesn't say. Keep these structs and answerSchema in sync (TestSchemaMatchesStructs).

type answer struct {
	Actions []answerAction `json:"actions"`
}

type answerAction struct {
	Action    string       `json:"action"`
	Reference *string      `json:"reference"`
	TourName  *string      `json:"tourName"`
	Summary   string       `json:"summary"`
	Match     *answerMatch `json:"match"`
	Set       answerValues `json:"set"`
}

type answerMatch struct {
	Tour         *int    `json:"tour"`
	Time         *string `json:"time"`
	Guests       *int    `json:"guests"`
	CustomerName *string `json:"customerName"`
}

type answerValues struct {
	Tour          *int           `json:"tour"`
	Time          *string        `json:"time"`
	Tickets       *answerTickets `json:"tickets"`
	CustomerName  *string        `json:"customerName"`
	CustomerPhone *string        `json:"customerPhone"`
	CustomerEmail *string        `json:"customerEmail"`
	PickupAddress *string        `json:"pickupAddress"`
}

type answerTickets struct {
	Adults   int `json:"adults"`
	Children int `json:"children"`
	Infants  int `json:"infants"`
	Seniors  int `json:"seniors"`
}

func nullable(t string) map[string]any { return map[string]any{"type": []string{t, "null"}} }

func orNull(schema map[string]any) map[string]any {
	return map[string]any{"anyOf": []any{schema, map[string]any{"type": "null"}}}
}

func object(properties map[string]any) map[string]any {
	required := make([]string, 0, len(properties))
	for name := range properties {
		required = append(required, name)
	}
	slices.Sort(required) // the same schema bytes every time, so the API can reuse its compiled form
	return map[string]any{
		"type":                 "object",
		"properties":           properties,
		"required":             required,
		"additionalProperties": false,
	}
}

func enum(values ...string) map[string]any {
	return map[string]any{"type": "string", "enum": values}
}

var (
	integer = map[string]any{"type": "integer"}

	ticketsSchema = object(map[string]any{
		"adults": integer, "children": integer, "infants": integer, "seniors": integer,
	})

	matchSchema = object(map[string]any{
		"tour":         nullable("integer"),
		"time":         nullable("string"),
		"guests":       nullable("integer"),
		"customerName": nullable("string"),
	})

	valuesSchema = object(map[string]any{
		"tour":          nullable("integer"),
		"time":          nullable("string"),
		"tickets":       orNull(ticketsSchema),
		"customerName":  nullable("string"),
		"customerPhone": nullable("string"),
		"customerEmail": nullable("string"),
		"pickupAddress": nullable("string"),
	})

	actionSchema = object(map[string]any{
		"action":    enum(string(ActionCreate), string(ActionUpdate), string(ActionCancel)),
		"reference": nullable("string"),
		"tourName":  nullable("string"),
		"summary":   map[string]any{"type": "string"},
		"match":     orNull(matchSchema),
		"set":       valuesSchema,
	})

	// answerSchema is sent with every request, so the answer always has this shape.
	answerSchema = object(map[string]any{
		"actions": map[string]any{"type": "array", "items": actionSchema},
	})
)
