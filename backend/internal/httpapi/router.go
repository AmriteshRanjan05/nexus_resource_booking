package httpapi

import (
	"context"
	"database/sql"
	"log/slog"
	"net/http"
	"time"
)

func NewRouter(db *sql.DB, corsOrigin string, logger *slog.Logger) http.Handler {
	mux := http.NewServeMux()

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

		WriteJSON(w, statusCode, map[string]any{
			"status":    overall,
			"service":   "nexus-api",
			"database":  dbStatus,
			"timestamp": time.Now().UTC().Format(time.RFC3339),
		})
	})

	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		WriteError(w, r, http.StatusNotFound, "NOT_FOUND", "Route "+r.Method+" "+r.URL.Path+" not found")
	})

	return WithMiddleware(mux, corsOrigin, logger)
}
