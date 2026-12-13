package extract

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/anthropics/anthropic-sdk-go/v2"
	"github.com/anthropics/anthropic-sdk-go/v2/option"
)

func TestPlatformOf(t *testing.T) {
	for from, want := range map[string]string{
		"GetYourGuide <do-not-reply@notification.getyourguide.com>": "getyourguide",
		"GetYourGuide <news@getyourguide.com>":                      "getyourguide",
		`"Viator" <booking@t1.viator.com>`:                          "viator",
		"S-0+1-0@expmessaging.tripadvisor.com":                      "viator",
		"Airbnb <automated@AIRBNB.com>":                             "airbnb",
		"=?utf-8?b?U2jDtnA=?= <news@example.com>":                   "",
		"Someone <me@notairbnb.com>":                                "",
		"not an address":                                            "",
	} {
		p, _, _ := platformOf(from)
		if p.name != want {
			t.Errorf("platformOf(%q) = %q, want %q", from, p.name, want)
		}
	}
	if _, domain, ok := platformOf("Shop <news@example.com>"); ok || domain != "example.com" {
		t.Errorf("an unknown sender should give its domain, got %q, %v", domain, ok)
	}
}

func TestPlatforms(t *testing.T) {
	names := map[string]bool{}
	for _, p := range platforms {
		if p.name == "" || p.title == "" || len(p.domains) == 0 || p.notes == "" {
			t.Errorf("incomplete platform %+v", p)
		}
		if names[p.name] {
			t.Errorf("platform %q listed twice", p.name)
		}
		names[p.name] = true
	}
}

func TestSystemPromptHasOnlyItsPlatformsNotes(t *testing.T) {
	for _, p := range platforms {
		prompt := systemPrompt(p)
		if !strings.HasPrefix(prompt, generalRules) || !strings.HasSuffix(prompt, p.title+" notes:\n"+p.notes) {
			t.Errorf("%s: prompt should be the general rules plus its notes", p.name)
		}
		for _, other := range platforms {
			if other.name != p.name && strings.Contains(prompt, other.notes) {
				t.Errorf("%s: prompt contains %s's notes", p.name, other.name)
			}
		}
	}
}

func TestExtractRejectsUnknownSenderWithoutCalling(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		t.Error("the API was called")
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()
	c := &Claude{
		client: anthropic.NewClient(option.WithBaseURL(srv.URL), option.WithAPIKey("test"), option.WithMaxRetries(0)),
		model:  DefaultModel,
	}
	for from, reason := range map[string]string{
		"Shop <news@example.com>": "not from a supported platform (example.com)",
		"":                        "not from a supported platform (no sender address)",
	} {
		_, err := c.Extract(context.Background(), Input{Location: helsinki, From: from})
		var rejected *RejectedError
		if !errors.As(err, &rejected) || rejected.Reason != reason {
			t.Errorf("From %q: got %v, want rejection %q", from, err, reason)
		}
	}
}

func TestExtractErrors(t *testing.T) {
	message := func(stop string) string {
		return `{"id": "msg_1", "type": "message", "role": "assistant", "model": "claude-test", "content": [],
			"stop_reason": "` + stop + `", "stop_sequence": null, "usage": {"input_tokens": 10, "output_tokens": 1}}`
	}
	apiError := `{"type": "error", "error": {"type": "invalid_request_error", "message": "prompt is too long"}}`
	for _, tc := range []struct {
		name     string
		status   int
		body     string
		rejected string // "" means a temporary error
	}{
		{"refusal", 200, message("refusal"), "the model declined the email"},
		{"max tokens", 200, message("max_tokens"), "the model's answer was too long"},
		{"no text", 200, message("end_turn"), "the model's answer has no text"},
		{"bad request", 400, apiError, "the Claude API refused the request: "},
		{"too large", 413, apiError, "the Claude API refused the request: "},
		{"overloaded", 529, apiError, ""},
		{"rate limit", 429, apiError, ""},
		{"bad key", 401, apiError, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(tc.status)
				_, _ = w.Write([]byte(tc.body))
			}))
			defer srv.Close()
			c := &Claude{
				client: anthropic.NewClient(option.WithBaseURL(srv.URL), option.WithAPIKey("test"), option.WithMaxRetries(0)),
				model:  DefaultModel,
			}
			res, err := c.Extract(context.Background(), Input{Location: helsinki, From: "GetYourGuide <x@getyourguide.com>"})
			var rejected *RejectedError
			switch {
			case err == nil:
				t.Fatal("no error")
			case tc.rejected == "" && errors.As(err, &rejected):
				t.Errorf("want a temporary error, got %v", err)
			case tc.rejected != "" && (!errors.As(err, &rejected) || !strings.HasPrefix(rejected.Reason, tc.rejected)):
				t.Errorf("want rejection %q, got %v", tc.rejected, err)
			}
			if tc.status == 200 && (res.Usage.Model != "claude-test" || res.Usage.InputTokens != 10) {
				t.Errorf("usage not kept: %+v", res.Usage)
			}
		})
	}
}
