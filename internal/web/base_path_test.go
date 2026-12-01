package web

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	client "github.com/beastixq/marketplace/internal/apiclient/v2"
)

func TestWebBasePath_LoginAndLogout(t *testing.T) {
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v2/tokens":
			io.WriteString(w, `{"access_token":"u1","expires_at":"2030-01-01T00:00:00Z"}`)
		case "/api/v2/users/me", "/api/v2/tokens/current":
			if got := r.Header.Get("Authorization"); got != "Bearer u1" {
				t.Errorf("Authorization = %q", got)
			}
			if r.URL.Path == "/api/v2/tokens/current" {
				w.WriteHeader(http.StatusNoContent)
				return
			}
			io.WriteString(w, `{"id":1,"role":"buyer"}`)
		default:
			t.Errorf("unexpected API request %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer api.Close()
	router := NewWebRouter(NewWebHandler(client.New(api.URL, nil), "/legacy"))

	// NGINX removes the prefix from each incoming request.
	oldCookie := &http.Cookie{Name: "token", Value: "root-session"}
	guest := httptest.NewRequest(http.MethodGet, "/orders", nil)
	guest.AddCookie(oldCookie)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, guest)
	if w.Code != http.StatusSeeOther || w.Header().Get("Location") != "/legacy/login" {
		t.Fatalf("guest: status=%d location=%q", w.Code, w.Header().Get("Location"))
	}

	w = httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/login", nil))
	for _, attribute := range []string{
		`href="/legacy/static/css/style.css"`, `action="/legacy/login"`, `href="/legacy/register"`,
	} {
		if !strings.Contains(w.Body.String(), attribute) {
			t.Errorf("login page missing %s", attribute)
		}
	}

	login := httptest.NewRequest(http.MethodPost, "/login", strings.NewReader("email=b1%40example.test&password=p1"))
	login.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w = httptest.NewRecorder()
	router.ServeHTTP(w, login)
	if w.Code != http.StatusSeeOther || w.Header().Get("Location") != "/legacy/" {
		t.Fatalf("login: status=%d location=%q", w.Code, w.Header().Get("Location"))
	}
	cookies := w.Result().Cookies()
	if len(cookies) != 1 || cookies[0].Name == oldCookie.Name || cookies[0].Path != "/legacy/" || !cookies[0].HttpOnly {
		t.Fatalf("invalid login cookie scope: %v", cookies)
	}

	logout := httptest.NewRequest(http.MethodPost, "/logout", nil)
	logout.AddCookie(oldCookie)
	logout.AddCookie(cookies[0])
	w = httptest.NewRecorder()
	router.ServeHTTP(w, logout)
	cleared := w.Result().Cookies()
	if w.Code != http.StatusSeeOther || w.Header().Get("Location") != "/legacy/" ||
		len(cleared) != 1 || cleared[0].Name != cookies[0].Name || cleared[0].Path != cookies[0].Path || cleared[0].MaxAge >= 0 {
		t.Fatalf("logout: status=%d location=%q cookies=%v", w.Code, w.Header().Get("Location"), cleared)
	}
}
