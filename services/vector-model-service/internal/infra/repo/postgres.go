package repo

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	kitctx "github.com/plantx/kit/kit-go/context"
	"github.com/plantx/kit/kit-go/db"
	"github.com/plantx/services/vector-model-service/internal/domain"
	"github.com/plantx/services/vector-model-service/internal/infra/sqlc"
	"github.com/sqlc-dev/pqtype"
)

// PostgresRepo implements domain.Repository using PostgreSQL via sqlc.
type PostgresRepo struct {
	queries *sqlc.Queries
}

// NewPostgresRepo creates a new PostgresRepo.
func NewPostgresRepo(d db.DB) *PostgresRepo {
	return &PostgresRepo{queries: sqlc.New(d)}
}

func tenantID(ctx context.Context) string {
	return kitctx.GetTenant(ctx).ID
}

// Save persists a new vector model.
func (r *PostgresRepo) Save(ctx context.Context, m *domain.VectorModel) error {
	labels, err := json.Marshal(m.Labels)
	if err != nil {
		return fmt.Errorf("marshal labels: %w", err)
	}
	_, err = r.queries.CreateVectorModel(ctx, sqlc.CreateVectorModelParams{
		ID:           m.ID,
		TenantID:     m.TenantID,
		Name:         m.Name,
		ModelID:      m.ModelID,
		ProviderType: string(m.ProviderType),
		Endpoint:     m.Endpoint,
		ApiKeyEnv:    m.APIKeyEnv,
		Dimensions:   m.Dimensions,
		Labels:       labels,
	})
	return err
}

// Get retrieves a model by id scoped to the current tenant.
func (r *PostgresRepo) Get(ctx context.Context, id string) (*domain.VectorModel, error) {
	row, err := r.queries.GetVectorModel(ctx, sqlc.GetVectorModelParams{
		ID:       id,
		TenantID: tenantID(ctx),
	})
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get model: %w", err)
	}
	return toDomain(row)
}

// List returns models in the current tenant with pagination, plus total count.
func (r *PostgresRepo) List(ctx context.Context, offset, limit int32) ([]*domain.VectorModel, int32, error) {
	tid := tenantID(ctx)
	total, err := r.queries.CountVectorModels(ctx, tid)
	if err != nil {
		return nil, 0, fmt.Errorf("count models: %w", err)
	}
	rows, err := r.queries.ListVectorModels(ctx, sqlc.ListVectorModelsParams{
		TenantID: tid,
		Limit:    limit,
		Offset:   offset,
	})
	if err != nil {
		return nil, 0, fmt.Errorf("list models: %w", err)
	}
	out := make([]*domain.VectorModel, 0, len(rows))
	for _, row := range rows {
		m, err := toDomain(row)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, m)
	}
	return out, int32(total), nil
}

// Update applies updates to an existing model.
func (r *PostgresRepo) Update(ctx context.Context, m *domain.VectorModel) (*domain.VectorModel, error) {
	labels, err := json.Marshal(m.Labels)
	if err != nil {
		return nil, fmt.Errorf("marshal labels: %w", err)
	}
	row, err := r.queries.UpdateVectorModel(ctx, sqlc.UpdateVectorModelParams{
		ID:           m.ID,
		TenantID:     m.TenantID,
		Name:         sql.NullString{String: m.Name, Valid: m.Name != ""},
		ModelID:      sql.NullString{String: m.ModelID, Valid: m.ModelID != ""},
		ProviderType: sql.NullString{String: string(m.ProviderType), Valid: m.ProviderType != domain.ProviderUnspecified},
		Endpoint:     sql.NullString{String: m.Endpoint, Valid: m.Endpoint != ""},
		ApiKeyEnv:    sql.NullString{String: m.APIKeyEnv, Valid: m.APIKeyEnv != ""},
		Dimensions:   sql.NullInt32{Int32: m.Dimensions, Valid: m.Dimensions > 0},
		Labels:       pqtype.NullRawMessage{RawMessage: labels, Valid: len(labels) > 0},
	})
	if err != nil {
		return nil, fmt.Errorf("update model: %w", err)
	}
	return toDomain(row)
}

// Delete removes a model, returning true if a row was affected.
func (r *PostgresRepo) Delete(ctx context.Context, id string) (bool, error) {
	n, err := r.queries.DeleteVectorModel(ctx, sqlc.DeleteVectorModelParams{
		ID:       id,
		TenantID: tenantID(ctx),
	})
	if err != nil {
		return false, fmt.Errorf("delete model: %w", err)
	}
	return n > 0, nil
}

func toDomain(row sqlc.VectorModel) (*domain.VectorModel, error) {
	var labels map[string]string
	if len(row.Labels) > 0 {
		if err := json.Unmarshal(row.Labels, &labels); err != nil {
			return nil, fmt.Errorf("unmarshal labels: %w", err)
		}
	} else {
		labels = map[string]string{}
	}
	return &domain.VectorModel{
		ID:           row.ID,
		TenantID:     row.TenantID,
		Name:         row.Name,
		ModelID:      row.ModelID,
		ProviderType: domain.ProviderType(row.ProviderType),
		Endpoint:     row.Endpoint,
		APIKeyEnv:    row.ApiKeyEnv,
		Dimensions:   row.Dimensions,
		Labels:       labels,
		CreatedAt:    row.CreatedAt,
		UpdatedAt:    row.UpdatedAt,
	}, nil
}
