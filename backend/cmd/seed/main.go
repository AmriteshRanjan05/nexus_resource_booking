package main

import (
	"context"
	"log/slog"
	"os"

	"github.com/AmriteshRanjan05/nexus_resource_booking/internal/config"
	"github.com/AmriteshRanjan05/nexus_resource_booking/internal/database"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	cfg, err := config.Load(".env")
	if err != nil {
		logger.Error("load config", "error", err)
		os.Exit(1)
	}

	effectiveDSN, err := database.ConfigureDSNWithTLS(cfg.DBDSN, cfg.DBSSLMode, cfg.DBSSLCAPath)
	if err != nil {
		logger.Error("configure mysql tls", "error", err)
		os.Exit(1)
	}

	ctx := context.Background()
	db, err := database.OpenMySQL(ctx, effectiveDSN)
	if err != nil {
		logger.Error("connect mysql", "error", err)
		os.Exit(1)
	}
	defer db.Close()

	if err := database.RunMigrations(ctx, db); err != nil {
		logger.Error("run migrations", "error", err)
		os.Exit(1)
	}

	if err := database.SeedDemo(ctx, db); err != nil {
		logger.Error("seed demo", "error", err)
		os.Exit(1)
	}

	logger.Info("Nexus demo seed completed cleanly")
}
