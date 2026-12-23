package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	sq "github.com/Masterminds/squirrel"
	"github.com/jmoiron/sqlx"

	"github.com/tuannm99/podzone/internal/mockup/domain"
)

type templateRow struct {
	ID          string    `db:"id"`
	Key         string    `db:"key"`
	Version     int       `db:"version"`
	ContentHash string    `db:"content_hash"`
	Name        string    `db:"name"`
	ProductType string    `db:"product_type"`
	Source      string    `db:"source"`
	License     string    `db:"license"`
	CreatedAt   time.Time `db:"created_at"`
}

type templateSideRow struct {
	TemplateID    string  `db:"template_id"`
	Name          string  `db:"name"`
	Position      int     `db:"position"`
	PrintWidthMM  float64 `db:"print_width_mm"`
	PrintHeightMM float64 `db:"print_height_mm"`
	MainView      string  `db:"main_view"`
	Overlaps      []byte  `db:"overlapping_sides"`
}

type templateViewRow struct {
	TemplateID  string `db:"template_id"`
	Name        string `db:"name"`
	Position    int    `db:"position"`
	Kind        string `db:"kind"`
	ImageWidth  int    `db:"image_width"`
	ImageHeight int    `db:"image_height"`
	Layers      []byte `db:"layers"`
	Bases       []byte `db:"bases"`
}

type viewSurfaceRow struct {
	TemplateID      string  `db:"template_id"`
	View            string  `db:"view"`
	Side            string  `db:"side"`
	Position        int     `db:"position"`
	PrintCorners    []byte  `db:"print_corners"`
	MaskKey         string  `db:"mask_key"`
	DisplacementKey string  `db:"displacement_key"`
	DisplacementPx  float64 `db:"displacement_px"`
}

type templateColorRow struct {
	TemplateID string `db:"template_id"`
	Name       string `db:"name"`
	Position   int    `db:"position"`
	Hex        string `db:"hex"`
}

func (r *Repository) SaveTemplate(
	ctx context.Context,
	template domain.Template,
) (*domain.Template, bool, error) {
	created := false
	err := r.inTx(ctx, func(tx *sqlx.Tx) error {
		if _, err := tx.ExecContext(
			ctx, `SELECT pg_advisory_xact_lock(hashtextextended('mockup-template:' || $1, 0))`, template.Key,
		); err != nil {
			return err
		}
		var latest templateRow
		err := tx.GetContext(ctx, &latest,
			`SELECT * FROM mockup_templates WHERE key = $1 ORDER BY version DESC LIMIT 1`, template.Key)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if err == nil && latest.ContentHash == template.ContentHash {
			template.ID = latest.ID
			return nil
		}
		template.Version = latest.Version + 1
		created = true
		return insertTemplate(ctx, tx, template)
	})
	if err != nil {
		return nil, false, err
	}
	saved, err := r.GetTemplate(ctx, template.ID)
	return saved, created, err
}

func insertTemplate(ctx context.Context, tx *sqlx.Tx, template domain.Template) error {
	if _, err := execBuilder(ctx, tx, psql.Insert("mockup_templates").
		Columns("id", "key", "version", "content_hash", "name", "product_type", "source", "license").
		Values(
			template.ID, template.Key, template.Version, template.ContentHash,
			template.Name, template.ProductType, template.Source, template.License,
		)); err != nil {
		return err
	}
	sides := psql.Insert("mockup_template_sides").Columns(
		"template_id", "name", "position", "print_width_mm", "print_height_mm", "main_view", "overlapping_sides",
	)
	for position, side := range template.Sides {
		overlaps, err := toJSON(append([]string{}, side.Overlaps...))
		if err != nil {
			return err
		}
		sides = sides.Values(
			template.ID, side.Name, position, side.PrintWidthMM, side.PrintHeightMM, side.View, overlaps,
		)
	}
	views := psql.Insert("mockup_template_views").
		Columns("template_id", "name", "position", "kind", "image_width", "image_height", "layers", "bases")
	surfaces := psql.Insert("mockup_view_surfaces").Columns(
		"template_id", "view", "side", "position", "print_corners", "mask_key", "displacement_key", "displacement_px",
	)
	for position, view := range template.Views {
		layers, err := toJSON(view.Layers)
		if err != nil {
			return err
		}
		bases, err := toJSON(view.Bases)
		if err != nil {
			return err
		}
		views = views.Values(
			template.ID, view.Name, position, view.Kind, view.ImageWidth, view.ImageHeight, layers, bases,
		)
		for position, surface := range view.Surfaces {
			corners, err := toJSON(surface.PrintCorners)
			if err != nil {
				return err
			}
			surfaces = surfaces.Values(
				template.ID, view.Name, surface.Side, position, corners, surface.Mask, surface.Displacement,
				surface.DisplacementPx,
			)
		}
	}
	colors := psql.Insert("mockup_template_colors").Columns("template_id", "name", "position", "hex")
	for position, color := range template.Colors {
		colors = colors.Values(template.ID, color.Name, position, color.Hex)
	}
	for _, insert := range []sq.InsertBuilder{views, sides, surfaces, colors} {
		if _, err := execBuilder(ctx, tx, insert); err != nil {
			return err
		}
	}
	return nil
}

func (r *Repository) ListLatestTemplates(ctx context.Context) ([]domain.Template, error) {
	var rows []templateRow
	if err := r.db.SelectContext(ctx, &rows, `
		SELECT * FROM (
			SELECT DISTINCT ON (key) * FROM mockup_templates ORDER BY key, version DESC
		) latest ORDER BY name, key`); err != nil {
		return nil, err
	}
	return r.withParts(ctx, rows)
}

func (r *Repository) GetTemplate(ctx context.Context, id string) (*domain.Template, error) {
	var row templateRow
	if err := r.db.GetContext(ctx, &row, `SELECT * FROM mockup_templates WHERE id = $1`, id); err != nil {
		return nil, notFound(err)
	}
	templates, err := r.withParts(ctx, []templateRow{row})
	if err != nil {
		return nil, err
	}
	return &templates[0], nil
}

func (r *Repository) withParts(ctx context.Context, rows []templateRow) ([]domain.Template, error) {
	templates := make([]domain.Template, len(rows))
	byID := make(map[string]*domain.Template, len(rows))
	ids := make([]string, len(rows))
	for index, row := range rows {
		templates[index] = domain.Template{
			ID: row.ID, Key: row.Key, Version: row.Version, ContentHash: row.ContentHash, Name: row.Name,
			ProductType: row.ProductType, Source: row.Source, License: row.License, CreatedAt: row.CreatedAt,
		}
		byID[row.ID] = &templates[index]
		ids[index] = row.ID
	}

	parts := func(rows any, table string) error {
		return selectBuilder(ctx, r.db, rows, psql.Select("*").From(table).
			Where(sq.Eq{"template_id": ids}).OrderBy("position"))
	}
	var sides []templateSideRow
	if err := parts(&sides, "mockup_template_sides"); err != nil {
		return nil, err
	}
	for _, row := range sides {
		side := domain.TemplateSide{
			Name: row.Name, PrintWidthMM: row.PrintWidthMM, PrintHeightMM: row.PrintHeightMM, View: row.MainView,
		}
		if err := json.Unmarshal(row.Overlaps, &side.Overlaps); err != nil {
			return nil, err
		}
		template := byID[row.TemplateID]
		template.Sides = append(template.Sides, side)
	}

	var surfaceRows []viewSurfaceRow
	if err := parts(&surfaceRows, "mockup_view_surfaces"); err != nil {
		return nil, err
	}
	surfaces := map[[2]string][]domain.Surface{}
	for _, row := range surfaceRows {
		surface := domain.Surface{
			Side: row.Side, Mask: row.MaskKey, Displacement: row.DisplacementKey, DisplacementPx: row.DisplacementPx,
		}
		if err := json.Unmarshal(row.PrintCorners, &surface.PrintCorners); err != nil {
			return nil, err
		}
		view := [2]string{row.TemplateID, row.View}
		surfaces[view] = append(surfaces[view], surface)
	}
	var views []templateViewRow
	if err := parts(&views, "mockup_template_views"); err != nil {
		return nil, err
	}
	for _, row := range views {
		view := domain.TemplateView{
			Name: row.Name, Kind: row.Kind, ImageWidth: row.ImageWidth, ImageHeight: row.ImageHeight,
			Surfaces: surfaces[[2]string{row.TemplateID, row.Name}],
		}
		if err := json.Unmarshal(row.Layers, &view.Layers); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(row.Bases, &view.Bases); err != nil {
			return nil, err
		}
		template := byID[row.TemplateID]
		template.Views = append(template.Views, view)
	}

	var colors []templateColorRow
	if err := parts(&colors, "mockup_template_colors"); err != nil {
		return nil, err
	}
	for _, row := range colors {
		template := byID[row.TemplateID]
		template.Colors = append(template.Colors, domain.TemplateColor{Name: row.Name, Hex: row.Hex})
	}
	return templates, nil
}
