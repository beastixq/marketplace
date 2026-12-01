package web

import (
	"context"
	"errors"
	"net/http"

	api "github.com/beastixq/marketplace/internal/api/v2"
	client "github.com/beastixq/marketplace/internal/apiclient/v2"
)

type sessionContextKey struct{}
type sessionResolution struct {
	user *api.User
	err  error
}

// resolveSession caches the upstream result for this request, including errors.
// Direct handler calls also retain errors instead of treating failures as guests.
func (wh *WebHandler) resolveSession(r *http.Request) sessionResolution {
	if session, ok := r.Context().Value(sessionContextKey{}).(sessionResolution); ok {
		return session
	}
	var session sessionResolution
	if _, err := r.Cookie(wh.cookieName); err == nil {
		session.user, session.err = wh.api(r).GetCurrentUser(r.Context())
	}
	*r = *r.WithContext(context.WithValue(r.Context(), sessionContextKey{}, session))
	return session
}

// sessionMiddleware translates a rejected browser session into an anonymous MPA
// request. Operational failures retain the cookie and stop before page requests.
func (wh *WebHandler) sessionMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		session := wh.resolveSession(r)
		if session.err != nil {
			var problem *client.Error
			if !errors.As(session.err, &problem) || problem.Status != http.StatusUnauthorized {
				apiError(w, session.err)
				return
			}
			wh.clearTokenCookie(w, r)
			// Preserve other cookies and the caller's header; remove only the rejected
			// token from the request passed to public HTTP-client calls and page handlers.
			anonymous := r.Clone(context.WithValue(r.Context(), sessionContextKey{}, sessionResolution{}))
			anonymous.Header.Del("Cookie")
			for _, cookie := range r.Cookies() {
				if cookie.Name != wh.cookieName {
					anonymous.AddCookie(cookie)
				}
			}
			r = anonymous
		}
		next.ServeHTTP(w, r)
	})
}

func (wh *WebHandler) sessionCookie(r *http.Request) http.Cookie {
	return http.Cookie{
		Name: wh.cookieName, Path: wh.webPath("/"),
		HttpOnly: true, Secure: r.TLS != nil, SameSite: http.SameSiteLaxMode,
	}
}

func (wh *WebHandler) clearTokenCookie(w http.ResponseWriter, r *http.Request) {
	cookie := wh.sessionCookie(r)
	cookie.MaxAge = -1
	http.SetCookie(w, &cookie)
}
