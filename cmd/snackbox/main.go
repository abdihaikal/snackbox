// cmd/snackbox/main.go
package main

import (
	"errors"
	"log/slog"
	"os"

	"github.com/abdihaikal/snackbox/internal/app"
	"github.com/joho/godotenv"
)

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))

	if err := godotenv.Load(); err != nil && !errors.Is(err, os.ErrNotExist) {
		slog.Error("load environment configuration", "error", err)
		os.Exit(1)
	}

	if err := app.Run(); err != nil {
		slog.Error("exit", "error", err)
		os.Exit(1)
	}
}
