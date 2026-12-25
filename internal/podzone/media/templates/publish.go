// Package templates hands the blank products that podzone had in its own database to the program catalog. See
// PZEP-0064. It can go, with pod.mockup_templates, once every environment has run it.
package templates

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/metap-org/metap/pkg/storage"

	"github.com/tuannm99/podzone/internal/catalog/blanks"
	"github.com/tuannm99/podzone/internal/podzone/domain/design"
)

// Publish puts every version where catalog has its own, as designs use them. What catalog has already stays.
func Publish(ctx context.Context, pool *pgxpool.Pool, files storage.ObjectStore) error {
	rows, err := pool.Query(ctx, `SELECT content, source FROM pod.mockup_templates ORDER BY version DESC`)
	if err != nil {
		return err
	}
	type stored struct {
		Content design.Template
		Source  string
	}
	all, err := pgx.CollectRows(rows, pgx.RowToStructByPos[stored])
	if err != nil {
		return err
	}
	latest, err := blanks.FromFolders.Read(ctx, files)
	if err != nil {
		return err
	}
	known := len(latest)
	for _, one := range all {
		if err := blanks.Publish(ctx, files, one.Content, one.Source); err != nil {
			return err
		}
		if _, ok := latest[one.Content.Key]; !ok {
			latest[one.Content.Key] = one.Content.ID
		}
	}
	if len(latest) == known {
		return nil
	}
	return blanks.FromFolders.Write(ctx, files, latest)
}
