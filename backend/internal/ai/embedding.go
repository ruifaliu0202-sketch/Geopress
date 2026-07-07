package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

type OpenAIEmbeddingProvider struct {
	apiKey     string
	baseURL    string
	model      string
	dimensions int
	client     *http.Client
}

func NewOpenAIEmbeddingProvider(cfg Config) *OpenAIEmbeddingProvider {
	cfg = normalizeConfig(cfg)
	return &OpenAIEmbeddingProvider{
		apiKey:     strings.TrimSpace(cfg.OpenAIAPIKey),
		baseURL:    strings.TrimRight(emptyAs(cfg.OpenAIBaseURL, "https://api.openai.com/v1"), "/"),
		model:      emptyAs(cfg.EmbeddingModel, "text-embedding-3-small"),
		dimensions: cfg.EmbeddingDimensions,
		client:     &http.Client{Timeout: time.Duration(cfg.RequestTimeout) * time.Second},
	}
}

func (p *OpenAIEmbeddingProvider) Name() string {
	return ProviderOpenAI
}

func (p *OpenAIEmbeddingProvider) Model() string {
	return p.model
}

func (p *OpenAIEmbeddingProvider) EmbedText(ctx context.Context, req EmbeddingRequest) (EmbeddingResponse, error) {
	if p.apiKey == "" {
		return EmbeddingResponse{}, errors.New("OPENAI_API_KEY is required when embedding provider is openai")
	}
	input := strings.TrimSpace(req.Input)
	if input == "" {
		return EmbeddingResponse{}, errors.New("embedding input is empty")
	}

	payload := map[string]any{
		"model": p.model,
		"input": input,
	}
	if p.dimensions > 0 {
		payload["dimensions"] = p.dimensions
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return EmbeddingResponse{}, err
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, p.baseURL+"/embeddings", bytes.NewReader(body))
	if err != nil {
		return EmbeddingResponse{}, err
	}
	httpReq.Header.Set("Authorization", "Bearer "+p.apiKey)
	httpReq.Header.Set("Content-Type", "application/json")

	resp, err := p.client.Do(httpReq)
	if err != nil {
		return EmbeddingResponse{}, err
	}
	defer resp.Body.Close()
	raw, readErr := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if readErr != nil {
		return EmbeddingResponse{}, readErr
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return EmbeddingResponse{}, fmt.Errorf("openai embedding request failed: status %d: %s", resp.StatusCode, string(raw))
	}

	var parsed struct {
		Model string `json:"model"`
		Data  []struct {
			Embedding []float32 `json:"embedding"`
		} `json:"data"`
		Usage responsesAPIUsage `json:"usage"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return EmbeddingResponse{}, fmt.Errorf("openai embedding response is not valid JSON: %w", err)
	}
	if len(parsed.Data) == 0 || len(parsed.Data[0].Embedding) == 0 {
		return EmbeddingResponse{}, errors.New("openai embedding response did not contain an embedding")
	}
	model := parsed.Model
	if model == "" {
		model = p.model
	}
	return EmbeddingResponse{
		Embedding:  parsed.Data[0].Embedding,
		RawOutput:  json.RawMessage(raw),
		Provider:   p.Name(),
		Model:      model,
		Dimensions: len(parsed.Data[0].Embedding),
		TokenUsage: parsed.Usage.toTokenUsage(),
	}, nil
}

type GeminiEmbeddingProvider struct {
	apiKey     string
	baseURL    string
	model      string
	dimensions int
	client     *http.Client
}

func NewGeminiEmbeddingProvider(cfg Config) *GeminiEmbeddingProvider {
	cfg = normalizeConfig(cfg)
	return &GeminiEmbeddingProvider{
		apiKey:     strings.TrimSpace(cfg.GeminiAPIKey),
		baseURL:    "https://generativelanguage.googleapis.com/v1beta",
		model:      emptyAs(cfg.EmbeddingModel, "gemini-embedding-2"),
		dimensions: cfg.EmbeddingDimensions,
		client:     &http.Client{Timeout: time.Duration(cfg.RequestTimeout) * time.Second},
	}
}

func (p *GeminiEmbeddingProvider) Name() string {
	return ProviderGemini
}

func (p *GeminiEmbeddingProvider) Model() string {
	return p.model
}

func (p *GeminiEmbeddingProvider) EmbedText(ctx context.Context, req EmbeddingRequest) (EmbeddingResponse, error) {
	if p.apiKey == "" {
		return EmbeddingResponse{}, errors.New("GEMINI_API_KEY is required when embedding provider is gemini")
	}
	input := strings.TrimSpace(req.Input)
	if input == "" {
		return EmbeddingResponse{}, errors.New("embedding input is empty")
	}

	payload := map[string]any{
		"model": "models/" + strings.TrimPrefix(p.model, "models/"),
		"content": map[string]any{
			"parts": []map[string]string{{"text": input}},
		},
	}
	if p.dimensions > 0 {
		payload["outputDimensionality"] = p.dimensions
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return EmbeddingResponse{}, err
	}

	url := fmt.Sprintf("%s/models/%s:embedContent?key=%s", strings.TrimRight(p.baseURL, "/"), strings.TrimPrefix(p.model, "models/"), p.apiKey)
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return EmbeddingResponse{}, err
	}
	httpReq.Header.Set("Content-Type", "application/json")

	resp, err := p.client.Do(httpReq)
	if err != nil {
		return EmbeddingResponse{}, err
	}
	defer resp.Body.Close()
	raw, readErr := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if readErr != nil {
		return EmbeddingResponse{}, readErr
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return EmbeddingResponse{}, fmt.Errorf("gemini embedding request failed: status %d: %s", resp.StatusCode, string(raw))
	}

	var parsed struct {
		Embedding struct {
			Values []float32 `json:"values"`
		} `json:"embedding"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return EmbeddingResponse{}, fmt.Errorf("gemini embedding response is not valid JSON: %w", err)
	}
	if len(parsed.Embedding.Values) == 0 {
		return EmbeddingResponse{}, errors.New("gemini embedding response did not contain an embedding")
	}
	return EmbeddingResponse{
		Embedding:  parsed.Embedding.Values,
		RawOutput:  json.RawMessage(raw),
		Provider:   p.Name(),
		Model:      p.model,
		Dimensions: len(parsed.Embedding.Values),
	}, nil
}
