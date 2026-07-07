package ai

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestResponsesAPIResponseOutputText(t *testing.T) {
	response := responsesAPIResponse{
		Output: []responsesAPIOutput{
			{Type: "reasoning"},
			{
				Type: "message",
				Content: []responsesAPIOutputContent{
					{Type: "output_text", Text: `{"title":"A"}`},
				},
			},
		},
	}

	if got := response.outputText(); got != `{"title":"A"}` {
		t.Fatalf("outputText() = %q", got)
	}
}

func TestResponsesAPIResponseOutputTextPrefersHelper(t *testing.T) {
	response := responsesAPIResponse{
		OutputText: `{"title":"B"}`,
		Output: []responsesAPIOutput{
			{
				Type: "message",
				Content: []responsesAPIOutputContent{
					{Type: "output_text", Text: `{"title":"A"}`},
				},
			},
		},
	}

	if got := response.outputText(); got != `{"title":"B"}` {
		t.Fatalf("outputText() = %q", got)
	}
}

func TestOpenAIEmbeddingProviderParsesEmbeddingResponse(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/embeddings" {
			t.Fatalf("path = %s, want /embeddings", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"model":"text-embedding-3-small",
			"data":[{"embedding":[0.1,0.2,0.3]}],
			"usage":{"input_tokens":4,"output_tokens":0,"total_tokens":4}
		}`))
	}))
	defer server.Close()

	provider := NewOpenAIEmbeddingProvider(Config{
		EmbeddingProvider:   ProviderOpenAI,
		OpenAIAPIKey:        "sk-test",
		OpenAIBaseURL:       server.URL,
		EmbeddingModel:      "text-embedding-3-small",
		EmbeddingDimensions: 3,
		RequestTimeout:      5,
	})
	response, err := provider.EmbedText(context.Background(), EmbeddingRequest{Input: "hello"})
	if err != nil {
		t.Fatalf("EmbedText returned error: %v", err)
	}
	if response.Provider != ProviderOpenAI || response.Model != "text-embedding-3-small" || response.Dimensions != 3 {
		t.Fatalf("unexpected metadata: %#v", response)
	}
	if len(response.Embedding) != 3 || response.TokenUsage.TotalTokens != 4 {
		t.Fatalf("unexpected embedding response: %#v", response)
	}
}

func TestGeminiEmbeddingProviderParsesEmbeddingResponse(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1beta/models/gemini-embedding-2:embedContent" {
			t.Fatalf("path = %s, want embedContent endpoint", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"embedding":{"values":[0.4,0.5,0.6]}}`))
	}))
	defer server.Close()

	provider := NewGeminiEmbeddingProvider(Config{
		EmbeddingProvider:   ProviderGemini,
		GeminiAPIKey:        "gemini-test",
		EmbeddingModel:      "gemini-embedding-2",
		EmbeddingDimensions: 3,
		RequestTimeout:      5,
	})
	provider.baseURL = server.URL + "/v1beta"
	response, err := provider.EmbedText(context.Background(), EmbeddingRequest{Input: "hello"})
	if err != nil {
		t.Fatalf("EmbedText returned error: %v", err)
	}
	if response.Provider != ProviderGemini || response.Model != "gemini-embedding-2" || response.Dimensions != 3 || len(response.Embedding) != 3 {
		t.Fatalf("unexpected embedding response: %#v", response)
	}
}
