package domain

import (
	"errors"
	"time"

	"github.com/google/uuid"
)

// NewVectorModel constructs a new VectorModel with generated ID.
func NewVectorModel(tenantID, name, modelID string, providerType ProviderType, endpoint, apiKeyEnv string, dimensions int32, labels map[string]string) (*VectorModel, error) {
	if tenantID == "" {
		return nil, errors.New("tenant id is required")
	}
	if name == "" {
		return nil, errors.New("name is required")
	}
	if modelID == "" {
		return nil, errors.New("model_id is required")
	}
	if providerType == ProviderUnspecified {
		providerType = ProviderOpenAICompatible
	}
	if labels == nil {
		labels = map[string]string{}
	}
	now := time.Now().UTC()
	return &VectorModel{
		ID:           uuid.NewString(),
		TenantID:     tenantID,
		Name:         name,
		ModelID:      modelID,
		ProviderType: providerType,
		Endpoint:     endpoint,
		APIKeyEnv:    apiKeyEnv,
		Dimensions:   dimensions,
		Labels:       labels,
		CreatedAt:    now,
		UpdatedAt:    now,
	}, nil
}
