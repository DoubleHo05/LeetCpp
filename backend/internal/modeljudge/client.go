package modeljudge

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"
)

// ModelRawResponse is the provider response details.
type ModelRawResponse struct {
	RawText           string
	ProviderRequestID string
	ModelName         string
	TokensIn          int
	TokensOut         int
	DurationMs        int
	CostUSD           float64
}

// LLMClient is the interface for sending prompts to an LLM provider.
type LLMClient interface {
	Call(ctx context.Context, systemPrompt, userPrompt string) (*ModelRawResponse, error)
}

// FakeModelClient is a configurable mock LLM for unit tests without network.
type FakeModelClient struct {
	ResponseFunc func(ctx context.Context, prompt string) (*ModelRawResponse, error)
}

func (f *FakeModelClient) Call(ctx context.Context, systemPrompt, userPrompt string) (*ModelRawResponse, error) {
	if f.ResponseFunc != nil {
		return f.ResponseFunc(ctx, userPrompt)
	}
	return &ModelRawResponse{
		RawText:           `{"constraint":"C1","verdict":"pass","evidence":[]}`,
		ProviderRequestID: "req-fake-12345",
		ModelName:         "fake-model-v1",
		TokensIn:          150,
		TokensOut:         25,
		DurationMs:        120,
		CostUSD:           0.00001,
	}, nil
}

// RealModelClient implements HTTP calls to an LLM API provider (Gemini / OpenAI).
type RealModelClient struct {
	Endpoint string
	APIKey   string
	Model    string
	Client   *http.Client
}

// NewRealModelClient creates a real LLM API client.
func NewRealModelClient(endpoint, apiKey, model string) *RealModelClient {
	if endpoint == "" {
		endpoint = "https://generativelanguage.googleapis.com/v1beta/openai/chat/completions"
	}
	if model == "" {
		model = "gemini-1.5-flash"
	}
	return &RealModelClient{
		Endpoint: endpoint,
		APIKey:   apiKey,
		Model:    model,
		Client:   &http.Client{Timeout: 30 * time.Second},
	}
}

func (c *RealModelClient) Call(ctx context.Context, systemPrompt, userPrompt string) (*ModelRawResponse, error) {
	if c.APIKey == "" {
		return nil, errors.New("cannot make real model call: API key is empty")
	}

	start := time.Now()
	reqBody := map[string]interface{}{
		"model": c.Model,
		"messages": []map[string]string{
			{"role": "system", "content": systemPrompt},
			{"role": "user", "content": userPrompt},
		},
		"temperature": 0.0,
		"response_format": map[string]string{
			"type": "json_object",
		},
	}

	payload, err := json.Marshal(reqBody)
	if err != nil {
		return nil, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.Endpoint, bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.APIKey)

	resp, err := c.Client.Do(req)
	duration := time.Since(start)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	bodyBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("model provider HTTP error status=%d: %s", resp.StatusCode, string(bodyBytes))
	}

	var parsed struct {
		ID      string `json:"id"`
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
		Usage struct {
			PromptTokens     int `json:"prompt_tokens"`
			CompletionTokens int `json:"completion_tokens"`
		} `json:"usage"`
	}

	if err := json.Unmarshal(bodyBytes, &parsed); err != nil {
		return nil, fmt.Errorf("failed to parse provider response: %w", err)
	}

	content := ""
	if len(parsed.Choices) > 0 {
		content = parsed.Choices[0].Message.Content
	}

	// Calculate cost: Gemini 1.5 Flash rates (~$0.075 / 1M prompt, $0.30 / 1M completion)
	cost := (float64(parsed.Usage.PromptTokens)*0.075 + float64(parsed.Usage.CompletionTokens)*0.30) / 1_000_000.0

	return &ModelRawResponse{
		RawText:           content,
		ProviderRequestID: parsed.ID,
		ModelName:         c.Model,
		TokensIn:          parsed.Usage.PromptTokens,
		TokensOut:         parsed.Usage.CompletionTokens,
		DurationMs:        int(duration.Milliseconds()),
		CostUSD:           cost,
	}, nil
}
