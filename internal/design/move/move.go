// Package move brings designs from the Mockup service, which owned them before ADR-0010. It
// can go once every environment has run it and `designs` was dropped from the mockup database.
package move

import (
	"context"
	"errors"
	"fmt"

	"github.com/jmoiron/sqlx"
	"go.uber.org/fx"

	"github.com/tuannm99/podzone/internal/design/config"
	"github.com/tuannm99/podzone/pkg/pds3"
)

type Mover struct {
	from      *sqlx.DB
	to        *sqlx.DB
	fromStore *pds3.Store
	toStore   *pds3.Store
}

type Params struct {
	fx.In
	From   *sqlx.DB `name:"sql-mockup"`
	To     *sqlx.DB `name:"sql-design"`
	Store  *pds3.Store
	Config config.Config
}

func New(p Params) (*Mover, error) {
	if p.Config.MockupBucket == "" {
		return nil, errors.New("missing config: design.mockup_bucket")
	}
	return &Mover{from: p.From, to: p.To, fromStore: p.Store.In(p.Config.MockupBucket), toStore: p.Store}, nil
}

// Run copies every design that is ready and that is not here yet, so it can be repeated. The
// originals stay, because saved products use them. Uploads that were not checked are deleted.
func (m *Mover) Run(ctx context.Context) (moved int, err error) {
	var exists bool
	if err := m.from.GetContext(ctx, &exists, `SELECT to_regclass('designs') IS NOT NULL`); err != nil {
		return 0, err
	}
	if !exists {
		return 0, nil
	}
	var known []string
	if err := m.to.SelectContext(ctx, &known, `SELECT id FROM designs`); err != nil {
		return 0, err
	}
	here := make(map[string]bool, len(known))
	for _, id := range known {
		here[id] = true
	}
	var designs []map[string]any
	rows, err := m.from.QueryxContext(ctx, `
		SELECT id, tenant_id, store_id, name, status, '' AS upload_key, upload_bytes, image_key, preview_key,
			sha256, width, height, preview_width, preview_height, created_at
		FROM designs WHERE status = 'ready' ORDER BY created_at, id`)
	if err != nil {
		return 0, err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		design := map[string]any{}
		if err := rows.MapScan(design); err != nil {
			return 0, err
		}
		if id, _ := design["id"].(string); !here[id] {
			designs = append(designs, design)
		}
	}
	if err := rows.Err(); err != nil {
		return 0, err
	}
	for _, design := range designs {
		for _, column := range []string{"image_key", "preview_key"} {
			key, _ := design[column].(string)
			if err := m.toStore.Copy(ctx, m.fromStore, key, key); err != nil {
				return moved, fmt.Errorf("design %v: %w", design["id"], err)
			}
		}
		if _, err := m.to.NamedExecContext(ctx, `
			INSERT INTO designs (
				id, tenant_id, store_id, name, status, upload_key, upload_bytes, image_key, preview_key,
				sha256, width, height, preview_width, preview_height, created_at
			) VALUES (
				:id, :tenant_id, :store_id, :name, :status, :upload_key, :upload_bytes, :image_key, :preview_key,
				:sha256, :width, :height, :preview_width, :preview_height, :created_at
			) ON CONFLICT (id) DO NOTHING`, design); err != nil {
			return moved, fmt.Errorf("design %v: %w", design["id"], err)
		}
		moved++
	}
	return moved, m.removeUploads(ctx)
}

func (m *Mover) removeUploads(ctx context.Context) error {
	var keys []string
	if err := m.from.SelectContext(ctx, &keys, `SELECT upload_key FROM designs WHERE upload_key <> ''`); err != nil {
		return err
	}
	for _, key := range keys {
		if err := m.fromStore.Delete(ctx, key); err != nil {
			return err
		}
		if _, err := m.from.ExecContext(ctx, `UPDATE designs SET upload_key = '' WHERE upload_key = $1`, key); err != nil {
			return err
		}
	}
	return nil
}
