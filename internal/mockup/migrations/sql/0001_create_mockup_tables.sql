-- +goose Up
CREATE TABLE mockup_templates (
    id           TEXT PRIMARY KEY,
    key          TEXT NOT NULL,
    version      INTEGER NOT NULL CHECK (version > 0),
    content_hash TEXT NOT NULL,
    name         TEXT NOT NULL,
    product_type TEXT NOT NULL,
    source       TEXT NOT NULL CHECK (source <> ''),
    license      TEXT NOT NULL CHECK (license <> ''),
    created_at   TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (key, version)
);

CREATE TABLE mockup_template_sides (
    template_id     TEXT NOT NULL REFERENCES mockup_templates (id) ON DELETE CASCADE,
    name            TEXT NOT NULL,
    position        INTEGER NOT NULL,
    image_width     INTEGER NOT NULL,
    image_height    INTEGER NOT NULL,
    print_corners   JSONB NOT NULL,
    print_width_mm  DOUBLE PRECISION NOT NULL CHECK (print_width_mm > 0),
    print_height_mm DOUBLE PRECISION NOT NULL CHECK (print_height_mm > 0),
    layers          JSONB NOT NULL,
    displacement_px DOUBLE PRECISION NOT NULL,
    PRIMARY KEY (template_id, name)
);

CREATE TABLE mockup_template_colors (
    template_id TEXT NOT NULL REFERENCES mockup_templates (id) ON DELETE CASCADE,
    name        TEXT NOT NULL,
    position    INTEGER NOT NULL,
    hex         TEXT NOT NULL,
    bases       JSONB NOT NULL,
    PRIMARY KEY (template_id, name)
);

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
    CHECK (status <> 'ready' OR (image_key <> '' AND preview_key <> '' AND width > 0 AND height > 0))
);

CREATE INDEX idx_designs_store ON designs (tenant_id, store_id, created_at DESC);
CREATE INDEX idx_designs_uploads ON designs (created_at) WHERE upload_key <> '';

CREATE TABLE design_revisions (
    id          TEXT PRIMARY KEY,
    tenant_id   TEXT NOT NULL,
    store_id    TEXT NOT NULL,
    product_id  TEXT NOT NULL,
    template_id TEXT NOT NULL REFERENCES mockup_templates (id),
    -- Set when the revision passed the check for approval; its images then stay.
    kept_at     TIMESTAMPTZ,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_design_revisions_product
    ON design_revisions (tenant_id, store_id, product_id, created_at DESC);

CREATE TABLE design_placements (
    revision_id      TEXT NOT NULL REFERENCES design_revisions (id) ON DELETE CASCADE,
    tenant_id        TEXT NOT NULL,
    store_id         TEXT NOT NULL,
    side             TEXT NOT NULL,
    position         INTEGER NOT NULL,
    design_id        TEXT NOT NULL REFERENCES designs (id),
    center_x_mm      DOUBLE PRECISION NOT NULL,
    center_y_mm      DOUBLE PRECISION NOT NULL,
    width_mm         DOUBLE PRECISION NOT NULL CHECK (width_mm > 0),
    rotation_degrees DOUBLE PRECISION NOT NULL,
    dpi              DOUBLE PRECISION NOT NULL,
    PRIMARY KEY (revision_id, side)
);

CREATE TABLE render_jobs (
    id           TEXT PRIMARY KEY,
    tenant_id    TEXT NOT NULL,
    store_id     TEXT NOT NULL,
    kind         TEXT NOT NULL CHECK (kind IN ('check', 'mockup', 'print')),
    input_hash   TEXT NOT NULL,
    design_id    TEXT NOT NULL REFERENCES designs (id) ON DELETE CASCADE,
    revision_id  TEXT REFERENCES design_revisions (id) ON DELETE CASCADE,
    side         TEXT NOT NULL DEFAULT '',
    color        TEXT NOT NULL DEFAULT '',
    status       TEXT NOT NULL CHECK (status IN ('queued', 'running', 'done', 'failed')),
    attempts     INTEGER NOT NULL DEFAULT 0,
    -- When a worker may take the job: after a pause, or when the lease ends.
    available_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    lease_token  TEXT NOT NULL DEFAULT '',
    result_key   TEXT NOT NULL DEFAULT '',
    error        TEXT NOT NULL DEFAULT '',
    created_at   TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (tenant_id, input_hash)
);

CREATE INDEX idx_render_jobs_waiting ON render_jobs (tenant_id, created_at)
    WHERE status IN ('queued', 'running');
CREATE INDEX idx_render_jobs_finished ON render_jobs (updated_at)
    WHERE status IN ('done', 'failed');

-- Revisions with the same placement share their images.
CREATE TABLE revision_renders (
    revision_id TEXT NOT NULL REFERENCES design_revisions (id) ON DELETE CASCADE,
    job_id      TEXT NOT NULL REFERENCES render_jobs (id) ON DELETE CASCADE,
    tenant_id   TEXT NOT NULL,
    store_id    TEXT NOT NULL,
    PRIMARY KEY (revision_id, job_id)
);

CREATE INDEX idx_revision_renders_job ON revision_renders (job_id);

-- When each workspace last had a job taken, so that they take turns.
CREATE TABLE render_turns (
    tenant_id     TEXT PRIMARY KEY,
    last_taken_at TIMESTAMPTZ NOT NULL
);

-- +goose Down
DROP TABLE render_turns;
DROP TABLE revision_renders;
DROP TABLE render_jobs;
DROP TABLE design_placements;
DROP TABLE design_revisions;
DROP TABLE designs;
DROP TABLE mockup_template_colors;
DROP TABLE mockup_template_sides;
DROP TABLE mockup_templates;
