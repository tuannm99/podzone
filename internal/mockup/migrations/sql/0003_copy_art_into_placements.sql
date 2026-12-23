-- +goose Up
-- Designs belong to the Design service now (ADR-0010). A placement keeps what it needs of its
-- design. design_id only says where the art came from.
ALTER TABLE design_placements
    DROP CONSTRAINT design_placements_design_id_fkey,
    ADD COLUMN art_name           TEXT NOT NULL DEFAULT '',
    ADD COLUMN art_key            TEXT NOT NULL DEFAULT '',
    ADD COLUMN art_preview_key    TEXT NOT NULL DEFAULT '',
    ADD COLUMN art_sha256         TEXT NOT NULL DEFAULT '',
    ADD COLUMN art_width          INTEGER NOT NULL DEFAULT 0,
    ADD COLUMN art_height         INTEGER NOT NULL DEFAULT 0,
    ADD COLUMN art_preview_width  INTEGER NOT NULL DEFAULT 0,
    ADD COLUMN art_preview_height INTEGER NOT NULL DEFAULT 0;

UPDATE design_placements placements SET
    art_name           = designs.name,
    art_key            = designs.image_key,
    art_preview_key    = designs.preview_key,
    art_sha256         = designs.sha256,
    art_width          = designs.width,
    art_height         = designs.height,
    art_preview_width  = designs.preview_width,
    art_preview_height = designs.preview_height
FROM designs WHERE designs.id = placements.design_id;

ALTER TABLE design_placements
    ADD CONSTRAINT design_placements_art_check
        CHECK (art_key <> '' AND art_preview_key <> '' AND art_width > 0 AND art_height > 0);

-- Uploads that were being checked start again in the Design service.
DELETE FROM render_jobs WHERE kind = 'check';
ALTER TABLE render_jobs
    DROP CONSTRAINT render_jobs_kind_check,
    ADD CONSTRAINT render_jobs_kind_check CHECK (kind IN ('mockup', 'print')),
    DROP COLUMN design_id;

-- `designs` stays until `design-admin move-designs` has read it. A later migration drops it.

-- +goose Down
-- Revisions that were made after the change have a design_id that `designs` does not know.
ALTER TABLE render_jobs
    ADD COLUMN design_id TEXT NOT NULL DEFAULT '',
    DROP CONSTRAINT render_jobs_kind_check,
    ADD CONSTRAINT render_jobs_kind_check CHECK (kind IN ('check', 'mockup', 'print'));
UPDATE render_jobs jobs SET design_id = placements.design_id
FROM design_placements placements
WHERE placements.revision_id = jobs.revision_id AND placements.side = jobs.side;
ALTER TABLE design_placements
    DROP CONSTRAINT design_placements_art_check,
    DROP COLUMN art_name,
    DROP COLUMN art_key,
    DROP COLUMN art_preview_key,
    DROP COLUMN art_sha256,
    DROP COLUMN art_width,
    DROP COLUMN art_height,
    DROP COLUMN art_preview_width,
    DROP COLUMN art_preview_height;
