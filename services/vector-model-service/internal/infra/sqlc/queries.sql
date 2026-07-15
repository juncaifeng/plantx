-- name: CreateVectorModel :one
INSERT INTO vector_models (id, tenant_id, name, model_id, provider_type, endpoint, api_key_env, dimensions, labels)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
RETURNING *;

-- name: GetVectorModel :one
SELECT * FROM vector_models
WHERE id = $1 AND tenant_id = $2;

-- name: ListVectorModels :many
SELECT * FROM vector_models
WHERE tenant_id = $1
ORDER BY created_at DESC
LIMIT $2 OFFSET $3;

-- name: CountVectorModels :one
SELECT COUNT(*) FROM vector_models
WHERE tenant_id = $1;

-- name: UpdateVectorModel :one
UPDATE vector_models
SET
  name = COALESCE(sqlc.narg(name), name),
  model_id = COALESCE(sqlc.narg(model_id), model_id),
  provider_type = COALESCE(sqlc.narg(provider_type), provider_type),
  endpoint = COALESCE(sqlc.narg(endpoint), endpoint),
  api_key_env = COALESCE(sqlc.narg(api_key_env), api_key_env),
  dimensions = COALESCE(sqlc.narg(dimensions), dimensions),
  labels = COALESCE(sqlc.narg(labels), labels),
  updated_at = NOW()
WHERE id = $1 AND tenant_id = $2
RETURNING *;

-- name: DeleteVectorModel :execrows
DELETE FROM vector_models
WHERE id = $1 AND tenant_id = $2;
