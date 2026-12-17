package app

import (
	"context"
	"database/sql"
	_ "embed"
	"log/slog"
	"net/http"
	"time"

	"github.com/AmriteshRanjan05/nexus_resource_booking/internal/auth"
	"github.com/AmriteshRanjan05/nexus_resource_booking/internal/bookings"
	"github.com/AmriteshRanjan05/nexus_resource_booking/internal/httpapi"
	"github.com/AmriteshRanjan05/nexus_resource_booking/internal/resources"
)

//go:embed openapi.yaml
var openAPISpec []byte

type RouterOptions struct {
	CorsOrigin      string
	AppEnv          string
	SessionTTLHours int
	Logger          *slog.Logger
	TrustProxy      bool
	AuthRateLimit   *auth.AuthRateLimitConfig
}

func NewRouter(db *sql.DB, corsOrigin, appEnv string, sessionTTLHours int, logger *slog.Logger) http.Handler {
	return NewRouterWithOptions(db, RouterOptions{
		CorsOrigin:      corsOrigin,
		AppEnv:          appEnv,
		SessionTTLHours: sessionTTLHours,
		Logger:          logger,
	})
}

func NewRouterWithOptions(db *sql.DB, opts RouterOptions) http.Handler {
	mux := http.NewServeMux()
	logger := opts.Logger
	if logger == nil {
		logger = slog.Default()
	}

	rateLimitCfg := auth.DefaultAuthRateLimitConfig(nil, opts.TrustProxy)
	if opts.AuthRateLimit != nil {
		rateLimitCfg = *opts.AuthRateLimit
	}

	authSvc := auth.NewService(db, opts.SessionTTLHours)
	authHandler := auth.NewHandler(authSvc, opts.AppEnv, rateLimitCfg)

	resSvc := resources.NewService(db)
	resHandler := resources.NewHandler(resSvc)

	bookingSvc := bookings.NewService(db)
	bookingHandler := bookings.NewHandler(bookingSvc)

	mux.HandleFunc("GET /api/v1/health", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()

		dbStatus := "up"
		statusCode := http.StatusOK
		overall := "ok"

		if db == nil {
			dbStatus = "down"
			statusCode = http.StatusServiceUnavailable
			overall = "degraded"
		} else if err := db.PingContext(ctx); err != nil {
			logger.Warn("health ping failed", "error", err)
			dbStatus = "down"
			statusCode = http.StatusServiceUnavailable
			overall = "degraded"
		}

		httpapi.WriteJSON(w, statusCode, map[string]any{
			"status":    overall,
			"service":   "nexus-api",
			"database":  dbStatus,
			"timestamp": time.Now().UTC().Format(time.RFC3339),
		})
	})

	mux.HandleFunc("GET /api/docs.yaml", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/yaml; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(openAPISpec)
	})

	// Auth
	mux.HandleFunc("POST /api/v1/auth/register", authHandler.Register)
	mux.HandleFunc("POST /api/v1/auth/login", authHandler.Login)
	mux.HandleFunc("POST /api/v1/auth/logout", auth.RequireAuth(authSvc, authHandler.Logout))
	mux.HandleFunc("GET /api/v1/auth/me", auth.RequireAuth(authSvc, authHandler.Me))

	// Resources & Availability
	mux.HandleFunc("GET /api/v1/resources", auth.RequireAuth(authSvc, resHandler.List))
	mux.HandleFunc("POST /api/v1/resources", auth.RequireAdmin(authSvc, resHandler.Create))
	mux.HandleFunc("GET /api/v1/resources/{id}", auth.RequireAuth(authSvc, resHandler.Get))
	mux.HandleFunc("PATCH /api/v1/resources/{id}", auth.RequireAdmin(authSvc, resHandler.Update))
	mux.HandleFunc("GET /api/v1/resources/{id}/availability", auth.RequireAuth(authSvc, resHandler.Availability))

	// Bookings & Dashboard
	mux.HandleFunc("POST /api/v1/bookings", auth.RequireAuth(authSvc, bookingHandler.Create))
	mux.HandleFunc("GET /api/v1/bookings", auth.RequireAuth(authSvc, bookingHandler.List))
	mux.HandleFunc("GET /api/v1/bookings/{id}", auth.RequireAuth(authSvc, bookingHandler.Get))
	mux.HandleFunc("POST /api/v1/bookings/{id}/cancel", auth.RequireAuth(authSvc, bookingHandler.Cancel))
	mux.HandleFunc("GET /api/v1/dashboard/summary", auth.RequireAuth(authSvc, bookingHandler.DashboardSummary))

	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		httpapi.WriteError(w, r, http.StatusNotFound, "NOT_FOUND", "Route "+r.Method+" "+r.URL.Path+" not found")
	})

	return httpapi.WithMiddleware(mux, opts.CorsOrigin, logger)
}
