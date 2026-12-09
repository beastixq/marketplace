package v2

import (
	"context"
	"net/http"
	"strings"

	"github.com/beastixq/marketplace/internal/middleware"
	legacyModel "github.com/beastixq/marketplace/internal/model"
	svc "github.com/beastixq/marketplace/internal/service/v2"
)

type identityKey struct{}

type identity struct {
	actor  svc.Actor
	claims legacyModel.TokenClaims
}

func actorFromContext(ctx context.Context) svc.Actor {
	current, _ := ctx.Value(identityKey{}).(identity)
	return current.actor
}

func claimsFromContext(ctx context.Context) legacyModel.TokenClaims {
	current, _ := ctx.Value(identityKey{}).(identity)
	return current.claims
}

func (h *Handler) requiredAuth(next http.Handler) http.Handler {
	return h.authenticate(next, false)
}

func (h *Handler) optionalAuth(next http.Handler) http.Handler {
	return h.authenticate(next, true)
}

func (h *Handler) authenticate(next http.Handler, optional bool) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		headers := r.Header.Values("Authorization")
		if len(headers) == 0 {
			if optional {
				next.ServeHTTP(w, r)
				return
			}
			problem(w, r, http.StatusUnauthorized, "unauthorized", "Bearer token required")
			return
		}
		if len(headers) != 1 {
			problem(w, r, http.StatusUnauthorized, "unauthorized", "Invalid bearer token")
			return
		}
		parts := strings.Fields(headers[0])
		if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
			problem(w, r, http.StatusUnauthorized, "unauthorized", "Invalid bearer token")
			return
		}
		actor, claims, err := h.service.Authenticate(r.Context(), parts[1])
		if err != nil {
			h.fail(w, r, err)
			return
		}
		middleware.PublishActor(r.Context(), claims)
		ctx := context.WithValue(r.Context(), identityKey{}, identity{actor: actor, claims: claims})
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func (h *Handler) validateRequest(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := h.validator.validateQuery(r); err != nil {
			problem(w, r, http.StatusBadRequest, "invalid_request", err.Error())
			return
		}
		page := pagination(r)
		if page.Page < 1 || page.Limit < 1 || int64(page.Page-1) > (int64(^uint64(0)>>1)/int64(page.Limit)) {
			problem(w, r, http.StatusBadRequest, "invalid_request", "Pagination exceeds supported range")
			return
		}
		next.ServeHTTP(w, r)
	})
}

type publicPrefixKey struct{}

func publicPath(r *http.Request, path string) string {
	prefix, _ := r.Context().Value(publicPrefixKey{}).(string)
	return prefix + path
}

func (h *Handler) transport(next http.Handler, publicPrefix string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if publicPrefix != "" {
			r = r.WithContext(context.WithValue(r.Context(), publicPrefixKey{}, publicPrefix))
		}
		w.Header().Set("Cache-Control", "no-store")
		defer func() {
			if recovered := recover(); recovered != nil {
				h.logger.ErrorContext(r.Context(), "v2 panic recovered", "panic", recovered, "path", r.URL.Path)
				problem(w, r, http.StatusInternalServerError, "internal_error", "Internal Server Error")
			}
		}()
		next.ServeHTTP(w, r)
	})
}

// readOnlyRequests rejects mutations before they can reach the application on a read-only instance.
func readOnlyRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
			problem(w, r, http.StatusForbidden, "read_only_instance", "Use the write instance for modifications")
			return
		}
		next.ServeHTTP(w, r)
	})
}
