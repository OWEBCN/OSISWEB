package authz

import (
	"context"
	"encoding/json"
	"fmt"
	"errors"
	"net/http"
	"strings"

	"github.com/OWEBCN/OSISWEB/apps/api/internal/auditlog"
	"github.com/OWEBCN/OSISWEB/apps/api/internal/session"
)

type SessionAuthenticator interface {
	Authenticate(ctx context.Context, token string) (session.Principal, error)
}

// ScopeResolver must load scope attributes from the resource in the database.
// It must not trust period/division/project IDs supplied only by the caller.
type ScopeResolver func(*http.Request) (Scope, error)

// RequirePermission protects a handler with authenticated-session and
// permission checks. Any missing dependency or evaluation error fails closed.
func RequirePermission(
	sessions SessionAuthenticator,
	service *Service,
	permissionCode string,
	resolveScope ScopeResolver,
) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if sessions == nil || service == nil || resolveScope == nil {
				writeAuthorizationError(w, http.StatusServiceUnavailable, "authorization is temporarily unavailable")
				return
			}

			cookie, err := r.Cookie(session.CookieName)
			if err != nil || strings.TrimSpace(cookie.Value) == "" {
				writeAuthorizationError(w, http.StatusUnauthorized, "authentication required")
				return
			}
			principal, err := sessions.Authenticate(r.Context(), cookie.Value)
			if err != nil {
				if errors.Is(err, session.ErrUnauthenticated) || errors.Is(err, session.ErrInvalidToken) {
					writeAuthorizationError(w, http.StatusUnauthorized, "authentication required")
					return
				}
				writeAuthorizationError(w, http.StatusServiceUnavailable, "authentication is temporarily unavailable")
				return
			}
			if strings.TrimSpace(principal.UserID) == "" {
				writeAuthorizationError(w, http.StatusUnauthorized, "authentication required")
				return
			}

			ctx := auditlog.WithActor(r.Context(), auditlog.Actor{
				UserID: principal.UserID,
				Type:   auditlog.ActorUser,
			})
			scope, err := resolveScope(r)
			if err != nil {
				_, auditErr := service.deny(ctx, permissionCode, "resource_scope_unavailable")
				if auditErr != nil {
					writeAuthorizationError(w, http.StatusServiceUnavailable, "authorization is temporarily unavailable")
					return
				}
				writeAuthorizationError(w, http.StatusForbidden, "access denied")
				return
			}

			decision, err := service.Authorize(ctx, principal.UserID, permissionCode, scope)
			if err != nil {
				writeAuthorizationError(w, http.StatusServiceUnavailable, "authorization is temporarily unavailable")
				return
			}
			if !decision.Allowed {
				writeAuthorizationError(w, http.StatusForbidden, "access denied")
				return
			}
			if decision.Delegated {
				ctx = auditlog.WithActor(ctx, auditlog.Actor{
					UserID: principal.UserID,
					Type: auditlog.ActorUser,
					Label: fmt.Sprintf("delegation:%s;acting_for:%s", decision.DelegationID, decision.GrantorUserID),
				})
			}

			next.ServeHTTP(w, r.WithContext(withScope(ctx, scope)))
		})
	}
}

func writeAuthorizationError(w http.ResponseWriter, status int, message string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": message})
}
