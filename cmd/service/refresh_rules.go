package main

import (
	"context"
	"fmt"
	"os/signal"
	"path/filepath"
	"syscall"

	"github.com/postlog/subgen/internal/config"
	"github.com/postlog/subgen/internal/repository"
	"github.com/postlog/subgen/internal/repository/routing"
	"github.com/postlog/subgen/internal/service/ruleset"
)

func mirrorDir(dbPath string) string {
	return filepath.Join(filepath.Dir(dbPath), "rulesets")
}

func refreshRules() error {
	cfg, err := config.LoadDatabase()
	if err != nil {
		return fmt.Errorf("database config: %w", err)
	}

	db, err := repository.OpenReadOnly(cfg.DBPath)
	if err != nil {
		return fmt.Errorf("store: %w", err)
	}
	defer db.Close()

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	return ruleset.New(routing.New(db), mirrorDir(cfg.DBPath)).RefreshDue(ctx)
}
