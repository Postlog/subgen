// Command migrate prepares the SQLite schema before the API and scheduled jobs start.
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"

	"github.com/postlog/subgen/internal/config"
	"github.com/postlog/subgen/internal/repository"
	"github.com/postlog/subgen/migrations"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	envFile := flag.String("env", ".env", "path to the optional environment file")

	flag.Parse()

	cfg, err := config.LoadDatabase(*envFile)
	if err != nil {
		return fmt.Errorf("database config: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(cfg.DBPath), 0o750); err != nil {
		return fmt.Errorf("database directory: %w", err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	db, err := repository.Open(ctx, cfg.DBPath)
	if err != nil {
		return fmt.Errorf("store: %w", err)
	}
	defer db.Close()

	return migrations.Apply(ctx, db)
}
