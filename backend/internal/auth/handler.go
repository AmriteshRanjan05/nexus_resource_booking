package auth

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/AmriteshRanjan05/nexus_resource_booking/internal/httpapi"
)

type AuthRateLimitConfig struct {
	Store           httpapi.RateLimiterStore
	TrustProxy      bool
	ProxyTrust      httpapi.ProxyTrustConfig
	Window          time.Duration
	RegisterIPMax   int
	LoginIPMax      int
	LoginAccountMax int
}

func DefaultAuthRateLimitConfig(store httpapi.RateLimiterStore, trustProxy bool) AuthRateLimitConfig {
	if store == nil {
		store = httpapi.NewMemoryRateLimiter(nil)
	}
	hops := 0
	if trustProxy {
		hops = 1
	}
	return AuthRateLimitConfig{
		Store:      store,
		TrustProxy: trustProxy,
		ProxyTrust: httpapi.ProxyTrustConfig{
			Enabled:     trustProxy,
			TrustedHops: hops,
		},
		Window:          15 * time.Minute,
		RegisterIPMax:   25,
		LoginIPMax:      40,
		LoginAccountMax: 10,
	}
}

func (c AuthRateLimitConfig) resolvedProxyTrust() httpapi.ProxyTrustConfig {
	if c.ProxyTrust.Enabled || c.ProxyTrust.TrustedHops > 0 || len(c.ProxyTrust.TrustedCIDRs) > 0 {
		return c.ProxyTrust
	}
	if c.TrustProxy {
		return httpapi.ProxyTrustConfig{Enabled: true, TrustedHops: 1}
	}
	return httpapi.ProxyTrustConfig{}
}

type Handler struct {
	service   *Service
	appEnv    string
	rateLimit AuthRateLimitConfig
}

func NewHandler(service *Service, appEnv string, rateLimit ...AuthRateLimitConfig) *Handler {
	cfg := DefaultAuthRateLimitConfig(nil, false)
	if len(rateLimit) > 0 {
		cfg = rateLimit[0]
		if cfg.Window <= 0 {
			cfg.Window = 15 * time.Minute
		}
	}
	return &Handler{service: service, appEnv: appEnv, rateLimit: cfg}
}

type registerRequest struct {
	Email    string `json:"email"`
	Name     string `json:"name"`
	Password string `json:"password"`
}

type loginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

func (h *Handler) enforceLimit(w http.ResponseWriter, r *http.Request, key string, limit int) bool {
	if h.rateLimit.Store == nil || limit <= 0 {
		return true
	}
	res, err := h.rateLimit.Store.Allow(r.Context(), key, limit, h.rateLimit.Window)
	if err != nil {
		return true
	}
	httpapi.WriteRateLimitHeaders(w, limit, res)
	if !res.Allowed {
		httpapi.WriteError(w, r, http.StatusTooManyRequests, "RATE_LIMITED", "Too many authentication requests, please try again later")
		return false
	}
	return true
}

func (h *Handler) Register(w http.ResponseWriter, r *http.Request) {
	ip := httpapi.ClientIPWithProxyConfig(r, h.rateLimit.resolvedProxyTrust())
	if !h.enforceLimit(w, r, "auth:register:ip:"+ip, h.rateLimit.RegisterIPMax) {
		return
	}

	var req registerRequest
	if err := httpapi.DecodeJSON(w, r, &req); err != nil {
		httpapi.WriteDecodeError(w, r, err)
		return
	}

	user, token, err := h.service.Register(r.Context(), req.Email, req.Name, req.Password)
	if err != nil {
		switch {
		case errors.Is(err, ErrInvalidInput):
			httpapi.WriteError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", "Provide a valid email, name (2+ chars), and password (8+ chars)")
		case errors.Is(err, ErrEmailInUse):
			httpapi.WriteError(w, r, http.StatusConflict, "EMAIL_IN_USE", "An account with this email already exists")
		default:
			httpapi.WriteError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to register user")
		}
		return
	}

	h.setSessionCookie(w, token)
	httpapi.WriteJSON(w, http.StatusCreated, map[string]any{"user": user})
}

func (h *Handler) Login(w http.ResponseWriter, r *http.Request) {
	ip := httpapi.ClientIPWithProxyConfig(r, h.rateLimit.resolvedProxyTrust())
	if !h.enforceLimit(w, r, "auth:login:ip:"+ip, h.rateLimit.LoginIPMax) {
		return
	}

	var req loginRequest
	if err := httpapi.DecodeJSON(w, r, &req); err != nil {
		httpapi.WriteDecodeError(w, r, err)
		return
	}

	normalizedEmail := strings.ToLower(strings.TrimSpace(req.Email))
	if normalizedEmail != "" {
		acctKey := httpapi.HashRateLimitIdentifier("auth:login:acct", normalizedEmail)
		if !h.enforceLimit(w, r, acctKey, h.rateLimit.LoginAccountMax) {
			return
		}
	}

	user, token, err := h.service.Login(r.Context(), req.Email, req.Password)
	if err != nil {
		if errors.Is(err, ErrInvalidCredentials) {
			httpapi.WriteError(w, r, http.StatusUnauthorized, "INVALID_CREDENTIALS", "Invalid email or password")
			return
		}
		httpapi.WriteError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to sign in")
		return
	}

	h.setSessionCookie(w, token)
	httpapi.WriteJSON(w, http.StatusOK, map[string]any{"user": user})
}

func (h *Handler) Logout(w http.ResponseWriter, r *http.Request) {
	if user, ok := UserFromContext(r.Context()); ok {
		_ = h.service.Logout(r.Context(), user.SessionID)
	}
	http.SetCookie(w, &http.Cookie{
		Name:     SessionCookieName,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   h.appEnv == "production",
		MaxAge:   -1,
		Expires:  time.Unix(0, 0),
	})
	httpapi.WriteJSON(w, http.StatusOK, map[string]bool{"loggedOut": true})
}

func (h *Handler) Me(w http.ResponseWriter, r *http.Request) {
	user, ok := UserFromContext(r.Context())
	if !ok {
		httpapi.WriteError(w, r, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication required")
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, map[string]any{
		"user": map[string]string{
			"id":    user.ID,
			"email": user.Email,
			"name":  user.Name,
			"role":  user.Role,
		},
	})
}

func (h *Handler) setSessionCookie(w http.ResponseWriter, token string) {
	http.SetCookie(w, &http.Cookie{
		Name:     SessionCookieName,
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   h.appEnv == "production",
		MaxAge:   int(h.service.sessionTTL.Seconds()),
	})
}
