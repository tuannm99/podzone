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
	TemplateID     string  `db:"template_id"`
	Name           string  `db:"name"`
	Position       int     `db:"position"`
	ImageWidth     int     `db:"image_width"`
	ImageHeight    int     `db:"image_height"`
	PrintCorners   []byte  `db:"print_corners"`
	PrintWidthMM   float64 `db:"print_width_mm"`
	PrintHeightMM  float64 `db:"print_height_mm"`
	Layers         []byte  `db:"layers"`
	DisplacementPx float64 `db:"displacement_px"`
	Scenes         []byte  `db:"scenes"`
}

type templateColorRow struct {
	TemplateID string `db:"template_id"`
	Name       string `db:"name"`
	Position   int    `db:"position"`
	Hex        string `db:"hex"`
	Bases      []byte `db:"bases"`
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
	for position, side := range template.Sides {
		corners, err := toJSON(side.PrintCorners)
		if err != nil {
			return err
		}
		layers, err := toJSON(side.Layers)
		if err != nil {
			return err
		}
		scenes, err := toJSON(append([]domain.Scene{}, side.Scenes...))
		if err != nil {
			return err
		}
		if _, err := execBuilder(ctx, tx, psql.Insert("mockup_template_sides").
			Columns(
				"template_id", "name", "position", "image_width", "image_height", "print_corners",
				"print_width_mm", "print_height_mm", "layers", "displacement_px", "scenes",
			).
			Values(
				template.ID, side.Name, position, side.ImageWidth, side.ImageHeight, corners,
				side.PrintWidthMM, side.PrintHeightMM, layers, side.DisplacementPx, scenes,
			)); err != nil {
			return err
		}
	}
	for position, color := range template.Colors {
		bases, err := toJSON(color.Bases)
		if err != nil {
			return err
		}
		if _, err := execBuilder(ctx, tx, psql.Insert("mockup_template_colors").
			Columns("template_id", "name", "position", "hex", "bases").
			Values(template.ID, color.Name, position, color.Hex, bases)); err != nil {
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

	var sides []templateSideRow
	if err := selectBuilder(ctx, r.db, &sides, psql.Select("*").From("mockup_template_sides").
		Where(sq.Eq{"template_id": ids}).OrderBy("position")); err != nil {
		return nil, err
	}
	for _, row := range sides {
		side := domain.TemplateSide{
			Name: row.Name, ImageWidth: row.ImageWidth, ImageHeight: row.ImageHeight,
			PrintWidthMM: row.PrintWidthMM, PrintHeightMM: row.PrintHeightMM, DisplacementPx: row.DisplacementPx,
		}
		if err := json.Unmarshal(row.PrintCorners, &side.PrintCorners); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(row.Layers, &side.Layers); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(row.Scenes, &side.Scenes); err != nil {
			return nil, err
		}
		template := byID[row.TemplateID]
		template.Sides = append(template.Sides, side)
	}

	var colors []templateColorRow
	if err := selectBuilder(ctx, r.db, &colors, psql.Select("*").From("mockup_template_colors").
		Where(sq.Eq{"template_id": ids}).OrderBy("position")); err != nil {
		return nil, err
	}
	for _, row := range colors {
		color := domain.TemplateColor{Name: row.Name, Hex: row.Hex}
		if err := json.Unmarshal(row.Bases, &color.Bases); err != nil {
			return nil, err
		}
		template := byID[row.TemplateID]
		template.Colors = append(template.Colors, color)
	}
	return templates, nil
}
