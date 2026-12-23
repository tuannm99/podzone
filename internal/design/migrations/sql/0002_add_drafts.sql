-- +goose Up
ALTER TABLE designs ADD COLUMN drawn BOOLEAN NOT NULL DEFAULT FALSE;

CREATE TABLE design_drafts (
    tenant_id   TEXT NOT NULL,
    store_id    TEXT NOT NULL,
    product_id  TEXT NOT NULL,
    template_id TEXT NOT NULL,
    document    JSONB NOT NULL,
    number      BIGINT NOT NULL CHECK (number > 0),
    -- The revision that was made of exactly this document.
    revision_id TEXT NOT NULL DEFAULT '',
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (tenant_id, store_id, product_id)
);

CREATE TABLE design_versions (
    revision_id TEXT PRIMARY KEY,
    tenant_id   TEXT NOT NULL,
    store_id    TEXT NOT NULL,
    product_id  TEXT NOT NULL,
    template_id TEXT NOT NULL,
    document    JSONB NOT NULL,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_design_versions_product ON design_versions (tenant_id, store_id, product_id, created_at DESC);

-- +goose Down
DROP TABLE design_versions;
DROP TABLE design_drafts;
ALTER TABLE designs DROP COLUMN drawn;
