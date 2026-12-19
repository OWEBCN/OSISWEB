package auditlog

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net"
	"net/http"
	"strings"
)

const RequestIDHeader = "X-Request-ID"

type Actor struct {
	UserID string
	Type   ActorType
	Label  string
}

type RequestMetadata struct {
	RequestID string
	IPAddress string
	UserAgent string
}

type actorContextKey struct{}
type requestMetadataContextKey struct{}

// WithActor attaches an authenticated actor to a request context. Authentication
// middleware should call this only after the actor has been verified.
func WithActor(ctx context.Context, actor Actor) context.Context {
	return context.WithValue(ctx, actorContextKey{}, actor)
}

// WithRequestMetadata attaches trusted, server-derived request metadata.
func WithRequestMetadata(ctx context.Context, metadata RequestMetadata) context.Context {
	return context.WithValue(ctx, requestMetadataContextKey{}, metadata)
}

// RequestMetadataFromContext returns request metadata, or its zero value.
func RequestMetadataFromContext(ctx context.Context) RequestMetadata {
	metadata, _ := ctx.Value(requestMetadataContextKey{}).(RequestMetadata)
	return metadata
}

// EventFromContext builds an event using the actor and request metadata already
// attached to ctx. Requests without an authenticated actor are anonymous.
func EventFromContext(ctx context.Context, action string, outcome Outcome) Event {
	actor, ok := ctx.Value(actorContextKey{}).(Actor)
	if !ok {
		actor = Actor{Type: ActorAnonymous}
	}
	metadata := RequestMetadataFromContext(ctx)

	return Event{
		ActorUserID: actor.UserID,
		ActorType:   actor.Type,
		ActorLabel:  actor.Label,
		Action:      action,
		Outcome:     outcome,
		RequestID:   metadata.RequestID,
		IPAddress:   metadata.IPAddress,
		UserAgent:   metadata.UserAgent,
	}
}

// HTTPMiddleware assigns a server-generated request ID and captures basic
// request metadata. It deliberately ignores forwarded-IP and caller-supplied
// request-ID headers because proxies are not yet configured as trusted.
func HTTPMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requestID, err := newRequestID()
		if err != nil {
			http.Error(w, "internal server error", http.StatusInternalServerError)
			return
		}

		metadata := RequestMetadata{
			RequestID: requestID,
			IPAddress: remoteIP(r.RemoteAddr),
			UserAgent: r.UserAgent(),
		}
		ctx := WithRequestMetadata(r.Context(), metadata)
		w.Header().Set(RequestIDHeader, requestID)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func newRequestID() (string, error) {
	var id [16]byte
	if _, err := rand.Read(id[:]); err != nil {
		return "", fmt.Errorf("generate request ID: %w", err)
	}
	id[6] = (id[6] & 0x0f) | 0x40
	id[8] = (id[8] & 0x3f) | 0x80
	encoded := hex.EncodeToString(id[:])
	return encoded[:8] + "-" + encoded[8:12] + "-" + encoded[12:16] + "-" + encoded[16:20] + "-" + encoded[20:], nil
}

func remoteIP(remoteAddr string) string {
	host, _, err := net.SplitHostPort(remoteAddr)
	if err != nil {
		host = strings.TrimSpace(remoteAddr)
	}
	ip := net.ParseIP(host)
	if ip == nil {
		return ""
	}
	return ip.String()
}
