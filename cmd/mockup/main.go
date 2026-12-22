package main

import (
	"github.com/joho/godotenv"
	"go.uber.org/fx"

	"github.com/tuannm99/podzone/internal/mockup"
	"github.com/tuannm99/podzone/pkg/pdconfig"
	"github.com/tuannm99/podzone/pkg/pdglobalmiddleware"
	"github.com/tuannm99/podzone/pkg/pdgrpc"
	"github.com/tuannm99/podzone/pkg/pdlog"
	"github.com/tuannm99/podzone/pkg/pdpprof"
)

func main() {
	newAppContainer().Run()
}

func newAppContainer() *fx.App {
	_ = godotenv.Load()

	return fx.New(
		pdconfig.Module,
		pdlog.Module,
		pdpprof.Module,
		pdglobalmiddleware.CommonGRPCModule,
		pdgrpc.Module,
		mockup.ServerModule,
	)
}
