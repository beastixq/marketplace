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

	client "github.com/beastixq/marketplace/internal/apiclient/v2"
)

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
