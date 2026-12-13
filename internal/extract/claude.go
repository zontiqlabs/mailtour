package extract

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"

	"github.com/anthropics/anthropic-sdk-go/v2"
	"github.com/anthropics/anthropic-sdk-go/v2/option"
	"github.com/anthropics/anthropic-sdk-go/v2/shared/constant"
)

// DefaultModel is used when no model is configured.
const DefaultModel = "claude-opus-5-5"

// Claude reads emails with the Anthropic Messages API.
type Claude struct {
	client anthropic.Client
	model  string
}

// NewClaude creates a Claude extractor. An empty apiKey lets the SDK find credentials itself
// (ANTHROPIC_API_KEY or an `ant auth login` profile); an empty model means DefaultModel.
func NewClaude(apiKey, model string) *Claude {
	var opts []option.RequestOption
	if apiKey != "" {
		opts = append(opts, option.WithAPIKey(apiKey))
	}
	if model == "" {
		model = DefaultModel
	}
	return &Claude{client: anthropic.NewClient(opts...), model: model}
}

func (c *Claude) Extract(ctx context.Context, in Input) (Result, error) {
	p, domain, ok := platformOf(in.From)
	if !ok {
		// Not worth a call: nothing from this sender can be read.
		if domain == "" {
			return Result{}, reject("not from a supported platform (no sender address)")
		}
		return Result{}, reject("not from a supported platform (%s)", domain)
	}
	resp, err := c.client.Beta.Messages.New(ctx, anthropic.BetaMessageNewParams{
		Model:     c.model,
		MaxTokens: 8000,
		System:    []anthropic.BetaTextBlockParam{{Text: systemPrompt(p)}},
		Messages: []anthropic.BetaMessageParam{
			anthropic.NewBetaUserMessage(anthropic.NewBetaTextBlock(userMessage(in))),
		},
		OutputConfig: anthropic.BetaOutputConfigParam{
			// Reading a short email needs little thinking.
			Effort: anthropic.BetaOutputConfigEffortLow,
			Format: anthropic.BetaJSONOutputFormatParam{Schema: answerSchema},
		},
		// A request the model declines by mistake is answered by another model instead.
		Betas:     []anthropic.AnthropicBeta{anthropic.AnthropicBetaServerSideFallback2026_07_01},
		Fallbacks: anthropic.BetaFallbacksParamUnion{OfDefault: constant.ValueOf[constant.Default]()},
	})
	var apiErr *anthropic.Error
	if errors.As(err, &apiErr) && (apiErr.StatusCode == http.StatusBadRequest || apiErr.StatusCode == http.StatusRequestEntityTooLarge) {
		// The request itself is refused, for example because the email is too long: sending it again
		// won't help. Other statuses (overloaded, rate limits, a bad key or model) are temporary.
		return Result{}, reject("the Claude API refused the request: %v", err)
	}
	if err != nil {
		return Result{}, fmt.Errorf("claude: %w", err)
	}
	result := Result{Usage: Usage{
		Model:        resp.Model,
		InputTokens:  resp.Usage.InputTokens,
		OutputTokens: resp.Usage.OutputTokens,
	}}
	switch resp.StopReason {
	// The answers below would come out the same if the email were read again.
	case anthropic.BetaStopReasonRefusal:
		return result, reject("the model declined the email")
	case anthropic.BetaStopReasonMaxTokens:
		return result, reject("the model's answer was too long")
	}
	for _, block := range resp.Content {
		if text, ok := block.AsAny().(anthropic.BetaTextBlock); ok {
			result.Raw = json.RawMessage(text.Text)
			result.Actions, err = parse(result.Raw, in, p)
			return result, err
		}
	}
	return result, reject("the model's answer has no text")
}
