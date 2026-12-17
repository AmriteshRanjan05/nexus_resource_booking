package httpapi

import (
	"context"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/google/uuid"
)

type ctxKey string

const requestIDKey ctxKey = "requestID"

func RequestIDFromContext(ctx context.Context) string {
	if v, ok := ctx.Value(requestIDKey).(string); ok {
		return v
	}
	return ""
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (sr *statusRecorder) WriteHeader(code int) {
	sr.status = code
	sr.ResponseWriter.WriteHeader(code)
}

func WithMiddleware(next http.Handler, corsOrigin string, logger *slog.Logger) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reqID := strings.TrimSpace(r.Header.Get("X-Request-ID"))
		if reqID == "" {
			reqID = uuid.NewString()
		}
		ctx := context.WithValue(r.Context(), requestIDKey, reqID)
		r = r.WithContext(ctx)

		w.Header().Set("X-Request-ID", reqID)
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'")

		if corsOrigin != "" {
			allowOrigin := corsOrigin
			if reqOrigin := strings.TrimRight(strings.TrimSpace(r.Header.Get("Origin")), "/"); reqOrigin != "" {
				for _, part := range strings.Split(corsOrigin, ",") {
					if strings.TrimRight(strings.TrimSpace(part), "/") == reqOrigin {
						allowOrigin = reqOrigin
						break
					}
				}
			} else if strings.Contains(corsOrigin, ",") {
				allowOrigin = strings.TrimSpace(strings.Split(corsOrigin, ",")[0])
			}
			w.Header().Set("Access-Control-Allow-Origin", allowOrigin)
			w.Header().Set("Access-Control-Allow-Credentials", "true")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, X-Request-ID, Idempotency-Key")
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PATCH, PUT, DELETE, OPTIONS")
			w.Header().Set("Vary", "Origin")
		}

		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}

		if !isSafeMethod(r.Method) {
			if errMsg := validateCSRFFromHeaders(r, corsOrigin); errMsg != "" {
				WriteError(w, r, http.StatusForbidden, "CSRF_FORBIDDEN", errMsg)
				return
			}
		}

		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		start := time.Now()

		defer func() {
			if err := recover(); err != nil {
				logger.Error("panic recovered", "requestId", reqID, "method", r.Method, "path", r.URL.Path, "panic", err)
				WriteError(rec, r, http.StatusInternalServerError, "INTERNAL_ERROR", "An unexpected internal error occurred")
			}
		}()

		next.ServeHTTP(rec, r)

		logger.Info("http request",
			"requestId", reqID,
			"method", r.Method,
			"path", r.URL.Path,
			"status", rec.status,
			"durationMs", time.Since(start).Milliseconds(),
		)
	})
}

func isSafeMethod(method string) bool {
	switch method {
	case http.MethodGet, http.MethodHead, http.MethodOptions:
		return true
	default:
		return false
	}
}

// validateCSRFFromHeaders implements Origin + Fetch Metadata protection for cookie-authenticated
// unsafe HTTP requests.
//
// Missing-Origin behavior: non-browser clients (curl, automated Go/HTTP tests) do not send Origin
// or Sec-Fetch-Site headers and are allowed. Cross-site Fetch Metadata headers, mismatched Origin
// or Referer values, and same-site sibling-subdomain requests without a matching Origin when
// carrying a session cookie are rejected with 403 CSRF_FORBIDDEN.
func validateCSRFFromHeaders(r *http.Request, allowedOriginsRaw string) string {
	secFetchSite := strings.ToLower(strings.TrimSpace(r.Header.Get("Sec-Fetch-Site")))
	if secFetchSite == "cross-site" {
		return "Cross-site state-changing request rejected"
	}

	allowed := make(map[string]bool)
	for _, part := range strings.Split(allowedOriginsRaw, ",") {
		trimmed := strings.TrimRight(strings.TrimSpace(part), "/")
		if trimmed != "" {
			allowed[trimmed] = true
		}
	}

	if origin := strings.TrimRight(strings.TrimSpace(r.Header.Get("Origin")), "/"); origin != "" {
		if len(allowed) > 0 && !allowed[origin] {
			return "Request origin is not permitted"
		}
		return ""
	}

	if referer := strings.TrimSpace(r.Header.Get("Referer")); referer != "" {
		parsed, err := url.Parse(referer)
		if err != nil || parsed.Scheme == "" || parsed.Host == "" {
			return "Request referer origin is not permitted"
		}
		refOrigin := parsed.Scheme + "://" + parsed.Host
		if len(allowed) > 0 && !allowed[refOrigin] {
			return "Request referer origin is not permitted"
		}
		return ""
	}

	if secFetchSite == "same-site" {
		if _, err := r.Cookie("nexus_session"); err == nil {
			return "Origin header required for same-site cookie-authenticated request"
		}
	}

	return ""
}
