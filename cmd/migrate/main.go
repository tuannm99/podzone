// Command migrate creates the databases of the services when they are missing and brings their tables
// up to date. Run it once before a deployment. The databases of workspaces are not here: Backoffice
// migrates each one when it opens it.
package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/joho/godotenv"

	auth "github.com/tuannm99/podzone/internal/auth/migrations"
	design "github.com/tuannm99/podzone/internal/design/migrations"
	iam "github.com/tuannm99/podzone/internal/iam/migrations"
	mockup "github.com/tuannm99/podzone/internal/mockup/migrations"
	partner "github.com/tuannm99/podzone/internal/partner/migrations"
	"github.com/tuannm99/podzone/pkg/pdconfig"
	"github.com/tuannm99/podzone/pkg/pdsql"
)

const timeout = 5 * time.Minute

var databases = []struct {
	name  string
	apply func(ctx context.Context, db *sql.DB, dialect string) error
}{
	{"auth", auth.Apply},
	{"iam", iam.Apply},
	{"partner", partner.Apply},
	{"mockup", mockup.Apply},
	{"design", design.Apply},
}

func main() {
	_ = godotenv.Load()
	if err := run(context.Background()); err != nil {
		fmt.Fprintln(os.Stderr, "migrate:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	k, err := pdconfig.NewAppConfig()
	if err != nil {
		return err
	}
	for _, database := range databases {
		cfg, err := pdsql.GetConfigFromKoanf(database.name, k)
		if err != nil {
			return err
		}
		if cfg.URI == "" {
			return fmt.Errorf("missing config: sql.%s.uri", database.name)
		}
		db, err := pdsql.NewDbFromConfig(cfg)
		if err != nil {
			return fmt.Errorf("open %s: %w", database.name, err)
		}
		if err := errors.Join(database.apply(ctx, db.DB, "postgres"), db.Close()); err != nil {
			return fmt.Errorf("migrate %s: %w", database.name, err)
		}
		fmt.Println(database.name, "is up to date")
	}
	return nil
}
