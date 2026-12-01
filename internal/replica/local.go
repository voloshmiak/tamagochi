package replica

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
)

const (
	DefaultLocalModel   = "qwen3:1.7b"
	DefaultLocalBaseURL = "http://localhost:11434/v1"
)

var thinkBlock = regexp.MustCompile(`(?s)<think>.*?</think>`)

type LocalProvider struct {
	client  *http.Client
	baseURL string
	apiKey  string
	model   string
}

func NewLocalProvider(o ProviderOptions) *LocalProvider {
	p := &LocalProvider{
		client:  &http.Client{Timeout: o.Timeout},
		baseURL: strings.TrimRight(o.BaseURL, "/"),
		apiKey:  o.APIKey,
		model:   o.Model,
	}
	if p.baseURL == "" {
		p.baseURL = DefaultLocalBaseURL
	}
	if p.model == "" {
		p.model = DefaultLocalModel
	}
	return p
}

type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type chatRequest struct {
	Model           string        `json:"model"`
	Messages        []chatMessage `json:"messages"`
	MaxTokens       int           `json:"max_tokens"`
	Temperature     float64       `json:"temperature"`
	ReasoningEffort string        `json:"reasoning_effort,omitempty"`
}

type chatResponse struct {
	Choices []struct {
		Message chatMessage `json:"message"`
	} `json:"choices"`
	Usage struct {
		PromptTokens     int `json:"prompt_tokens"`
		CompletionTokens int `json:"completion_tokens"`
	} `json:"usage"`
}

func (p *LocalProvider) Generate(ctx context.Context, pr Prompt) (Completion, error) {
	body, err := json.Marshal(chatRequest{
		Model: p.model,
		Messages: []chatMessage{
			{Role: "system", Content: pr.System},
			{Role: "user", Content: pr.User},
		},
		MaxTokens:       MaxOutputTokens,
		Temperature:     0.8,
		ReasoningEffort: "none",
	})
	if err != nil {
		return Completion{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.baseURL+"/chat/completions", bytes.NewReader(body))
	if err != nil {
		return Completion{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	if p.apiKey != "" {
		req.Header.Set("Authorization", "Bearer "+p.apiKey)
	}
	resp, err := p.client.Do(req)
	if err != nil {
		return Completion{}, fmt.Errorf("local llm: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return Completion{}, fmt.Errorf("local llm: status %d: %s", resp.StatusCode, strings.TrimSpace(string(msg)))
	}
	var out chatResponse
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&out); err != nil {
		return Completion{}, fmt.Errorf("local llm: decode: %w", err)
	}
	c := Completion{InputTokens: out.Usage.PromptTokens, OutputTokens: out.Usage.CompletionTokens}
	if len(out.Choices) == 0 {
		return c, ErrEmpty
	}
	c.Text = strings.TrimSpace(thinkBlock.ReplaceAllString(out.Choices[0].Message.Content, ""))
	if c.Text == "" {
		return c, ErrEmpty
	}
	return c, nil
}
