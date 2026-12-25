package main

import (
	"context"
	"errors"
	"fmt"
	"os"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/metap-org/metap/pkg/app"
	"github.com/metap-org/metap/pkg/tenancy"

	"github.com/tuannm99/podzone/internal/podzone/history"
)

var errHistory = errors.New("use history check <workspace>, or history restore <workspace> <month, such as 2026-01>")

// oldHistory is `podzone history ...`, for the history that is only in the storage.
func oldHistory(ctx context.Context, args []string) error {
	if len(args) < 2 {
		return errHistory
	}
	workspace, err := uuid.Parse(args[1])
	if err != nil {
		return err
	}
	var options app.Options
	if err := useWorkspaces(ctx, &options); err != nil {
		return err
	}
	pool, err := pgxpool.New(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		return err
	}
	defer pool.Close()
	databases, err := options.TenantSecrets(nil)
	if err != nil {
		return err
	}
	store, err := openStorage(ctx)
	if err != nil {
		return err
	}
	service := &history.Service{Databases: tenancy.NewRouterForRegistry(pool, options.Registry, databases), Files: store}
	switch {
	case args[0] == "check" && len(args) == 2:
		entries, err := service.Check(ctx, workspace)
		if err != nil {
			return fmt.Errorf("after %d good entries: %w", entries, err)
		}
		fmt.Printf("%d entries are in the storage, and nobody changed them.\n", entries)
	case args[0] == "restore" && len(args) == 3:
		entries, err := service.Restore(ctx, workspace, args[2])
		if err != nil {
			return err
		}
		fmt.Printf("%d entries came back for %d days.\n", entries, int(history.Back.Hours()/24))
	default:
		return errHistory
	}
	return nil
}
