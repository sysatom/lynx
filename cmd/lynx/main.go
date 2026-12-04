// Command lynx is the Lynx event hub server.
package main

import (
	"context"
	"os"
	"sync/atomic"

	"github.com/rs/zerolog"
	"github.com/spf13/cobra"
	"github.com/sysatom/lynx/internal/server"
	"github.com/sysatom/lynx/pkg/config"
	"github.com/sysatom/lynx/pkg/flog"
	"github.com/sysatom/lynx/version"
	_ "go.uber.org/automaxprocs"
	"go.uber.org/fx"
)

// configPath keeps the --config flag distinct from other strings in the fx graph.
type configPath string

func main() {
	if err := newRootCmd().Execute(); err != nil {
		os.Exit(1)
	}
}

func newRootCmd() *cobra.Command {
	var cfgPath string
	root := &cobra.Command{
		Use:     "lynx",
		Short:   "Lynx event hub for homelab and LAN",
		Version: version.Buildtags,
		Args:    cobra.NoArgs,
		RunE: func(_ *cobra.Command, _ []string) error {
			return runServe(cfgPath)
		},
	}
	root.PersistentFlags().StringVar(&cfgPath, "config", "lynx.yaml", "path to lynx.yaml")
	root.AddCommand(&cobra.Command{
		Use:   "reset-auth",
		Short: "Print break-glass instructions for resetting panel auth",
		Args:  cobra.NoArgs,
		Run: func(_ *cobra.Command, _ []string) {
			resetAuth()
		},
	})
	return root
}

func runServe(cfgPath string) error {
	app := fx.New(
		fx.WithLogger(flog.NewFxLogger),
		fx.Supply(configPath(cfgPath)),
		fx.Provide(
			loadConfig,
			server.New,
		),
		server.FlogModule,
		fx.Invoke(serve),
	)
	if err := app.Err(); err != nil {
		return err
	}
	app.Run()
	return nil
}

func loadConfig(path configPath) (config.Config, error) {
	return config.Load(string(path))
}

// serve wires the HTTP lifecycle. The logger parameter is the flog module's
// logger; depending on it guarantees flog.Init ran before this invoke.
func serve(lc fx.Lifecycle, app *server.App, shutdowner fx.Shutdowner, cfg config.Config, logger zerolog.Logger) {
	var stopping atomic.Bool
	lc.Append(fx.Hook{
		OnStart: func(context.Context) error {
			if _, err := cfg.Security.MasterKey(); err != nil {
				logger.Warn().Err(err).Msg("master key unavailable (required for setup/TOTP)")
			}
			go func() {
				if err := app.Listen(); err != nil && !stopping.Load() {
					logger.Error().Err(err).Msg("listen")
					if err := shutdowner.Shutdown(fx.ExitCode(1)); err != nil {
						logger.Error().Err(err).Msg("shutdown")
					}
				}
			}()
			return nil
		},
		OnStop: func(ctx context.Context) error {
			stopping.Store(true)
			app.Shutdown(ctx)
			return nil
		},
	})
}

func resetAuth() {
	// No config file is loaded for this subcommand; LYNX_LOG_LEVEL is the
	// exporter-style env knob shared with cmd/exporter/docker.
	flog.Init(flog.Config{Level: os.Getenv("LYNX_LOG_LEVEL")})
	flog.Info("Break-glass: stop lynx, then run SQL to clear users/sessions, or delete the users row and re-run /app/setup.")
	flog.Info("Example: DELETE FROM sessions; DELETE FROM users;")
	flog.Info("Keep LYNX_MASTER_KEY stable if you need to decrypt existing secrets; rotate TOTP on next setup.")
}
