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

func (g *OriginGuard) CORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw := strings.TrimSpace(r.Header.Get("Origin"))
		canonical := ""
		if raw != "" {
			origin, err := canonicalOrigin(raw)
			if err == nil {
				if _, ok := g.allowed[origin]; ok {
					canonical = origin
					w.Header().Set("Access-Control-Allow-Origin", canonical)
					w.Header().Set("Access-Control-Allow-Credentials", "true")
					w.Header().Add("Vary", "Origin")
				}
			}
		}

		if r.Method == http.MethodOptions && r.Header.Get("Access-Control-Request-Method") != "" {
			if canonical == "" {
				writeJSON(w, http.StatusForbidden, map[string]string{"error": "request origin is not allowed"})
				return
			}
			method := strings.ToUpper(strings.TrimSpace(r.Header.Get("Access-Control-Request-Method")))
			if method != http.MethodGet && method != http.MethodPost && method != http.MethodPut {
				writeJSON(w, http.StatusForbidden, map[string]string{"error": "request method is not allowed"})
				return
			}
			requestedHeaders := strings.Split(r.Header.Get("Access-Control-Request-Headers"), ",")
			for _, header := range requestedHeaders {
				header = strings.ToLower(strings.TrimSpace(header))
				if header != "" && header != "content-type" {
					writeJSON(w, http.StatusForbidden, map[string]string{"error": "request header is not allowed"})
					return
				}
			}
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
			w.Header().Set("Access-Control-Max-Age", "600")
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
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
