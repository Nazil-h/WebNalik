package auth

import (
	"database/sql"
	"net/http"
)

// RequireAuth verifies the session cookie and attaches the authenticated User to context.
func RequireAuth(conn *sql.DB, onUnauthorized http.HandlerFunc) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			c, err := r.Cookie(CookieName)
			if err != nil || c.Value == "" {
				onUnauthorized(w, r)
				return
			}
			user, err := GetSessionUser(conn, c.Value)
			if err != nil {
				onUnauthorized(w, r)
				return
			}
			ctx := WithUser(r.Context(), user)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}
