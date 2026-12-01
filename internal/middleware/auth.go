package middleware

import (
	"context"
	"net/http"

	m "github.com/beastixq/marketplace/internal/model"
)

type contextKey string

const (
	actorHolderKey contextKey = "actorHolder"
)

// actorHolder is a request-scoped mutable cell. Authentication writes
// claims into it; outer middleware (e.g. RequestLogger) reads them after
// the inner chain returns. A pointer is required because Request.Context
// substitution only propagates down the chain, not back up.
type actorHolder struct {
	Claims *m.TokenClaims
}

// ActorFromHolder reads the authenticated claims published by authentication
// for the current request. Returns false if the request is unauthenticated
// or the holder middleware was not installed.
func ActorFromHolder(ctx context.Context) (m.TokenClaims, bool) {
	h, ok := ctx.Value(actorHolderKey).(*actorHolder)
	if !ok || h == nil || h.Claims == nil {
		return m.TokenClaims{}, false
	}
	return *h.Claims, true
}

// PublishActor stores already-validated claims in the request-scoped holder.

func PublishActor(ctx context.Context, claims m.TokenClaims) {
	if h, ok := ctx.Value(actorHolderKey).(*actorHolder); ok && h != nil {
		h.Claims = &claims
	}
}

// ActorHolder installs a request-scoped holder so that downstream auth
// middleware can publish the authenticated actor to outer middleware.
func ActorHolder() func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			h := &actorHolder{}
			ctx := context.WithValue(r.Context(), actorHolderKey, h)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}
