package openai

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/plantx/services/vector-model-service/internal/domain"
)

// Provider implements domain.EmbeddingProvider against an OpenAI-compatible
// `/v1/embeddings` endpoint (OpenAI, Azure OpenAI, vLLM, Ollama, etc.).
type Provider struct {
	client *http.Client
}

// New creates a new OpenAI-compatible provider.
func New() *Provider {
	return &Provider{client: &http.Client{Timeout: 60 * time.Second}}
}

type embeddingRequest struct {
	Input      any    `json:"input"`
	Model      string `json:"model"`
	Dimensions int32  `json:"dimensions,omitempty"`
}

type embeddingData struct {
	Object    string    `json:"object"`
	Index     int       `json:"index"`
	Embedding []float32 `json:"embedding"`
}

type embeddingResponse struct {
	Object string         `json:"object"`
	Data   []embeddingData `json:"data"`
	Model  string         `json:"model"`
	Usage  map[string]any `json:"usage"`
}

type errorResponse struct {
	Error struct {
		Message string `json:"message"`
		Type    string `json:"type"`
	} `json:"error"`
}

// Embed calls /v1/embeddings on the configured endpoint.
func (p *Provider) Embed(ctx context.Context, m *domain.VectorModel, inputs []string) ([][]float32, string, error) {
	apiKey := os.Getenv(m.APIKeyEnv)
	if apiKey == "" {
		return nil, "", fmt.Errorf("API key not available: env %q empty or not set", m.APIKeyEnv)
	}
	endpoint := strings.TrimRight(m.Endpoint, "/")
	if endpoint == "" {
		endpoint = "https://api.openai.com"
	}
	url := endpoint + "/v1/embeddings"

	// The OpenAI API accepts both a single string and an array of strings.
	var input any
	if len(inputs) == 1 {
		input = inputs[0]
	} else {
		input = inputs
	}
	body := embeddingRequest{Input: input, Model: m.ModelID}
	if m.Dimensions > 0 {
		body.Dimensions = m.Dimensions
	}
	buf, err := json.Marshal(body)
	if err != nil {
		return nil, "", fmt.Errorf("marshal request: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(buf))
	if err != nil {
		return nil, "", fmt.Errorf("new request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+apiKey)

	resp, err := p.client.Do(req)
	if err != nil {
		return nil, "", fmt.Errorf("http request: %w", err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, "", fmt.Errorf("read response: %w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		var er errorResponse
		_ = json.Unmarshal(data, &er)
		return nil, "", fmt.Errorf("provider returned %d: %s", resp.StatusCode, er.Error.Message)
	}
	var out embeddingResponse
	if err := json.Unmarshal(data, &out); err != nil {
		return nil, "", fmt.Errorf("decode response: %w", err)
	}
	// Order by index to be safe.
	ordered := make([][]float32, len(out.Data))
	for _, d := range out.Data {
		if d.Index < 0 || d.Index >= len(ordered) {
			return nil, "", fmt.Errorf("provider returned out-of-range index %d", d.Index)
		}
		ordered[d.Index] = d.Embedding
	}
	return ordered, out.Model, nil
}
