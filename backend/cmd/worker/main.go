package main

import (
	"log/slog"
	"os"

	"github.com/AbdelrahmanKhatab9/IOT_project/backend/internal/app"
)

func main() {
	if err := app.RunWorker(); err != nil {
		slog.Error("worker stopped with error", "error", err)
		os.Exit(1)
	}
}
