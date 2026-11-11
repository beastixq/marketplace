package v2_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"

	api "github.com/beastixq/marketplace/internal/api/v2"
	client "github.com/beastixq/marketplace/internal/apiclient/v2"
)

func TestClient_MergePatchPreservesAbsentNullAndValue(t *testing.T) {
	cases := []struct {
		name  string
		patch api.UserPatch
		want  string
	}{
		{"absent", api.UserPatch{FullName: api.Set("u1")}, `{"full_name":"u1"}`},
		{"null", api.UserPatch{Phone: api.Clear[string]()}, `{"phone":null}`},
		{"value", api.UserPatch{Phone: api.Set("1")}, `{"phone":"1"}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != "PATCH" || r.URL.Path != "/api/v2/users/9223372036854775807" {
					t.Errorf("route: %s %s", r.Method, r.URL.Path)
				}
				if got := r.Header.Get("Content-Type"); got != "application/merge-patch+json" {
					t.Errorf("Content-Type=%q", got)
				}
				b, _ := io.ReadAll(r.Body)
				if string(b) != tc.want {
					t.Errorf("body=%s, want %s", b, tc.want)
				}
				w.Header().Set("Content-Type", "application/json")
				io.WriteString(w, `{"id":9223372036854775807}`)
			}))
			defer srv.Close()
			got, e := client.New(srv.URL, nil).PatchUser(context.Background(), 9223372036854775807, tc.patch)
			if e != nil {
				t.Fatal(e)
			}
			if got.ID != 9223372036854775807 {
				t.Fatalf("ID lost precision: %d", got.ID)
			}
		})
	}
}

func TestClient_WithTokenSessionsAreIndependent(t *testing.T) {
	var mu sync.Mutex
	seen := map[string]int{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		seen[r.Header.Get("Authorization")]++
		mu.Unlock()
		io.WriteString(w, `{}`)
	}))
	defer srv.Close()
	base := client.New(srv.URL, nil)
	a := base.WithToken("u1")
	b := base.WithToken("u2")
	var wg sync.WaitGroup
	for _, c := range []*client.Client{base, a, b, a, b} {
		wg.Add(1)
		go func(c *client.Client) {
			defer wg.Done()
			if _, e := c.GetCurrentUser(context.Background()); e != nil {
				t.Error(e)
			}
		}(c)
	}
	wg.Wait()
	for k, want := range map[string]int{"": 1, "Bearer u1": 2, "Bearer u2": 2} {
		if seen[k] != want {
			t.Errorf("%q requests=%d, want %d", k, seen[k], want)
		}
	}
}

func TestClient_PreconditionAndIdempotencyHeaders(t *testing.T) {
	var calls int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		switch calls {
		case 1:
			if r.Header.Get("If-Match") != `"v1"` {
				t.Error("If-Match lost")
			}
			w.Header().Set("ETag", `"v2"`)
			io.WriteString(w, `{"id":1}`)
		case 2, 3:
			if r.Header.Get("Idempotency-Key") != "k1" {
				t.Error("checkout key lost")
			}
			w.Header().Set("Idempotency-Replayed", "true")
			io.WriteString(w, `{"orders":[]}`)
		}
	}))
	defer srv.Close()
	c := client.New(srv.URL, nil)
	p, e := c.PatchProduct(context.Background(), 1, `"v1"`, api.ProductPatch{Name: api.Set("p1")})
	if e != nil || p.ETag != `"v2"` {
		t.Fatalf("product=%+v error=%v", p, e)
	}
	for range 2 {
		result, e := c.CheckoutCart(context.Background(), "k1", api.CheckoutRequest{CartID: 1, AddressID: 1})
		if e != nil {
			t.Fatal(e)
		}
		if result.Header.Get("Idempotency-Replayed") != "true" {
			t.Fatal("replay header lost")
		}
	}
}

func TestClient_ProblemIsNotRetried(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.Header().Set("Retry-After", "1")
		w.WriteHeader(409)
		io.WriteString(w, `{"type":"about:blank","title":"Conflict","status":409,"code":"checkout_in_progress","detail":"d1"}`)
	}))
	defer srv.Close()
	_, err := client.New(srv.URL, nil).CheckoutCart(context.Background(), "k1", api.CheckoutRequest{CartID: 1, AddressID: 1})
	var problem *client.Error
	if !errors.As(err, &problem) || problem.Status != 409 || problem.Code != "checkout_in_progress" || problem.Detail != "d1" || problem.Header.Get("Retry-After") != "1" {
		t.Fatalf("error=%+v", err)
	}
	if calls.Load() != 1 {
		t.Fatalf("retried %d requests", calls.Load())
	}
}

func TestClient_ContextCancellation(t *testing.T) {
	entered := make(chan struct{})
	released := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { close(entered); <-r.Context().Done(); close(released) }))
	defer srv.Close()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { _, e := client.New(srv.URL, nil).GetCurrentUser(ctx); done <- e }()
	<-entered
	cancel()
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Fatalf("error=%v", err)
	}
	<-released
}

func TestClient_DoesNotForwardBearerAcrossRedirect(t *testing.T) {
	var forwarded atomic.Int32
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		forwarded.Add(1)
		json.NewEncoder(w).Encode(map[string]any{})
	}))
	defer target.Close()
	source := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, target.URL, 302) }))
	defer source.Close()
	_, err := client.New(source.URL, nil).WithToken("u1").GetCurrentUser(context.Background())
	var p *client.Error
	if !errors.As(err, &p) || p.Status != 302 || forwarded.Load() != 0 {
		t.Fatalf("err=%v forwarded=%d", err, forwarded.Load())
	}
}
