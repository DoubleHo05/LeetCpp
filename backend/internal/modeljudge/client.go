package modeljudge

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"strings"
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

const DefaultModel = "gemini-3.5-flash-lite"

// ConfiguredClient uses the server-side API key and never substitutes a fake model.
func ConfiguredClient() (LLMClient, error) {
	if os.Getenv("MODEL_OFF") == "1" {
		return nil, nil
	}
	key := os.Getenv("MODEL_API_KEY")
	if key == "" {
		key = os.Getenv("LLM_API_KEY")
	}
	if key == "" {
		return nil, errors.New("set MODEL_API_KEY or use MODEL_OFF=1")
	}
	return NewRealModelClient("", key, DefaultModel), nil
}

// RealModelClient sends generation requests to the Gemini API.
type RealModelClient struct {
	Endpoint string
	APIKey   string
	Model    string
	Client   *http.Client
}

// NewRealModelClient creates a real LLM API client.
func NewRealModelClient(endpoint, apiKey, model string) *RealModelClient {
	if model == "" {
		model = DefaultModel
	}
	if endpoint == "" {
		endpoint = "https://generativelanguage.googleapis.com/v1beta/models/" + url.PathEscape(model) + ":generateContent"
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
	part := func(text string) map[string]interface{} {
		return map[string]interface{}{"parts": []map[string]string{{"text": text}}}
	}
	reqBody := map[string]interface{}{
		"systemInstruction": part(systemPrompt),
		"contents":          []map[string]interface{}{part(userPrompt)},
		"generationConfig": map[string]interface{}{
			"maxOutputTokens":  1024,
			"responseMimeType": "application/json",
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
	req.Header.Set("x-goog-api-key", c.APIKey)

	resp, err := c.Client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("model provider HTTP status %d", resp.StatusCode)
	}

	var parsed struct {
		ResponseID   string `json:"responseId"`
		ModelVersion string `json:"modelVersion"`
		Candidates   []struct {
			Content struct {
				Parts []struct {
					Text    string `json:"text"`
					Thought bool   `json:"thought"`
				} `json:"parts"`
			} `json:"content"`
		} `json:"candidates"`
		Usage struct {
			PromptTokens  int `json:"promptTokenCount"`
			OutputTokens  int `json:"candidatesTokenCount"`
			ThoughtTokens int `json:"thoughtsTokenCount"`
		} `json:"usageMetadata"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&parsed); err != nil {
		return nil, fmt.Errorf("parse model provider response: %w", err)
	}

	var content strings.Builder
	if len(parsed.Candidates) > 0 {
		for _, part := range parsed.Candidates[0].Content.Parts {
			if !part.Thought {
				content.WriteString(part.Text)
			}
		}
	}
	requestID := resp.Header.Get("x-request-id")
	if requestID == "" {
		requestID = parsed.ResponseID
	}
	model := parsed.ModelVersion
	if model == "" {
		model = c.Model
	}
	tokensOut := parsed.Usage.OutputTokens + parsed.Usage.ThoughtTokens
	cost := (float64(parsed.Usage.PromptTokens)*0.30 + float64(tokensOut)*2.50) / 1_000_000

	return &ModelRawResponse{
		RawText:           content.String(),
		ProviderRequestID: requestID,
		ModelName:         model,
		TokensIn:          parsed.Usage.PromptTokens,
		TokensOut:         tokensOut,
		DurationMs:        int(time.Since(start).Milliseconds()),
		CostUSD:           cost,
	}, nil
}
