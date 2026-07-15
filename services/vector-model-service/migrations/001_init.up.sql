-- Vector Model Service initial schema

CREATE TABLE IF NOT EXISTS vector_models (
    id            TEXT PRIMARY KEY,
    tenant_id     TEXT NOT NULL,
    name          TEXT NOT NULL,
    model_id      TEXT NOT NULL,
    provider_type TEXT NOT NULL DEFAULT 'openai_compatible',
    endpoint      TEXT NOT NULL DEFAULT '',
    api_key_env   TEXT NOT NULL DEFAULT '',
    dimensions    INTEGER NOT NULL DEFAULT 0,
    labels        JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_vector_models_tenant ON vector_models(tenant_id);
