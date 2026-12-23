// Command mockup-templates manages the templates of the mockup platform. It is for
// operators; see docs/03-architecture-detail-design/services/mockup/README.md.
package main

import (
	"context"
	"errors"
	"fmt"
	"os"

	"github.com/joho/godotenv"
	"go.uber.org/fx"

	"github.com/tuannm99/podzone/internal/mockup"
	"github.com/tuannm99/podzone/internal/mockup/application"
	"github.com/tuannm99/podzone/internal/mockup/infrastructure/objectstore"
	"github.com/tuannm99/podzone/internal/mockup/render"
	"github.com/tuannm99/podzone/pkg/pdconfig"
	"github.com/tuannm99/podzone/pkg/pdlog"
)

const usage = `usage:
  mockup-templates draw-samples <folder>  draw the products for development, each in a folder of its own
  mockup-templates import <folder>...     store the template of each folder
  mockup-templates create-bucket          create the storage bucket when it is missing
`

func main() {
	if err := run(context.Background(), os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "mockup-templates:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string) error {
	switch {
	case len(args) == 2 && args[0] == "draw-samples":
		_, err := application.WriteSamples(args[1], render.SampleProducts())
		return err
	case len(args) >= 2 && args[0] == "import":
		return withServices(ctx, func(importer *application.Importer, _ *objectstore.Store) error {
			for _, folder := range args[1:] {
				template, created, err := importer.Import(ctx, folder)
				if err != nil {
					return fmt.Errorf("%s: %w", folder, err)
				}
				result := "is unchanged"
				if created {
					result = "was imported"
				}
				fmt.Printf("%s version %d %s\n", template.Key, template.Version, result)
			}
			return nil
		})
	case len(args) == 1 && args[0] == "create-bucket":
		return withServices(ctx, func(_ *application.Importer, store *objectstore.Store) error {
			return store.EnsureBucket(ctx)
		})
	}
	fmt.Fprint(os.Stderr, usage)
	return errors.New("unknown command")
}

func withServices(
	ctx context.Context,
	work func(importer *application.Importer, store *objectstore.Store) error,
) error {
	_ = godotenv.Load()
	var (
		importer *application.Importer
		store    *objectstore.Store
	)
	app := fx.New(
		fx.NopLogger,
		pdconfig.Module,
		pdlog.Module,
		mockup.TemplatesModule,
		fx.Populate(&importer, &store),
	)
	if err := app.Start(ctx); err != nil {
		return err
	}
	return errors.Join(work(importer, store), app.Stop(ctx))
}
