package replica

import (
	"context"
	"fmt"
	"strings"

	"github.com/anthropics/anthropic-sdk-go/v2"
	"github.com/anthropics/anthropic-sdk-go/v2/option"
)

const DefaultClaudeModel = "claude-haiku-5-5"

type ClaudeProvider struct {
	client anthropic.Client
	model  string
}

func NewClaudeProvider(o ProviderOptions) *ClaudeProvider {
	opts := []option.RequestOption{option.WithAPIKey(o.APIKey), option.WithMaxRetries(1)}
	if o.BaseURL != "" {
		opts = append(opts, option.WithBaseURL(o.BaseURL))
	}
	if o.Timeout > 0 {
		opts = append(opts, option.WithRequestTimeout(o.Timeout))
	}
	model := o.Model
	if model == "" {
		model = DefaultClaudeModel
	}
	return &ClaudeProvider{client: anthropic.NewClient(opts...), model: model}
}

func (p *ClaudeProvider) Generate(ctx context.Context, pr Prompt) (Completion, error) {
	resp, err := p.client.Messages.New(ctx, anthropic.MessageNewParams{
		Model:        p.model,
		MaxTokens:    MaxOutputTokens,
		System:       []anthropic.TextBlockParam{{Text: pr.System}},
		Messages:     []anthropic.MessageParam{anthropic.NewUserMessage(anthropic.NewTextBlock(pr.User))},
		Thinking:     anthropic.ThinkingConfigParamUnion{OfDisabled: &anthropic.ThinkingConfigDisabledParam{}},
		OutputConfig: anthropic.OutputConfigParam{Effort: anthropic.OutputConfigEffortLow},
	})
	if err != nil {
		return Completion{}, fmt.Errorf("claude: %w", err)
	}
	out := Completion{InputTokens: int(resp.Usage.InputTokens), OutputTokens: int(resp.Usage.OutputTokens)}
	if resp.StopReason == anthropic.StopReasonRefusal {
		return out, ErrRefused
	}
	var b strings.Builder
	for _, block := range resp.Content {
		if t, ok := block.AsAny().(anthropic.TextBlock); ok {
			b.WriteString(t.Text)
		}
	}
	out.Text = strings.TrimSpace(b.String())
	if out.Text == "" {
		return out, ErrEmpty
	}
	return out, nil
}
