package v2_test

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	handler "github.com/beastixq/marketplace/internal/handler/v2"
	m "github.com/beastixq/marketplace/internal/model"
	d "github.com/beastixq/marketplace/internal/model/v2"
	svc "github.com/beastixq/marketplace/internal/service/v2"
	"github.com/golang-jwt/jwt/v5"
)

func routeRouter(t *testing.T, service *svc.Service) http.Handler {
	t.Helper()
	h, err := handler.NewRouter(service, slog.New(slog.NewTextHandler(io.Discard, nil)), false, "")
	if err != nil {
		t.Fatal(err)
	}
	return h
}

type routeAuthRepo struct {
	svc.Repository
	reads []int64
}

func (r *routeAuthRepo) GetUser(_ context.Context, id int64) (d.User, error) {
	r.reads = append(r.reads, id)
	return d.User{ID: id, FullName: "b1", Role: m.RoleBuyer}, nil
}

type routeRevocations struct{ svc.Revocations }

func (routeRevocations) Contains(context.Context, string) (bool, error) { return false, nil }

func routeBearer(t *testing.T) string {
	t.Helper()
	raw, err := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{"UserID": 1, "Role": "buyer", "exp": time.Now().Add(time.Hour).Unix(), "jti": "26f15be8-7b87-4539-912c-7ebf133fbf13"}).SignedString([]byte("qa"))
	if err != nil {
		t.Fatal(err)
	}
	return "Bearer " + raw
}

type checkoutHeaderRepo struct {
	routeAuthRepo
	reached bool
}

func (r *checkoutHeaderRepo) WithinTx(context.Context, func(context.Context) error) error {
	r.reached = true
	return svc.ErrNotFound
}

// Exercise UUID header validation through the authenticated HTTP boundary.
// Valid headers reach the application transaction; invalid headers never do.
func TestCheckoutHeaderPlainUUID(t *testing.T) {
	const key = "26f15be8-7b87-4539-912c-7ebf133fbf13"
	for _, tc := range []struct {
		name   string
		values []string
		valid  bool
	}{
		{"plain", []string{key}, true},
		{"uppercase", []string{strings.ToUpper(key)}, true},
		{"missing", nil, false},
		{"empty", []string{""}, false},
		{"quoted", []string{`"` + key + `"`}, false},
		{"malformed", []string{"k1"}, false},
		{"raw32", []string{strings.ReplaceAll(key, "-", "")}, false},
		{"urn", []string{"urn:uuid:" + key}, false},
		{"braces", []string{"{" + key + "}"}, false},
		{"invalid_hex", []string{"g" + key[1:]}, false},
		{"invalid_separator", []string{strings.Replace(key, "-", "_", 1)}, false},
		{"multiple", []string{key, key}, false},
		{"combined", []string{key + ", " + key}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := &checkoutHeaderRepo{}
			h := routeRouter(t, svc.New(repo, routeRevocations{}, nil, svc.Config{JWTSecret: "qa"}))
			r := httptest.NewRequest("POST", "/api/v2/orders", strings.NewReader(`{"cart_id":1,"address_id":2}`))
			r.Header.Set("Content-Type", "application/json")
			r.Header.Set("Authorization", routeBearer(t))
			for _, v := range tc.values {
				r.Header.Add("Idempotency-Key", v)
			}
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			expected := 400
			if tc.valid {
				expected = 404
			}
			if w.Code != expected || repo.reached != tc.valid {
				t.Fatalf("status=%d reached=%v want status=%d reached=%v body=%s", w.Code, repo.reached, expected, tc.valid, w.Body)
			}
		})
	}
}
