package web

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	client "github.com/beastixq/marketplace/internal/apiclient/v2"
	backend "github.com/beastixq/marketplace/internal/handler/v2"
	service "github.com/beastixq/marketplace/internal/service/v2"
)

func TestWebSession_UnauthorizedPublicCatalogBecomesAnonymous(t *testing.T) {
	for _, token := range []string{"invalid", "revoked", "expired"} {
		t.Run(token, func(t *testing.T) {
			mu := sync.Mutex{}
			authReads, publicReads := 0, 0
			api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				mu.Lock()
				defer mu.Unlock()
				w.Header().Set("Content-Type", "application/json")
				if r.URL.Path == "/api/v2/users/me" {
					authReads++
					if r.Header.Get("Authorization") != "Bearer "+token {
						t.Errorf("session bearer=%q", r.Header.Get("Authorization"))
					}
					w.WriteHeader(401)
					io.WriteString(w, `{"status":401,"code":"unauthorized","detail":"d1"}`)
					return
				}
				publicReads++
				if r.Header.Get("Authorization") != "" {
					w.WriteHeader(401)
					io.WriteString(w, `{"status":401,"code":"unauthorized","detail":"d1"}`)
					return
				}
				switch r.URL.Path {
				case "/api/v2/products", "/api/v2/categories":
					io.WriteString(w, `{"items":[],"page":1,"limit":12,"has_more":false}`)
				default:
					t.Errorf("unexpected route %s", r.URL.Path)
					w.WriteHeader(500)
				}
			}))
			defer api.Close()
			router := NewWebRouter(NewWebHandler(client.New(api.URL, nil), ""))
			req := httptest.NewRequest("GET", "/", nil)
			req.AddCookie(&http.Cookie{Name: "token", Value: token})
			req.AddCookie(&http.Cookie{Name: "preference", Value: "p1"})
			w := httptest.NewRecorder()
			router.ServeHTTP(w, req)
			if w.Code != 200 {
				t.Fatalf("public catalog status=%d body=%s", w.Code, w.Body)
			}
			mu.Lock()
			defer mu.Unlock()
			if authReads != 1 || publicReads != 2 {
				t.Errorf("auth reads=%d public reads=%d", authReads, publicReads)
			}
			assertSessionCleared(t, w)
		})
	}
}

func TestWebSession_RemovesOnlyTokenCookieFromCurrentRequest(t *testing.T) {
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(401)
		io.WriteString(w, `{"status":401,"code":"unauthorized","detail":"d1"}`)
	}))
	defer api.Close()
	router := NewWebRouter(NewWebHandler(client.New(api.URL, nil), ""))
	routes, ok := router.(interface {
		Get(string, http.HandlerFunc)
	})
	if !ok {
		t.Fatal("router cannot register cookie probe")
	}
	routes.Get("/session-probe", func(w http.ResponseWriter, r *http.Request) {
		cookies := map[string]string{}
		for _, c := range r.Cookies() {
			cookies[c.Name] = c.Value
		}
		json.NewEncoder(w).Encode(cookies)
	})
	req := httptest.NewRequest("GET", "/session-probe", nil)
	req.Header.Add("Cookie", "preference=p1; token=invalid")
	req.Header.Add("Cookie", "state=s1")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	var got map[string]string
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got["preference"] != "p1" || got["state"] != "s1" {
		t.Fatalf("remaining cookies=%v", got)
	}
	assertSessionCleared(t, w)
}

func TestWebSession_UnauthorizedProtectedPageRedirectsAndClearsCookie(t *testing.T) {
	reads := 0
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reads++
		if r.URL.Path != "/api/v2/users/me" {
			t.Errorf("protected request reached %s", r.URL.Path)
		}
		w.WriteHeader(401)
		io.WriteString(w, `{"status":401,"code":"unauthorized","detail":"d1"}`)
	}))
	defer api.Close()
	w := webRequest(t, NewWebRouter(NewWebHandler(client.New(api.URL, nil), "")), "/cart", nil)
	if w.Code != 303 || w.Header().Get("Location") != "/login" || reads != 1 {
		t.Fatalf("status=%d redirect=%q reads=%d", w.Code, w.Header().Get("Location"), reads)
	}
	assertSessionCleared(t, w)
}

func TestWebSession_ValidUserResolvesOnceAndKeepsBearer(t *testing.T) {
	mu := sync.Mutex{}
	authReads, publicReads := 0, 0
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		if r.Header.Get("Authorization") != "Bearer u1" {
			t.Errorf("bearer=%q", r.Header.Get("Authorization"))
		}
		switch r.URL.Path {
		case "/api/v2/users/me":
			authReads++
			io.WriteString(w, `{"id":1,"role":"buyer","full_name":"u1"}`)
		case "/api/v2/products", "/api/v2/categories":
			publicReads++
			io.WriteString(w, `{"items":[],"page":1,"limit":12,"has_more":false}`)
		default:
			t.Errorf("unexpected route %s", r.URL.Path)
			w.WriteHeader(500)
		}
	}))
	defer api.Close()
	w := webRequest(t, NewWebRouter(NewWebHandler(client.New(api.URL, nil), "")), "/", nil)
	if w.Code != 200 || !strings.Contains(w.Body.String(), "u1") {
		t.Fatalf("status=%d body=%s", w.Code, w.Body)
	}
	mu.Lock()
	defer mu.Unlock()
	if authReads != 1 || publicReads != 2 {
		t.Errorf("auth reads=%d public reads=%d", authReads, publicReads)
	}
	if len(w.Result().Cookies()) != 0 {
		t.Fatalf("valid session cookie changed: %v", w.Result().Cookies())
	}
}

func TestWebSession_AuthFailureRemainsFailureAndRetainsCookie(t *testing.T) {
	for _, path := range []string{"/", "/cart"} {
		t.Run(path, func(t *testing.T) {
			mu := sync.Mutex{}
			authReads, otherReads := 0, 0
			api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				mu.Lock()
				defer mu.Unlock()
				if r.URL.Path == "/api/v2/users/me" {
					authReads++
					w.WriteHeader(500)
					io.WriteString(w, `{"status":500,"code":"internal_error","detail":"d1"}`)
					return
				}
				otherReads++
				io.WriteString(w, `{"items":[],"page":1,"limit":12,"has_more":false}`)
			}))
			defer api.Close()
			w := webRequest(t, NewWebRouter(NewWebHandler(client.New(api.URL, nil), "")), path, nil)
			if w.Code != 500 || w.Header().Get("Location") != "" {
				t.Errorf("auth outage status=%d redirect=%s", w.Code, w.Header().Get("Location"))
			}
			if len(w.Result().Cookies()) != 0 {
				t.Error("operational failure cleared session cookie")
			}
			mu.Lock()
			defer mu.Unlock()
			if authReads != 1 || otherReads != 0 {
				t.Errorf("auth reads=%d other reads=%d", authReads, otherReads)
			}
		})
	}
}

func TestWebSession_DoesNotChangeV2InvalidBearerBehavior(t *testing.T) {
	router, err := backend.NewRouter(service.New(nil, nil, nil, service.Config{}), nil, false, "")
	if err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest("GET", "/api/v2/products", nil)
	r.Header.Set("Authorization", "Bearer invalid")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, r)
	if w.Code != 401 || w.Header().Get("WWW-Authenticate") != "Bearer" {
		t.Fatalf("v2 invalid bearer status=%d headers=%v", w.Code, w.Header())
	}
}

func assertSessionCleared(t *testing.T, w *httptest.ResponseRecorder) {
	t.Helper()
	cookies := w.Result().Cookies()
	if len(cookies) != 1 || cookies[0].Name != "token" || cookies[0].Value != "" || cookies[0].Path != "/" || cookies[0].MaxAge >= 0 {
		t.Fatalf("cleared cookie=%v", cookies)
	}
}

func TestWebSession_ProfileUsesResolvedUserOnce(t *testing.T) {
	reads := 0
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v2/users/me" {
			t.Errorf("unexpected route %s", r.URL.Path)
		}
		reads++
		io.WriteString(w, `{"id":1,"email":"u1@example.test","role":"buyer","full_name":"u1","phone":null,"created_at":"2026-11-10T00:00:00Z"}`)
	}))
	defer api.Close()
	w := webRequest(t, NewWebRouter(NewWebHandler(client.New(api.URL, nil), "")), "/profile", nil)
	if w.Code != 200 || reads != 1 || !strings.Contains(w.Body.String(), "u1@example.test") {
		t.Fatalf("status=%d reads=%d body=%s", w.Code, reads, w.Body)
	}
}

type sessionTransport func(*http.Request) (*http.Response, error)

func (f sessionTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestWebSession_AuthTransportFailureRetainsCookie(t *testing.T) {
	calls := 0
	transport := sessionTransport(func(r *http.Request) (*http.Response, error) {
		calls++
		return nil, errors.New("connection unavailable")
	})
	router := NewWebRouter(NewWebHandler(client.New("http://127.0.0.1", &http.Client{Transport: transport}), ""))
	w := webRequest(t, router, "/", nil)
	if w.Code != http.StatusBadGateway || calls != 1 || len(w.Result().Cookies()) != 0 {
		t.Fatalf("status=%d calls=%d cookies=%v", w.Code, calls, w.Result().Cookies())
	}
}

func TestWebSession_LoginAndRegistrationCookiesExpireWithToken(t *testing.T) {
	expires := time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC)
	for _, path := range []string{"/login", "/register"} {
		t.Run(path, func(t *testing.T) {
			api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/api/v2/users":
					w.WriteHeader(201)
					io.WriteString(w, `{"id":1,"full_name":"u1","role":"buyer"}`)
				case "/api/v2/tokens":
					w.WriteHeader(201)
					io.WriteString(w, `{"access_token":"u1","token_type":"Bearer","expires_at":"2030-01-01T00:00:00Z"}`)
				default:
					t.Errorf("unexpected guest route %s", r.URL.Path)
					w.WriteHeader(500)
				}
			}))
			defer api.Close()
			form := url.Values{"email": {"u1@example.test"}, "password": {"password1"}, "full_name": {"u1"}, "role": {"buyer"}}
			r := httptest.NewRequest("POST", path, strings.NewReader(form.Encode()))
			r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			w := httptest.NewRecorder()
			NewWebRouter(NewWebHandler(client.New(api.URL, nil), "")).ServeHTTP(w, r)
			cookies := w.Result().Cookies()
			if w.Code != 303 || len(cookies) != 1 || cookies[0].Name != "token" || cookies[0].Value != "u1" || !cookies[0].Expires.Equal(expires) || !cookies[0].HttpOnly || cookies[0].Path != "/" {
				t.Fatalf("status=%d cookies=%v", w.Code, cookies)
			}
		})
	}
}
