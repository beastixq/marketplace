package v2

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"

	m "github.com/beastixq/marketplace/internal/model"
	svc "github.com/beastixq/marketplace/internal/service/v2"
)

type checkoutHeaderRepo struct {
	svc.Repository
	reached bool
}

func (r *checkoutHeaderRepo) WithinTx(context.Context, func(context.Context) error) error {
	r.reached = true
	return svc.ErrNotFound
}

// Isolate header validation from auth and persistence; a valid header must reach
// the application transaction, while invalid headers must never reach it.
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
		{"multiple", []string{key, key}, false},
		{"combined", []string{key + ", " + key}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := &checkoutHeaderRepo{}
			h := &Handler{service: svc.New(repo, nil, nil, svc.Config{})}
			r := httptest.NewRequest("POST", "/api/v2/orders", strings.NewReader(`{"cart_id":1,"address_id":2}`))
			r.Header.Set("Content-Type", "application/json")
			for _, v := range tc.values {
				r.Header.Add("Idempotency-Key", v)
			}
			w := httptest.NewRecorder()
			h.commerce(request{w: w, r: r, id: "checkoutCart", op: operations["checkoutCart"], actor: svc.Actor{UserID: 1, Role: m.RoleBuyer}})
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
