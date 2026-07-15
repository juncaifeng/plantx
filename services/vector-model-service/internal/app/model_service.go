package app

import (
	"context"
	"fmt"
	"os"
	"strings"

	kitctx "github.com/plantx/kit/kit-go/context"
	kiterrors "github.com/plantx/kit/kit-go/errors"
	"github.com/plantx/services/vector-model-service/internal/domain"
)

const defaultListLimit int32 = 50

// VectorModelService implements vector model use cases.
type VectorModelService struct {
	repo      domain.Repository
	providers map[domain.ProviderType]domain.EmbeddingProvider
}

// NewVectorModelService creates a new VectorModelService.
func NewVectorModelService(repo domain.Repository, providers map[domain.ProviderType]domain.EmbeddingProvider) *VectorModelService {
	if providers == nil {
		providers = map[domain.ProviderType]domain.EmbeddingProvider{}
	}
	return &VectorModelService{repo: repo, providers: providers}
}

// Create registers a new vector model connector.
func (s *VectorModelService) Create(ctx context.Context, name, modelID string, providerType domain.ProviderType, endpoint, apiKeyEnv string, dimensions int32, labels map[string]string) (*domain.VectorModel, error) {
	tenant := kitctx.GetTenant(ctx)
	if tenant.ID == "" {
		return nil, kiterrors.New(kiterrors.CodeInvalidInput, "tenant context missing")
	}
	if apiKeyEnv != "" {
		if _, ok := os.LookupEnv(apiKeyEnv); !ok {
			return nil, kiterrors.New(kiterrors.CodeInvalidInput, fmt.Sprintf("api_key_env %q is not set in environment", apiKeyEnv))
		}
	}
	m, err := domain.NewVectorModel(tenant.ID, name, modelID, providerType, endpoint, apiKeyEnv, dimensions, labels)
	if err != nil {
		return nil, kiterrors.Wrap(kiterrors.CodeInvalidInput, "invalid model", err)
	}
	if err := s.repo.Save(ctx, m); err != nil {
		return nil, kiterrors.Wrap(kiterrors.CodeInternal, "failed to save model", err)
	}
	return m, nil
}

// Get fetches a model by id within the current tenant.
func (s *VectorModelService) Get(ctx context.Context, id string) (*domain.VectorModel, error) {
	m, err := s.repo.Get(ctx, id)
	if err != nil {
		return nil, kiterrors.Wrap(kiterrors.CodeInternal, "failed to get model", err)
	}
	if m == nil {
		return nil, kiterrors.New(kiterrors.CodeNotFound, fmt.Sprintf("model %s not found", id))
	}
	return m, nil
}

// List lists models with simple offset/limit pagination.
func (s *VectorModelService) List(ctx context.Context, pageToken string, pageSize int32) ([]*domain.VectorModel, string, int32, error) {
	tenant := kitctx.GetTenant(ctx)
	if tenant.ID == "" {
		return nil, "", 0, kiterrors.New(kiterrors.CodeInvalidInput, "tenant context missing")
	}
	if pageSize <= 0 || pageSize > 200 {
		pageSize = defaultListLimit
	}
	var offset int32
	if pageToken != "" {
		// simple numeric page token
		var o int
		if _, err := fmt.Sscanf(pageToken, "%d", &o); err != nil {
			return nil, "", 0, kiterrors.New(kiterrors.CodeInvalidInput, "invalid page_token")
		}
		offset = int32(o)
	}
	list, total, err := s.repo.List(ctx, offset, pageSize)
	if err != nil {
		return nil, "", 0, kiterrors.Wrap(kiterrors.CodeInternal, "failed to list models", err)
	}
	var nextToken string
	if int32(len(list)) == pageSize && offset+pageSize < total {
		nextToken = fmt.Sprintf("%d", offset+pageSize)
	}
	return list, nextToken, total, nil
}

// Update updates a model's mutable fields.
func (s *VectorModelService) Update(ctx context.Context, id string, name, modelID *string, providerType *domain.ProviderType, endpoint *string, dimensions *int32, labels map[string]string, apiKeyEnv *string) (*domain.VectorModel, error) {
	m, err := s.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if name != nil {
		m.Name = *name
	}
	if modelID != nil {
		m.ModelID = *modelID
	}
	if providerType != nil {
		m.ProviderType = *providerType
	}
	if endpoint != nil {
		m.Endpoint = strings.TrimRight(*endpoint, "/")
	}
	if dimensions != nil {
		m.Dimensions = *dimensions
	}
	if labels != nil {
		m.Labels = labels
	}
	if apiKeyEnv != nil && *apiKeyEnv != "" {
		if _, ok := os.LookupEnv(*apiKeyEnv); !ok {
			return nil, kiterrors.New(kiterrors.CodeInvalidInput, fmt.Sprintf("api_key_env %q is not set in environment", *apiKeyEnv))
		}
		m.APIKeyEnv = *apiKeyEnv
	}
	updated, err := s.repo.Update(ctx, m)
	if err != nil {
		return nil, kiterrors.Wrap(kiterrors.CodeInternal, "failed to update model", err)
	}
	return updated, nil
}

// Delete removes a model.
func (s *VectorModelService) Delete(ctx context.Context, id string) error {
	ok, err := s.repo.Delete(ctx, id)
	if err != nil {
		return kiterrors.Wrap(kiterrors.CodeInternal, "failed to delete model", err)
	}
	if !ok {
		return kiterrors.New(kiterrors.CodeNotFound, fmt.Sprintf("model %s not found", id))
	}
	return nil
}

// Embed produces embeddings by looking up the model and dispatching to the right provider.
func (s *VectorModelService) Embed(ctx context.Context, modelID string, inputs []string) ([]*domain.EmbeddingVector, string, int32, error) {
	if len(inputs) == 0 {
		return nil, "", 0, kiterrors.New(kiterrors.CodeInvalidInput, "inputs must not be empty")
	}
	m, err := s.Get(ctx, modelID)
	if err != nil {
		return nil, "", 0, err
	}
	prov, ok := s.providers[m.ProviderType]
	if !ok {
		return nil, "", 0, kiterrors.New(kiterrors.CodeInvalidInput, fmt.Sprintf("provider type %q not configured", m.ProviderType))
	}
	vectors, providerModelID, err := prov.Embed(ctx, m, inputs)
	if err != nil {
		return nil, "", 0, kiterrors.Wrap(kiterrors.CodeInternal, "embedding call failed", err)
	}
	out := make([]*domain.EmbeddingVector, 0, len(vectors))
	var dims int32
	for _, v := range vectors {
		if dims == 0 {
			dims = int32(len(v))
		}
		out = append(out, &domain.EmbeddingVector{Values: v, Dimensions: int32(len(v))})
	}
	return out, providerModelID, dims, nil
}
