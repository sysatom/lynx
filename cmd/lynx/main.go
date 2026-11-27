// Command lynx is the Lynx event hub server.
package main

import (
	"flag"
	"log"
	"os"

	"github.com/sysatom/lynx/internal/server"
	"github.com/sysatom/lynx/pkg/config"
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == "reset-auth" {
		resetAuth()
		return
	}
	cfgPath := flag.String("config", "lynx.yaml", "path to lynx.yaml")
	flag.Parse()

	cfg, err := config.Load(*cfgPath)
	if err != nil {
		log.Fatal(err)
	}
	if _, err := cfg.Security.MasterKey(); err != nil {
		log.Printf("warning: %v (required for setup/TOTP)", err)
	}

	app, err := server.New(cfg)
	if err != nil {
		log.Fatal(err)
	}
	defer app.Shutdown()
	if err := app.Listen(); err != nil {
		log.Fatal(err)
	}
}

func resetAuth() {
	log.Println("Break-glass: stop lynx, then run SQL to clear users/sessions, or delete the users row and re-run /app/setup.")
	log.Println("Example: DELETE FROM sessions; DELETE FROM users;")
	log.Println("Keep LYNX_MASTER_KEY stable if you need to decrypt existing secrets; rotate TOTP on next setup.")
}
