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

// APIRateLimitConfig configures endpoint-specific authenticated rate limits.
// It shares the same RateLimiterStore abstraction as auth rate limiting.
type APIRateLimitConfig struct {
	Store                 httpapi.RateLimiterStore
	Window                time.Duration
	BookingWriteMax       int
	ResourceAdminWriteMax int
	ReadHeavyMax          int
	GeneralReadMax        int
}

func DefaultAPIRateLimitConfig(store httpapi.RateLimiterStore) APIRateLimitConfig {
	if store == nil {
		store = httpapi.NewMemoryRateLimiter(nil)
	}
	return APIRateLimitConfig{
		Store:                 store,
		Window:                1 * time.Minute,
		BookingWriteMax:       30,
		ResourceAdminWriteMax: 30,
		ReadHeavyMax:          60,
		GeneralReadMax:        120,
	}
}

type RouterOptions struct {
	CorsOrigin      string
	AppEnv          string
	SessionTTLHours int
	Logger          *slog.Logger
	TrustProxy      bool
	AuthRateLimit   *auth.AuthRateLimitConfig
	APIRateLimit    *APIRateLimitConfig
}

func NewHTTPServer(addr string, handler http.Handler) *http.Server {
	return &http.Server{
		Addr:              addr,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
}

func NewRouter(db *sql.DB, corsOrigin, appEnv string, sessionTTLHours int, logger *slog.Logger) http.Handler {
	return NewRouterWithOptions(db, RouterOptions{
		CorsOrigin:      corsOrigin,
		AppEnv:          appEnv,
		SessionTTLHours: sessionTTLHours,
		Logger:          logger,
	})
}

func withUserRateLimit(store httpapi.RateLimiterStore, limit int, window time.Duration, prefix string, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if store != nil && limit > 0 {
			if user, ok := auth.UserFromContext(r.Context()); ok {
				res, err := store.Allow(r.Context(), prefix+":user:"+user.ID, limit, window)
				if err == nil {
					httpapi.WriteRateLimitHeaders(w, limit, res)
					if !res.Allowed {
						httpapi.WriteError(w, r, http.StatusTooManyRequests, "RATE_LIMITED", "Too many API requests, please slow down and try again shortly")
						return
					}
				}
			}
		}
		next(w, r)
	}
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

	apiRateCfg := DefaultAPIRateLimitConfig(rateLimitCfg.Store)
	if opts.APIRateLimit != nil {
		apiRateCfg = *opts.APIRateLimit
		if apiRateCfg.Store == nil {
			apiRateCfg.Store = rateLimitCfg.Store
		}
		if apiRateCfg.Window <= 0 {
			apiRateCfg.Window = 1 * time.Minute
		}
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
	mux.HandleFunc("POST /api/v1/auth/logout", auth.RequireAuth(authSvc, withUserRateLimit(apiRateCfg.Store, apiRateCfg.GeneralReadMax, apiRateCfg.Window, "api:session", authHandler.Logout)))
	mux.HandleFunc("GET /api/v1/auth/me", auth.RequireAuth(authSvc, withUserRateLimit(apiRateCfg.Store, apiRateCfg.GeneralReadMax, apiRateCfg.Window, "api:session", authHandler.Me)))

	// Resources & Availability
	mux.HandleFunc("GET /api/v1/resources", auth.RequireAuth(authSvc, withUserRateLimit(apiRateCfg.Store, apiRateCfg.GeneralReadMax, apiRateCfg.Window, "api:read", resHandler.List)))
	mux.HandleFunc("POST /api/v1/resources", auth.RequireAdmin(authSvc, withUserRateLimit(apiRateCfg.Store, apiRateCfg.ResourceAdminWriteMax, apiRateCfg.Window, "api:res-write", resHandler.Create)))
	mux.HandleFunc("GET /api/v1/resources/{id}", auth.RequireAuth(authSvc, withUserRateLimit(apiRateCfg.Store, apiRateCfg.GeneralReadMax, apiRateCfg.Window, "api:read", resHandler.Get)))
	mux.HandleFunc("PATCH /api/v1/resources/{id}", auth.RequireAdmin(authSvc, withUserRateLimit(apiRateCfg.Store, apiRateCfg.ResourceAdminWriteMax, apiRateCfg.Window, "api:res-write", resHandler.Update)))
	mux.HandleFunc("GET /api/v1/resources/{id}/availability", auth.RequireAuth(authSvc, withUserRateLimit(apiRateCfg.Store, apiRateCfg.ReadHeavyMax, apiRateCfg.Window, "api:read-heavy", resHandler.Availability)))

	// Bookings & Dashboard
	mux.HandleFunc("POST /api/v1/bookings", auth.RequireAuth(authSvc, withUserRateLimit(apiRateCfg.Store, apiRateCfg.BookingWriteMax, apiRateCfg.Window, "api:booking-write", bookingHandler.Create)))
	mux.HandleFunc("GET /api/v1/bookings", auth.RequireAuth(authSvc, withUserRateLimit(apiRateCfg.Store, apiRateCfg.GeneralReadMax, apiRateCfg.Window, "api:read", bookingHandler.List)))
	mux.HandleFunc("GET /api/v1/bookings/{id}", auth.RequireAuth(authSvc, withUserRateLimit(apiRateCfg.Store, apiRateCfg.GeneralReadMax, apiRateCfg.Window, "api:read", bookingHandler.Get)))
	mux.HandleFunc("POST /api/v1/bookings/{id}/cancel", auth.RequireAuth(authSvc, withUserRateLimit(apiRateCfg.Store, apiRateCfg.BookingWriteMax, apiRateCfg.Window, "api:booking-write", bookingHandler.Cancel)))
	mux.HandleFunc("GET /api/v1/dashboard/summary", auth.RequireAuth(authSvc, withUserRateLimit(apiRateCfg.Store, apiRateCfg.ReadHeavyMax, apiRateCfg.Window, "api:read-heavy", bookingHandler.DashboardSummary)))

	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		safePath := r.URL.Path
		if len(safePath) > 120 {
			safePath = safePath[:120]
		}
		httpapi.WriteError(w, r, http.StatusNotFound, "NOT_FOUND", "Route "+r.Method+" "+safePath+" not found")
	})

	return httpapi.WithMiddleware(mux, opts.CorsOrigin, logger)
}
