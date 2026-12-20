package authn

import (
	"errors"
	"net/http"
	"net/url"
	"strings"
)

var ErrInvalidOrigin = errors.New("request origin is not trusted")

type OriginGuard struct {
	allowed map[string]struct{}
}

func NewOriginGuard(origins []string, environment string) (*OriginGuard, error) {
	guard := &OriginGuard{allowed: make(map[string]struct{}, len(origins))}
	for _, raw := range origins {
		raw = strings.TrimSpace(raw)
		if raw == "" { continue }
		origin, err := canonicalOrigin(raw)
		if err != nil { return nil, ErrInvalidOrigin }
		if strings.EqualFold(environment, "production") && !strings.HasPrefix(origin, "https://") {
			return nil, ErrInvalidOrigin
		}
		guard.allowed[origin] = struct{}{}
	}
	if len(guard.allowed) == 0 {
		return nil, ErrInvalidOrigin
	}
	return guard, nil
}

func (g *OriginGuard) Wrap(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if g == nil || !g.trusted(r) {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "request origin is not allowed"})
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (g *OriginGuard) trusted(r *http.Request) bool {
	if g == nil { return false }
	raw := strings.TrimSpace(r.Header.Get("Origin"))
	if raw == "" {
		referer := strings.TrimSpace(r.Header.Get("Referer"))
		if referer == "" { return false }
		parsed, err := url.Parse(referer)
		if err != nil { return false }
		raw = parsed.Scheme + "://" + parsed.Host
	}
	origin, err := canonicalOrigin(raw)
	if err != nil { return false }
	_, ok := g.allowed[origin]
	return ok
}

func canonicalOrigin(raw string) (string, error) {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || parsed.Scheme == "" || parsed.Host == "" || parsed.User != nil ||
		parsed.RawQuery != "" || parsed.Fragment != "" ||
		(parsed.Path != "" && parsed.Path != "/") {
		return "", ErrInvalidOrigin
	}
	scheme := strings.ToLower(parsed.Scheme)
	if scheme != "https" && scheme != "http" {
		return "", ErrInvalidOrigin
	}
	return scheme + "://" + strings.ToLower(parsed.Host), nil
}
