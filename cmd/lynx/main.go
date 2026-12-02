// Command lynx is the Lynx event hub server.
package main

import (
	"context"
	"flag"
	"log"
	"os"
	"sync/atomic"

	"github.com/sysatom/lynx/internal/server"
	"github.com/sysatom/lynx/pkg/config"
	_ "go.uber.org/automaxprocs"
	"go.uber.org/fx"
)

// configPath keeps the -config flag distinct from other strings in the fx graph.
type configPath string

func main() {
	if len(os.Args) > 1 && os.Args[1] == "reset-auth" {
		resetAuth()
		return
	}
	cfgPath := flag.String("config", "lynx.yaml", "path to lynx.yaml")
	flag.Parse()

	app := fx.New(
		fx.NopLogger,
		fx.Supply(configPath(*cfgPath)),
		fx.Provide(
			loadConfig,
			server.New,
		),
		fx.Invoke(serve),
	)
	if err := app.Err(); err != nil {
		log.Fatal(err)
	}
	app.Run()
}

func loadConfig(path configPath) (config.Config, error) {
	cfg, err := config.Load(string(path))
	if err != nil {
		return config.Config{}, err
	}
	if _, err := cfg.Security.MasterKey(); err != nil {
		log.Printf("warning: %v (required for setup/TOTP)", err)
	}
	return cfg, nil
}

func serve(lc fx.Lifecycle, app *server.App, shutdowner fx.Shutdowner) {
	var stopping atomic.Bool
	lc.Append(fx.Hook{
		OnStart: func(context.Context) error {
			go func() {
				if err := app.Listen(); err != nil && !stopping.Load() {
					log.Printf("listen: %v", err)
					if err := shutdowner.Shutdown(fx.ExitCode(1)); err != nil {
						log.Printf("shutdown: %v", err)
					}
				}
			}()
			return nil
		},
		OnStop: func(context.Context) error {
			stopping.Store(true)
			app.Shutdown()
			return nil
		},
	})
}

func resetAuth() {
	log.Println("Break-glass: stop lynx, then run SQL to clear users/sessions, or delete the users row and re-run /app/setup.")
	log.Println("Example: DELETE FROM sessions; DELETE FROM users;")
	log.Println("Keep LYNX_MASTER_KEY stable if you need to decrypt existing secrets; rotate TOTP on next setup.")
}
