package main

import (
	"flag"
	"log/slog"
	"os"

	"github.com/AbdelrahmanKhatab9/IOT_project/backend/internal/app"
)

func main() {
	seed := flag.Bool("seed", false, "insert sample jobs/applications after migrating")
	flag.Parse()
	if err := app.RunMigrate(*seed); err != nil {
		slog.Error("migration failed", "error", err)
		os.Exit(1)
	}
	slog.Info("migrations complete")
}
