package domain

import (
	"context"
	"time"
)

// ProviderType enumerates supported embedding providers.
type ProviderType string

const (
	ProviderUnspecified     ProviderType = ""
	ProviderOpenAICompatible ProviderType = "openai_compatible"
)

// VectorModel is the aggregate root representing a configured embedding connector.
type VectorModel struct {
	ID           string
	TenantID     string
	Name         string
	ModelID      string
	ProviderType ProviderType
	Endpoint     string
	APIKeyEnv    string
	Dimensions   int32
	Labels       map[string]string
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

// EmbeddingVector is a single embedding result.
type EmbeddingVector struct {
	Values     []float32
	Dimensions int32
}

// Repository defines persistence operations for VectorModel (tenant-scoped).
type Repository interface {
	Save(ctx context.Context, m *VectorModel) error
	Get(ctx context.Context, id string) (*VectorModel, error)
	List(ctx context.Context, offset, limit int32) ([]*VectorModel, int32, error)
	Update(ctx context.Context, m *VectorModel) (*VectorModel, error)
	Delete(ctx context.Context, id string) (bool, error)
}

// EmbeddingProvider abstracts over a backend embedding API.
type EmbeddingProvider interface {
	Embed(ctx context.Context, m *VectorModel, inputs []string) (vectors [][]float32, providerModelID string, err error)
}
