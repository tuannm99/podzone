// Package tenants connects the podzone service to the workspaces of tenant-manager.
package tenants

import (
	"context"
	"errors"
	"fmt"
	"os"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/metap-org/metap/pkg/tenancy"
	"github.com/metap-org/tenant-manager/dsn"
	"github.com/metap-org/tenant-manager/provision"
)

// Registry answers which database a workspace has, from the database of tenant-manager.
//
// Two parts of it belong in other repositories and go when they are there (PZEP-0030):
//
//   - The query. The registry package of tenant-manager has it, but importing that package also
//     registers the entities of tenant-manager, so each workspace would get its tables and API.
//   - The environment variable. app.Options of metap 1.2 takes a registry but no secret store.
//     Without Vault, metap looks a connection string up in a variable named after the database.
type Registry struct {
	manager *pgxpool.Pool
	dsn     *dsn.Store
}

var (
	_ tenancy.TenantRegistry = (*Registry)(nil)
	_ tenancy.TenantLister   = (*Registry)(nil)
)

// New reads tenants from the database of tenant-manager. template is TENANT_DSN_TEMPLATE.
func New(manager *pgxpool.Pool, template string) (*Registry, error) {
	store, err := dsn.NewStore(template, nil)
	if err != nil {
		return nil, fmt.Errorf("TENANT_DSN_TEMPLATE: %w", err)
	}
	return &Registry{manager: manager, dsn: store}, nil
}

// Get implements tenancy.TenantRegistry. An unknown workspace is a deleted one: metap would serve
// a tenant without routing from the database of the service.
func (r *Registry) Get(ctx context.Context, id uuid.UUID) (*tenancy.TenantRouting, error) {
	database := provision.DatabaseName(id)
	routing := &tenancy.TenantRouting{
		Status:   tenancy.StatusDeleted,
		Strategy: tenancy.DedicatedDbStrategy(database),
	}
	var state string
	err := r.manager.QueryRow(ctx,
		`SELECT state FROM tm.tm_tenants WHERE id = $1 AND NOT deleted`, id).Scan(&state)
	if errors.Is(err, pgx.ErrNoRows) {
		return routing, nil
	}
	if err != nil {
		return nil, fmt.Errorf("reading the workspace: %w", err)
	}
	switch state {
	case "active":
		routing.Status = tenancy.StatusActive
	case "suspended":
		routing.Status = tenancy.StatusSuspended
	case "provisioning":
		routing.Status = tenancy.StatusProvisioning
	}
	if routing.Status != tenancy.StatusActive {
		return routing, nil
	}
	url, err := r.dsn.For(database)
	if err != nil {
		return nil, err
	}
	return routing, os.Setenv(database, url)
}

// List implements tenancy.TenantLister: the workspaces that have a database.
func (r *Registry) List(ctx context.Context) ([]tenancy.TenantSummary, error) {
	rows, err := r.manager.Query(ctx,
		`SELECT id, state, created_at FROM tm.tm_tenants
		 WHERE NOT deleted AND state IN ('active', 'suspended') ORDER BY created_at, id`)
	if err != nil {
		return nil, fmt.Errorf("listing the workspaces: %w", err)
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (tenancy.TenantSummary, error) {
		var state string
		out := tenancy.TenantSummary{Status: tenancy.StatusActive}
		if err := row.Scan(&out.ID, &state, &out.CreatedAt); err != nil {
			return out, err
		}
		if state == "suspended" {
			out.Status = tenancy.StatusSuspended
		}
		out.Strategy = tenancy.DedicatedDbStrategy(provision.DatabaseName(out.ID))
		return out, nil
	})
}
