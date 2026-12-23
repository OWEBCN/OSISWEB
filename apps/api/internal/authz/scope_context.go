package authz

import "context"

type scopeContextKey struct{}

// ScopeFromContext returns the database-resolved resource scope attached by
// RequirePermission. Handlers should use this value for their data query so
// the authorized period/division is not re-derived from client input.
func ScopeFromContext(ctx context.Context) (Scope, bool) {
	scope, ok := ctx.Value(scopeContextKey{}).(Scope)
	return scope, ok
}

func withScope(ctx context.Context, scope Scope) context.Context {
	return context.WithValue(ctx, scopeContextKey{}, scope)
}
