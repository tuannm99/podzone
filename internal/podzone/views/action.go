package views

import (
	"context"

	"github.com/metap-org/metap/pkg/action"

	"github.com/tuannm99/podzone/internal/podzone/entities"
)

// Service answers how often products were seen.
type Service struct {
	Databases Databases
}

// Register adds the action. deps.Records must check permissions.
func (s *Service) Register(registry *action.Registry, deps action.Deps) error {
	return action.OnRecord(entities.Products, entities.ActionViews, s.views).Register(registry, deps)
}

// output counts days in UTC, and today is one of them.
type output struct {
	Today int64 `json:"today"`
	Week  int64 `json:"week"`
	Month int64 `json:"month"`
}

// views reads no record: metap found the product for the caller, or refused.
func (s *Service) views(ctx context.Context, a *action.Ctx, _, _ struct{}) (output, error) {
	var out output
	pool, err := s.Databases.PoolFor(ctx, a.Tenant)
	if err != nil {
		return out, err
	}
	err = pool.QueryRow(ctx, `
		WITH now AS (SELECT (now() AT TIME ZONE 'UTC')::date AS today)
		SELECT coalesce(sum(count) FILTER (WHERE day = today), 0), coalesce(sum(count) FILTER (WHERE day > today - 7), 0),
			coalesce(sum(count), 0)
		FROM pod.product_views, now WHERE product_id = $1 AND day > today - 30`, a.ID).
		Scan(&out.Today, &out.Week, &out.Month)
	return out, err
}
