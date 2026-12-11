package web

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	client "github.com/beastixq/marketplace/internal/apiclient/v2"
)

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
