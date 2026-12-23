-- +goose Up
-- More photos of the side, each with corners, layers and photos of its own.
ALTER TABLE mockup_template_sides ADD COLUMN scenes JSONB NOT NULL DEFAULT '[]';
-- Empty for the photo of the side itself.
ALTER TABLE render_jobs ADD COLUMN scene TEXT NOT NULL DEFAULT '';

-- +goose Down
DELETE FROM render_jobs WHERE scene <> '';
ALTER TABLE render_jobs DROP COLUMN scene;
ALTER TABLE mockup_template_sides DROP COLUMN scenes;
