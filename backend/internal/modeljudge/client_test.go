package modeljudge

import (
	"context"
	"io"
	"math"
	"net/http"
	"strings"
	"testing"
)

type modelTransport func(*http.Request) (*http.Response, error)

func (fn modelTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	return fn(req)
}

func TestGeminiClientKeepsProviderMetadata(t *testing.T) {
	client := NewRealModelClient("", "fake-test-key", "")
	client.Client.Transport = modelTransport(func(req *http.Request) (*http.Response, error) {
		if req.URL.Path != "/v1beta/models/"+DefaultModel+":generateContent" || req.Header.Get("x-goog-api-key") != "fake-test-key" {
			t.Fatalf("unexpected provider request method=%s path=%s", req.Method, req.URL.Path)
		}
		body, err := io.ReadAll(req.Body)
		if err != nil {
			return nil, err
		}
		for _, value := range []string{"systemInstruction", "contents", "application/json", "test statement", "test instructions"} {
			if !strings.Contains(string(body), value) {
				t.Errorf("provider body missing %q", value)
			}
		}
		return &http.Response{
			StatusCode: 200,
			Body: io.NopCloser(strings.NewReader(`{
				"responseId": "provider-response", "modelVersion": "model-version",
				"usageMetadata": {"promptTokenCount": 800, "candidatesTokenCount": 30, "thoughtsTokenCount": 20},
				"candidates": [{"content": {"parts": [{"thought": true, "text":"hidden"}, {"text":"{}"}]}}]
			}`)),
		}, nil
	})
	response, err := client.Call(context.Background(), "test instructions", "test statement")
	if err != nil {
		t.Fatal(err)
	}
	if response.ProviderRequestID != "provider-response" || response.ModelName != "model-version" ||
		response.RawText != "{}" || response.TokensIn != 800 || response.TokensOut != 50 ||
		math.Abs(response.CostUSD-0.000365) > 1e-9 {
		t.Fatalf("unexpected metadata: %+v", response)
	}
}
