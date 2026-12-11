package web

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	client "github.com/beastixq/marketplace/internal/apiclient/v2"
)

func TestLoginErrorExplainsUserActionWithoutHTTPDiagnostic(t *testing.T) {
	for _, tc := range []struct {
		status int
		want   string
	}{
		{401, "Check your email and password or recover access."},
		{503, "Email confirmation is temporarily unavailable."},
	} {
		t.Run(http.StatusText(tc.status), func(t *testing.T) {
			api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tc.status)
				fmt.Fprintf(w, `{"status":%d,"code":"internal_diagnostic","detail":"technical detail"}`, tc.status)
			}))
			defer api.Close()
			req := httptest.NewRequest("POST", "/login", strings.NewReader("email=u1%40example.test&password=synthetic"))
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			w := httptest.NewRecorder()
			NewWebRouter(NewWebHandler(client.New(api.URL, nil), "")).ServeHTTP(w, req)
			body := w.Body.String()
			if !strings.Contains(body, tc.want) || strings.Contains(body, "technical detail") || strings.Contains(body, fmt.Sprintf("HTTP %d", tc.status)) {
				t.Fatal("login did not render a user-facing error")
			}
		})
	}
}

func TestRegistrationErrorIsUserFacing(t *testing.T) {
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(409)
		io.WriteString(w, `{"status":409,"code":"conflict","detail":"technical detail"}`)
	}))
	defer api.Close()
	req := httptest.NewRequest("POST", "/register", strings.NewReader("email=u1%40example.test&password=synthetic&full_name=u1&role=buyer"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	NewWebRouter(NewWebHandler(client.New(api.URL, nil), "")).ServeHTTP(w, req)
	body := w.Body.String()
	if !strings.Contains(body, "This email is already registered.") || strings.Contains(body, "technical detail") || strings.Contains(body, "HTTP 409") {
		t.Fatal("registration did not render a user-facing error")
	}
}

func TestPasswordChangeErrorIsUserFacing(t *testing.T) {
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v2/users/me":
			io.WriteString(w, `{"id":1,"email":"u1@example.test","full_name":"u1","role":"buyer"}`)
		case "/api/v2/users/me/password":
			w.WriteHeader(401)
			io.WriteString(w, `{"status":401,"code":"unauthorized","detail":"technical detail"}`)
		default:
			t.Errorf("unexpected route %s", r.URL.Path)
			w.WriteHeader(500)
		}
	}))
	defer api.Close()
	req := httptest.NewRequest("POST", "/profile/password", strings.NewReader("old_password=wrong&new_password=synthetic&confirm_password=synthetic"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.AddCookie(&http.Cookie{Name: "token", Value: "test-token"})
	w := httptest.NewRecorder()
	NewWebRouter(NewWebHandler(client.New(api.URL, nil), "")).ServeHTTP(w, req)
	location, err := url.Parse(w.Header().Get("Location"))
	if err != nil || w.Code != 303 || location.Path != "/profile" || location.Query().Get("error") != "Current password is incorrect." {
		t.Fatal("password change did not redirect with a user-facing error")
	}
}

func TestEmailSignInSetsCookieOnlyAfterConfirmation(t *testing.T) {
	const id = "26f15be8-7b87-4539-912c-7ebf133fbf13"
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v2/tokens":
			w.WriteHeader(202)
			io.WriteString(w, `{"challenge_id":"`+id+`","expires_at":"2030-01-01T00:00:00Z"}`)
		case "/api/v2/tokens/confirmations":
			w.WriteHeader(201)
			io.WriteString(w, `{"access_token":"test-token","token_type":"Bearer","expires_at":"2030-01-01T00:00:00Z"}`)
		default:
			t.Errorf("unexpected route %s", r.URL.Path)
			w.WriteHeader(500)
		}
	}))
	defer api.Close()
	router := NewWebRouter(NewWebHandler(client.New(api.URL, nil), "/legacy"))
	post := func(path string, body url.Values) *httptest.ResponseRecorder {
		r := httptest.NewRequest("POST", path, strings.NewReader(body.Encode()))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		w := httptest.NewRecorder()
		router.ServeHTTP(w, r)
		return w
	}
	start := post("/login", url.Values{"email": {"u1@example.test"}, "password": {"synthetic"}})
	if start.Code != 200 || len(start.Result().Cookies()) != 0 ||
		!strings.Contains(start.Body.String(), `action="/legacy/login/confirm"`) ||
		!strings.Contains(start.Body.String(), `name="challenge_id"`) ||
		start.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("first factor must render a confirmation form without a session cookie")
	}
	done := post("/login/confirm", url.Values{"challenge_id": {id}, "code": {"111111"}})
	cookies := done.Result().Cookies()
	if done.Code != 303 || done.Header().Get("Location") != "/legacy/" ||
		len(cookies) != 1 || cookies[0].Name != "legacy_token" || !cookies[0].HttpOnly {
		t.Fatal("confirmation did not establish the scoped session")
	}
}
