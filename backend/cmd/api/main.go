package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/AmriteshRanjan05/nexus_resource_booking/internal/app"
	"github.com/AmriteshRanjan05/nexus_resource_booking/internal/auth"
	"github.com/AmriteshRanjan05/nexus_resource_booking/internal/config"
	"github.com/AmriteshRanjan05/nexus_resource_booking/internal/database"
	"github.com/AmriteshRanjan05/nexus_resource_booking/internal/httpapi"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))

	cfg, err := config.Load(".env")
	if err != nil {
		logger.Error("failed to load config", "error", err)
		os.Exit(1)
	}

	effectiveDSN, err := database.ConfigureDSNWithTLS(cfg.DBDSN, cfg.DBSSLMode, cfg.DBSSLCAPath)
	if err != nil {
		logger.Error("failed to configure MySQL TLS", "error", err)
		os.Exit(1)
	}

	ctx := context.Background()
	db, err := database.OpenMySQL(ctx, effectiveDSN)
	if err != nil {
		logger.Error("failed to connect to MySQL", "error", err)
		os.Exit(1)
	}
	defer db.Close()

	if err := database.RunMigrations(ctx, db); err != nil {
		logger.Error("failed to run migrations", "error", err)
		os.Exit(1)
	}

	cleanupCtx, cleanupCancel := context.WithCancel(context.Background())
	defer cleanupCancel()
	rateLimiter := httpapi.NewMemoryRateLimiter(nil)
	rateLimiter.StartCleanup(cleanupCtx, 5*time.Minute, 15*time.Minute)
	authRateCfg := auth.DefaultAuthRateLimitConfig(rateLimiter, cfg.TrustProxy)
	authRateCfg.ProxyTrust = cfg.ProxyTrustConfig()

	handler := app.NewRouterWithOptions(db, app.RouterOptions{
		CorsOrigin:      cfg.CorsOrigin,
		AppEnv:          cfg.AppEnv,
		SessionTTLHours: cfg.SessionTTLHours,
		Logger:          logger,
		TrustProxy:      cfg.TrustProxy,
		AuthRateLimit:   &authRateCfg,
	})
	srv := &http.Server{
		Addr:              fmt.Sprintf(":%d", cfg.Port),
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	go func() {
		logger.Info("Nexus API server listening", "port", cfg.Port, "env", cfg.AppEnv)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("server error", "error", err)
			os.Exit(1)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop

	logger.Info("Shutting down Nexus API server")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = srv.Shutdown(shutdownCtx)
}
