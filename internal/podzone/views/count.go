// Package views counts how often buyers open a product. The storefront puts each view into Kafka, and this package
// takes them into the database of the workspace.
package views

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/tuannm99/podzone/internal/stream"
)

// Databases finds the database of a workspace. tenancy.Router is one.
type Databases interface {
	PoolFor(ctx context.Context, workspace uuid.UUID) (*pgxpool.Pool, error)
}

// place is a partition of a topic.
type place struct {
	topicID   string
	partition int32
}

// seen is a view with its offset.
type seen struct {
	stream.View
	offset int64
}

// errUnknown is a commit without an answer: the views may be counted or not. Counting them again finds out.
var errUnknown = errors.New("the database did not say whether it counted")

// count adds views of one workspace, from one partition and in the order of their offsets. What was counted before
// changes nothing.
func count(ctx context.Context, pool *pgxpool.Pool, from place, views []seen) error {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(context.WithoutCancel(ctx)) //nolint:errcheck // After a commit it does nothing.
	var next int64
	if err := tx.QueryRow(ctx, `
		INSERT INTO pod.view_offsets (topic_id, partition, next) VALUES ($1, $2, 0)
		ON CONFLICT (topic_id, partition) DO UPDATE SET next = view_offsets.next RETURNING next`,
		from.topicID, from.partition).Scan(&next); err != nil {
		return err
	}
	type key struct {
		product uuid.UUID
		day     time.Time
	}
	counts := map[key]int64{}
	for _, view := range views {
		if view.offset >= next {
			counts[key{view.Product, view.At.UTC().Truncate(24 * time.Hour)}]++
			next = view.offset + 1
		}
	}
	if len(counts) == 0 {
		return nil
	}
	// In one order, so that two readers cannot wait for each other.
	keys := make([]key, 0, len(counts))
	for one := range counts {
		keys = append(keys, one)
	}
	slices.SortFunc(keys, func(a, b key) int {
		if order := slices.Compare(a.product[:], b.product[:]); order != 0 {
			return order
		}
		return a.day.Compare(b.day)
	})
	batch := &pgx.Batch{}
	for _, one := range keys {
		// A product that is gone has nothing to count.
		batch.Queue(`
			INSERT INTO pod.product_views (product_id, day, count)
			SELECT id, $2, $3 FROM pod.pod_products WHERE id = $1 AND NOT deleted
			ON CONFLICT (product_id, day) DO UPDATE SET count = product_views.count + excluded.count`,
			one.product, one.day, counts[one])
	}
	// Nobody reads more than 30 days. This needs no job for each workspace, and a product that nobody opens stops growing.
	products := make([]uuid.UUID, 0, len(keys))
	for _, one := range keys {
		products = append(products, one.product)
	}
	batch.Queue(`
		DELETE FROM pod.product_views
		WHERE product_id = ANY($1) AND day < (now() AT TIME ZONE 'UTC')::date - 30`, slices.Compact(products))
	batch.Queue(`UPDATE pod.view_offsets SET next = $3 WHERE topic_id = $1 AND partition = $2`,
		from.topicID, from.partition, next)
	if err := tx.SendBatch(ctx, batch).Close(); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return errors.Join(errUnknown, err)
	}
	return nil
}
