CREATE TABLE IF NOT EXISTS backstage_entities (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    service_id      UUID,
    service_name    VARCHAR(255) NOT NULL,
    entity_kind     VARCHAR(50) NOT NULL,
    entity_name     VARCHAR(255) NOT NULL,
    entity_namespace VARCHAR(100) NOT NULL DEFAULT 'default',
    entity_yaml     TEXT NOT NULL,
    entity_json     JSONB NOT NULL,
    health_status   VARCHAR(20) NOT NULL DEFAULT 'unknown',
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_backstage_entities_unique
    ON backstage_entities(service_name, entity_kind, entity_namespace, entity_name);

CREATE INDEX IF NOT EXISTS idx_backstage_entities_service ON backstage_entities(service_name);
CREATE INDEX IF NOT EXISTS idx_backstage_entities_kind ON backstage_entities(entity_kind);
