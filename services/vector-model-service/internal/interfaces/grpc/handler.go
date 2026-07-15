package grpc

import (
	"context"

	"github.com/plantx/kit/kit-go/errors"
	"github.com/plantx/services/vector-model-service/api"
	"github.com/plantx/services/vector-model-service/internal/app"
	"github.com/plantx/services/vector-model-service/internal/domain"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// Handler implements VectorModelServiceServer.
type Handler struct {
	api.UnimplementedVectorModelServiceServer
	svc *app.VectorModelService
}

// NewHandler creates a new Handler.
func NewHandler(svc *app.VectorModelService) *Handler {
	return &Handler{svc: svc}
}

func (h *Handler) CreateModel(ctx context.Context, req *api.CreateModelRequest) (*api.VectorModel, error) {
	m, err := h.svc.Create(ctx,
		req.Name,
		req.ModelId,
		domainProviderType(req.ProviderType),
		req.Endpoint,
		req.ApiKeyEnv,
		req.Dimensions,
		req.Labels,
	)
	if err != nil {
		return nil, mapError(err)
	}
	return toProto(m), nil
}

func (h *Handler) GetModel(ctx context.Context, req *api.GetModelRequest) (*api.VectorModel, error) {
	m, err := h.svc.Get(ctx, req.Id)
	if err != nil {
		return nil, mapError(err)
	}
	return toProto(m), nil
}

func (h *Handler) ListModels(ctx context.Context, req *api.ListModelsRequest) (*api.ListModelsResponse, error) {
	list, next, total, err := h.svc.List(ctx, req.PageToken, req.PageSize)
	if err != nil {
		return nil, mapError(err)
	}
	out := make([]*api.VectorModel, 0, len(list))
	for _, m := range list {
		out = append(out, toProto(m))
	}
	return &api.ListModelsResponse{
		Models:        out,
		NextPageToken: next,
		Total:         total,
	}, nil
}

func (h *Handler) UpdateModel(ctx context.Context, req *api.UpdateModelRequest) (*api.VectorModel, error) {
	var name, modelID, endpoint, apiKeyEnv *string
	var providerType *domain.ProviderType
	var dims *int32
	if req.Name != nil {
		v := *req.Name
		name = &v
	}
	if req.ModelId != nil {
		v := *req.ModelId
		modelID = &v
	}
	if req.ProviderType != nil {
		v := domainProviderType(*req.ProviderType)
		providerType = &v
	}
	if req.Endpoint != nil {
		v := *req.Endpoint
		endpoint = &v
	}
	if req.Dimensions != nil {
		v := *req.Dimensions
		dims = &v
	}
	if req.ApiKeyEnv != nil {
		v := *req.ApiKeyEnv
		apiKeyEnv = &v
	}
	m, err := h.svc.Update(ctx, req.Id, name, modelID, providerType, endpoint, dims, req.Labels, apiKeyEnv)
	if err != nil {
		return nil, mapError(err)
	}
	return toProto(m), nil
}

func (h *Handler) DeleteModel(ctx context.Context, req *api.DeleteModelRequest) (*api.DeleteModelResponse, error) {
	if err := h.svc.Delete(ctx, req.Id); err != nil {
		return nil, mapError(err)
	}
	return &api.DeleteModelResponse{Success: true}, nil
}

func (h *Handler) Embed(ctx context.Context, req *api.EmbedRequest) (*api.EmbedResponse, error) {
	vecs, providerModelID, dims, err := h.svc.Embed(ctx, req.ModelId, req.Inputs)
	if err != nil {
		return nil, mapError(err)
	}
	out := make([]*api.EmbeddingVector, 0, len(vecs))
	for _, v := range vecs {
		out = append(out, &api.EmbeddingVector{Values: v.Values, Dimensions: v.Dimensions})
	}
	return &api.EmbedResponse{
		ModelId:         req.ModelId,
		Embeddings:      out,
		Dimensions:      dims,
		ProviderModelId: providerModelID,
	}, nil
}

func mapError(err error) error {
	if k, ok := err.(*errors.KitError); ok {
		switch k.Code {
		case errors.CodeNotFound:
			return status.Error(codes.NotFound, k.Message)
		case errors.CodeInvalidInput:
			return status.Error(codes.InvalidArgument, k.Message)
		case errors.CodeUnauthorized:
			return status.Error(codes.Unauthenticated, k.Message)
		case errors.CodeForbidden:
			return status.Error(codes.PermissionDenied, k.Message)
		}
		return status.Error(codes.Internal, err.Error())
	}
	return err
}

func domainProviderType(p api.ProviderType) domain.ProviderType {
	switch p {
	case api.ProviderType_PROVIDER_TYPE_OPENAI_COMPATIBLE:
		return domain.ProviderOpenAICompatible
	default:
		return domain.ProviderUnspecified
	}
}

func protoProviderType(p domain.ProviderType) api.ProviderType {
	switch p {
	case domain.ProviderOpenAICompatible:
		return api.ProviderType_PROVIDER_TYPE_OPENAI_COMPATIBLE
	default:
		return api.ProviderType_PROVIDER_TYPE_UNSPECIFIED
	}
}

func toProto(m *domain.VectorModel) *api.VectorModel {
	return &api.VectorModel{
		Id:           m.ID,
		TenantId:     m.TenantID,
		Name:         m.Name,
		ModelId:      m.ModelID,
		ProviderType: protoProviderType(m.ProviderType),
		Endpoint:     m.Endpoint,
		Dimensions:   m.Dimensions,
		Labels:       m.Labels,
		CreatedAt:    timestamppb.New(m.CreatedAt),
		UpdatedAt:    timestamppb.New(m.UpdatedAt),
	}
}
