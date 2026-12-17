package auth

import (
	"context"
	"net/http"

	"github.com/AmriteshRanjan05/nexus_resource_booking/internal/httpapi"
)

type ctxKey string

const authUserKey ctxKey = "authUser"

func UserFromContext(ctx context.Context) (AuthUser, bool) {
	u, ok := ctx.Value(authUserKey).(AuthUser)
	return u, ok
}

func RequireAuth(svc *Service, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		cookie, err := r.Cookie(SessionCookieName)
		if err != nil {
			httpapi.WriteError(w, r, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication required")
			return
		}

		user, err := svc.AuthenticateSession(r.Context(), cookie.Value)
		if err != nil {
			httpapi.WriteError(w, r, http.StatusUnauthorized, "UNAUTHORIZED", "Session is invalid or expired")
			return
		}

		ctx := context.WithValue(r.Context(), authUserKey, user)
		next(w, r.WithContext(ctx))
	}
}

func RequireAdmin(svc *Service, next http.HandlerFunc) http.HandlerFunc {
	return RequireAuth(svc, func(w http.ResponseWriter, r *http.Request) {
		user, ok := UserFromContext(r.Context())
		if !ok || user.Role != "admin" {
			httpapi.WriteError(w, r, http.StatusForbidden, "FORBIDDEN", "Administrator permissions required")
			return
		}
		next(w, r)
	})
}
