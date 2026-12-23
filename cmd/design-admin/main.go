// Command design-admin prepares the Design service. It is for operators; see
// docs/03-architecture-detail-design/services/design/README.md.
package main

import (
	"context"
	"errors"
	"fmt"
	"os"

	"github.com/joho/godotenv"
	"go.uber.org/fx"

	"github.com/tuannm99/podzone/internal/design"
	"github.com/tuannm99/podzone/internal/design/move"
	"github.com/tuannm99/podzone/pkg/pdconfig"
	"github.com/tuannm99/podzone/pkg/pdlog"
	"github.com/tuannm99/podzone/pkg/pds3"
)

const usage = `usage:
  design-admin create-bucket  create the storage bucket when it is missing
  design-admin move-designs   copy the designs that the Mockup service still has
`

func main() {
	if err := run(context.Background(), os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "design-admin:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string) error {
	if len(args) == 1 {
		switch args[0] {
		case "create-bucket":
			var store *pds3.Store
			return with(ctx, design.SetupModule, &store, func() error { return store.EnsureBucket(ctx) })
		case "move-designs":
			var mover *move.Mover
			return with(ctx, design.MoveModule, &mover, func() error {
				moved, err := mover.Run(ctx)
				fmt.Printf("%d designs were moved\n", moved)
				return err
			})
		}
	}
	fmt.Fprint(os.Stderr, usage)
	return errors.New("unknown command")
}

// with fills target from the module and does the work while its connections are open.
func with(ctx context.Context, module fx.Option, target any, work func() error) error {
	_ = godotenv.Load()
	app := fx.New(fx.NopLogger, pdconfig.Module, pdlog.Module, module, fx.Populate(target))
	if err := app.Start(ctx); err != nil {
		return err
	}
	return errors.Join(work(), app.Stop(ctx))
}
