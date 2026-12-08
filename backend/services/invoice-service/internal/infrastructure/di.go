package infrastructure

import (
	pkgconfig "github.com/Will413028/hawkr/go-pkg/config"
	pkgserver "github.com/Will413028/hawkr/go-pkg/server"
	"github.com/Will413028/hawkr/invoice-service/internal/config"
	"go.uber.org/fx"
)

var Module = fx.Module("infrastructure",
	fx.Provide(func(cfg *config.Config) pkgserver.ServerConfig {
		return pkgserver.ServerConfig{
			ServerConfig: pkgconfig.ServerConfig{
				GRPCPort: cfg.Server.GRPCPort,
				HTTPPort: cfg.Server.HTTPPort,
			},
			Env: cfg.Env,
		}
	}),
	fx.Provide(fx.Annotate(
		func() string { return "invoice-service" },
		fx.ResultTags(`name:"service_name"`),
	)),
	fx.Provide(pkgserver.NewGRPCServer),
	fx.Invoke(pkgserver.NewInternalHTTPServer),
	fx.Invoke(NewFileHTTPServer),
)
