-- +goose Up
CREATE TABLE designs (
    id             TEXT PRIMARY KEY,
    tenant_id      TEXT NOT NULL,
    store_id       TEXT NOT NULL,
    name           TEXT NOT NULL,
    status         TEXT NOT NULL CHECK (status IN ('uploading', 'checking', 'ready', 'rejected')),
    error          TEXT NOT NULL DEFAULT '',
    -- Empty once the uploaded file has been deleted.
    upload_key     TEXT NOT NULL,
    upload_bytes   BIGINT NOT NULL,
    image_key      TEXT NOT NULL DEFAULT '',
    preview_key    TEXT NOT NULL DEFAULT '',
    sha256         TEXT NOT NULL DEFAULT '',
    width          INTEGER NOT NULL DEFAULT 0,
    height         INTEGER NOT NULL DEFAULT 0,
    preview_width  INTEGER NOT NULL DEFAULT 0,
    preview_height INTEGER NOT NULL DEFAULT 0,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    check_attempts INTEGER NOT NULL DEFAULT 0,
    -- When a worker may take the check: after a pause, or when the lease ends.
    check_at       TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    lease_token    TEXT NOT NULL DEFAULT '',
    -- When a worker last took it, so that workspaces take turns.
    checked_at     TIMESTAMPTZ,
    CHECK (status <> 'ready' OR (image_key <> '' AND preview_key <> '' AND width > 0 AND height > 0))
);

CREATE INDEX idx_designs_store ON designs (tenant_id, store_id, created_at DESC);
CREATE INDEX idx_designs_uploads ON designs (created_at) WHERE upload_key <> '';
CREATE INDEX idx_designs_waiting ON designs (tenant_id, created_at) WHERE status = 'checking';
CREATE INDEX idx_designs_turns ON designs (tenant_id, checked_at DESC);

-- +goose Down
DROP TABLE designs;
