package techui

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	api "github.com/beastixq/marketplace/internal/api/v2"
	client "github.com/beastixq/marketplace/internal/apiclient/v2"
)

func TestAuthenticateWithEmailConfirmation(t *testing.T) {
	const id = "26f15be8-7b87-4539-912c-7ebf133fbf13"
	confirmed := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v2/tokens":
			w.WriteHeader(202)
			io.WriteString(w, `{"challenge_id":"`+id+`","expires_at":"2030-01-01T00:00:00Z"}`)
		case "/api/v2/tokens/confirmations":
			confirmed = true
			w.WriteHeader(201)
			io.WriteString(w, `{"access_token":"test-token","token_type":"Bearer","expires_at":"2030-01-01T00:00:00Z"}`)
		case "/api/v2/users/me":
			if !confirmed || r.Header.Get("Authorization") != "Bearer test-token" {
				t.Error("profile requested without confirmed session")
			}
			io.WriteString(w, `{"id":1,"role":"buyer"}`)
		default:
			t.Errorf("unexpected route %s", r.URL.Path)
			w.WriteHeader(500)
		}
	}))
	defer srv.Close()
	var out bytes.Buffer
	app := New(client.New(srv.URL, nil), strings.NewReader("111111\n"), &out, nil)
	err := app.authenticate(t.Context(), api.Credentials{Email: "u1@example.test", Password: "synthetic"})
	if err != nil || app.user == nil || app.user.ID != 1 || !strings.Contains(out.String(), "Email confirmation code") {
		t.Fatal("console did not authenticate through email confirmation", err)
	}
}

func TestCheckout_PlainUUIDAndExplicitRetry(t *testing.T) {
	for _, status := range []int{http.StatusConflict, http.StatusServiceUnavailable} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			var keys, bodies []string
			cartReads := 0
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/api/v2/users/me/cart":
					cartReads++
					io.WriteString(w, `{"id":1,"items":[],"status":"draft","currency":"RUB","total_amount":"0.00"}`)
				case "/api/v2/orders":
					raw, _ := io.ReadAll(r.Body)
					keys = append(keys, r.Header.Get("Idempotency-Key"))
					bodies = append(bodies, string(raw))
					if len(keys) == 1 {
						w.WriteHeader(status)
						io.WriteString(w, `{"status":409,"code":"checkout_in_progress","detail":"d1"}`)
						return
					}
					w.WriteHeader(201)
					io.WriteString(w, `{"orders":[]}`)
				default:
					t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
					w.WriteHeader(500)
				}
			}))
			defer srv.Close()
			var out bytes.Buffer
			a := New(client.New(srv.URL, nil), strings.NewReader("1\nretry\nnew\n1\n"), &out, nil)
			if err := a.checkout(context.Background()); err == nil {
				t.Fatal("initial conflict succeeded")
			}
			if err := a.checkout(context.Background()); err != nil {
				t.Fatal(err)
			}
			if cartReads != 1 || len(keys) != 2 || keys[0] != keys[1] || bodies[0] != bodies[1] {
				t.Fatalf("retry changed attempt: reads=%d keys=%v bodies=%v", cartReads, keys, bodies)
			}
			if !regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`).MatchString(keys[0]) {
				t.Fatalf("key=%q", keys[0])
			}
			if err := a.checkout(context.Background()); err != nil {
				t.Fatal(err)
			}
			if cartReads != 2 || keys[2] == keys[0] {
				t.Fatal("explicit new attempt reused old key")
			}
		})
	}
}
