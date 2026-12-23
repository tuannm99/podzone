-- +goose Up
-- A photo may show several sides, and only a part of one (PZEP-0028). So a side is only the
-- place of a print now, and photos have tables of their own.
CREATE TABLE mockup_template_views (
    template_id  TEXT NOT NULL REFERENCES mockup_templates (id) ON DELETE CASCADE,
    name         TEXT NOT NULL,
    position     INTEGER NOT NULL,
    kind         TEXT NOT NULL CHECK (kind IN ('angle', 'detail', 'scene')),
    image_width  INTEGER NOT NULL,
    image_height INTEGER NOT NULL,
    -- Keys of the photo, of the product in it, which a color tints, and of its shading.
    layers       JSONB NOT NULL,
    -- Keys of photos in a color of their own, by the name of the color.
    bases        JSONB NOT NULL,
    PRIMARY KEY (template_id, name)
);

CREATE TABLE mockup_view_surfaces (
    template_id      TEXT NOT NULL,
    view             TEXT NOT NULL,
    side             TEXT NOT NULL,
    position         INTEGER NOT NULL,
    -- Outside the photo when it shows only a part of the side.
    print_corners    JSONB NOT NULL,
    mask_key         TEXT NOT NULL,
    displacement_key TEXT NOT NULL,
    displacement_px  DOUBLE PRECISION NOT NULL,
    PRIMARY KEY (template_id, view, side),
    FOREIGN KEY (template_id, view) REFERENCES mockup_template_views (template_id, name) ON DELETE CASCADE,
    FOREIGN KEY (template_id, side) REFERENCES mockup_template_sides (template_id, name) ON DELETE CASCADE
);

-- The photo of a side gets the name of the side, and a scene that name and its own.
INSERT INTO mockup_template_views
SELECT sides.template_id, sides.name, sides.position, 'angle', sides.image_width, sides.image_height,
    sides.layers - 'displacement',
    COALESCE((
        SELECT jsonb_object_agg(colors.name, colors.bases -> sides.name)
        FROM mockup_template_colors colors
        WHERE colors.template_id = sides.template_id AND colors.bases ? sides.name
    ), '{}')
FROM mockup_template_sides sides;

INSERT INTO mockup_template_views
SELECT sides.template_id, sides.name || '-' || (scene.value ->> 'name'),
    1000 * (sides.position + 1) + scene.ordinality, 'scene', sides.image_width, sides.image_height,
    (scene.value -> 'layers') - 'displacement', scene.value -> 'bases'
FROM mockup_template_sides sides, jsonb_array_elements(sides.scenes) WITH ORDINALITY scene;

INSERT INTO mockup_view_surfaces
SELECT template_id, name, name, 0, print_corners, layers ->> 'mask', layers ->> 'displacement', displacement_px
FROM mockup_template_sides;

INSERT INTO mockup_view_surfaces
SELECT sides.template_id, sides.name || '-' || (scene ->> 'name'), sides.name, 0, scene -> 'printCorners',
    scene -> 'layers' ->> 'mask', scene -> 'layers' ->> 'displacement', (scene ->> 'displacementPx')::DOUBLE PRECISION
FROM mockup_template_sides sides, jsonb_array_elements(sides.scenes) scene;

ALTER TABLE mockup_template_sides
    -- The photo of the editor. It is made for every print on this side.
    ADD COLUMN main_view TEXT NOT NULL DEFAULT '',
    -- Names of sides that cannot have a print at the same time.
    ADD COLUMN overlapping_sides JSONB NOT NULL DEFAULT '[]',
    DROP COLUMN image_width,
    DROP COLUMN image_height,
    DROP COLUMN print_corners,
    DROP COLUMN layers,
    DROP COLUMN displacement_px,
    DROP COLUMN scenes;
UPDATE mockup_template_sides SET main_view = name;
ALTER TABLE mockup_template_sides
    ALTER COLUMN main_view DROP DEFAULT,
    ADD FOREIGN KEY (template_id, main_view) REFERENCES mockup_template_views (template_id, name);
ALTER TABLE mockup_template_colors DROP COLUMN bases;

-- A mockup has a view, and a print file has a side.
ALTER TABLE render_jobs ADD COLUMN view TEXT NOT NULL DEFAULT '';
UPDATE render_jobs SET view = side || CASE scene WHEN '' THEN '' ELSE '-' || scene END, side = ''
WHERE kind = 'mockup';
ALTER TABLE render_jobs DROP COLUMN scene;

-- +goose Down
-- Views that show another side than their name says cannot be kept, nor can their images.
ALTER TABLE render_jobs ADD COLUMN scene TEXT NOT NULL DEFAULT '';
UPDATE render_jobs jobs SET side = placements.side, scene = ltrim(substr(jobs.view, length(placements.side) + 1), '-')
FROM design_placements placements
WHERE jobs.kind = 'mockup' AND placements.revision_id = jobs.revision_id
    AND (jobs.view = placements.side OR starts_with(jobs.view, placements.side || '-'));
DELETE FROM render_jobs WHERE side = '';
ALTER TABLE render_jobs DROP COLUMN view;

ALTER TABLE mockup_template_colors ADD COLUMN bases JSONB NOT NULL DEFAULT '{}';
UPDATE mockup_template_colors colors SET bases = COALESCE((
    SELECT jsonb_object_agg(sides.name, views.bases -> colors.name)
    FROM mockup_template_sides sides
    JOIN mockup_template_views views ON views.template_id = sides.template_id AND views.name = sides.main_view
    WHERE sides.template_id = colors.template_id AND views.bases ? colors.name
), '{}');

ALTER TABLE mockup_template_sides
    ADD COLUMN image_width     INTEGER,
    ADD COLUMN image_height    INTEGER,
    ADD COLUMN print_corners   JSONB,
    ADD COLUMN layers          JSONB,
    ADD COLUMN displacement_px DOUBLE PRECISION,
    ADD COLUMN scenes          JSONB NOT NULL DEFAULT '[]';
UPDATE mockup_template_sides sides SET
    image_width     = views.image_width,
    image_height    = views.image_height,
    print_corners   = surfaces.print_corners,
    layers          = views.layers || jsonb_build_object('displacement', surfaces.displacement_key),
    displacement_px = surfaces.displacement_px
FROM mockup_template_views views, mockup_view_surfaces surfaces
WHERE views.template_id = sides.template_id AND views.name = sides.main_view
    AND surfaces.template_id = sides.template_id AND surfaces.view = views.name AND surfaces.side = sides.name;
UPDATE mockup_template_sides sides SET scenes = COALESCE((
    SELECT jsonb_agg(jsonb_build_object(
        'name', substr(views.name, length(sides.name) + 2),
        'printCorners', surfaces.print_corners,
        'layers', views.layers || jsonb_build_object('displacement', surfaces.displacement_key),
        'displacementPx', surfaces.displacement_px,
        'bases', views.bases
    ) ORDER BY views.position)
    FROM mockup_template_views views
    JOIN mockup_view_surfaces surfaces ON surfaces.template_id = views.template_id AND surfaces.view = views.name
    WHERE views.template_id = sides.template_id AND surfaces.side = sides.name AND views.kind = 'scene'
        AND starts_with(views.name, sides.name || '-')
), '[]');
ALTER TABLE mockup_template_sides
    ALTER COLUMN image_width SET NOT NULL,
    ALTER COLUMN image_height SET NOT NULL,
    ALTER COLUMN print_corners SET NOT NULL,
    ALTER COLUMN layers SET NOT NULL,
    ALTER COLUMN displacement_px SET NOT NULL,
    DROP COLUMN main_view,
    DROP COLUMN overlapping_sides;
DROP TABLE mockup_view_surfaces;
DROP TABLE mockup_template_views;
