package web

import (
	"encoding/base64"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	client "github.com/beastixq/marketplace/internal/apiclient/v2"
	"github.com/google/uuid"
)

func webRequest(t *testing.T, h http.Handler, path string, form url.Values) *httptest.ResponseRecorder {
	t.Helper()
	method := "GET"
	if form != nil {
		method = "POST"
	}
	r := httptest.NewRequest(method, path, strings.NewReader(form.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r.AddCookie(&http.Cookie{Name: "token", Value: "u1"})
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}
func TestWeb_CartMutationsUseProductIDAndBearer(t *testing.T) {
	for _, tc := range []struct {
		page, method, path string
		form               url.Values
	}{
		{"/cart/add", "POST", "/api/v2/users/me/cart/items", url.Values{"product_id": {"17"}, "quantity": {"2"}}},
		{"/cart/items/17/update", "PATCH", "/api/v2/users/me/cart/items/17", url.Values{"quantity": {"2"}}},
		{"/cart/items/17/remove", "DELETE", "/api/v2/users/me/cart/items/17", url.Values{}},
	} {
		t.Run(tc.method, func(t *testing.T) {
			mutations := 0
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Header.Get("Authorization") != "Bearer u1" {
					t.Errorf("bearer=%s", r.Header.Get("Authorization"))
				}
				if r.URL.Path == "/api/v2/users/me" {
					io.WriteString(w, `{"id":1,"role":"buyer"}`)
					return
				}
				mutations++
				if r.URL.Path != tc.path || r.Method != tc.method {
					t.Errorf("request=%s %s", r.Method, r.URL.Path)
				}
				if r.Method == "DELETE" {
					w.WriteHeader(204)
				} else {
					io.WriteString(w, `{}`)
				}
			}))
			defer srv.Close()
			h := NewWebRouter(NewWebHandler(client.New(srv.URL, nil), ""))
			w := webRequest(t, h, tc.page, tc.form)
			if w.Code != 303 || mutations != 1 {
				t.Fatalf("status=%d mutations=%d body=%s", w.Code, mutations, w.Body)
			}
		})
	}
}
func TestWeb_CheckoutFailurePreservesKeyAndPayload(t *testing.T) {
	key := `00000000-0000-4000-8000-000000000001`
	var seenKeys, bodies []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v2/users/me" {
			io.WriteString(w, `{"id":1,"role":"buyer"}`)
			return
		}
		if r.URL.Path != "/api/v2/orders" {
			t.Errorf("unexpected read during retry: %s", r.URL.Path)
		}
		raw, _ := io.ReadAll(r.Body)
		seenKeys = append(seenKeys, r.Header.Get("Idempotency-Key"))
		bodies = append(bodies, string(raw))
		w.WriteHeader(409)
		io.WriteString(w, `{"status":409,"code":"checkout_in_progress","detail":"d1"}`)
	}))
	defer srv.Close()
	h := NewWebRouter(NewWebHandler(client.New(srv.URL, nil), ""))
	form := url.Values{"cart_id": {"1"}, "address_id": {"2"}, "key_address": {"2"}, "key_cart_id": {"1"}, "idempotency_key": {key}}
	for range 2 {
		w := webRequest(t, h, "/cart/checkout", form)
		if w.Code != 200 || !strings.Contains(w.Body.String(), "idempotency_key") || !strings.Contains(w.Body.String(), "00000000-0000-4000-8000-000000000001") {
			t.Fatalf("retry form status=%d body=%s", w.Code, w.Body)
		}
	}
	if len(seenKeys) != 2 || seenKeys[0] != key || seenKeys[1] != key || bodies[0] != bodies[1] {
		t.Fatalf("keys=%v bodies=%v", seenKeys, bodies)
	}
}
func TestWeb_UsesCurrentRoleInsteadOfCookieRole(t *testing.T) {
	mutations := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v2/users/me" {
			io.WriteString(w, `{"id":1,"role":"analyst"}`)
			return
		}
		mutations++
		w.WriteHeader(500)
	}))
	defer srv.Close()
	w := webRequest(t, NewWebRouter(NewWebHandler(client.New(srv.URL, nil), "")), "/cart/add", url.Values{"product_id": {"1"}, "quantity": {"1"}})
	if w.Code != 403 || mutations != 0 {
		t.Fatalf("status=%d mutations=%d", w.Code, mutations)
	}
}
func TestWeb_ProductConflictPreservesInputAndValidator(t *testing.T) {
	patches := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/api/v2/users/me":
			io.WriteString(w, `{"id":1,"role":"seller"}`)
		case r.Method == "PATCH" && r.URL.Path == "/api/v2/products/1":
			patches++
			if r.Header.Get("If-Match") != `"old"` {
				t.Error("validator replaced")
			}
			w.WriteHeader(412)
			io.WriteString(w, `{"status":412,"code":"product_version_mismatch","detail":"d1"}`)
		case r.URL.Path == "/api/v2/categories/1":
			io.WriteString(w, `{"id":1,"name":"c1"}`)
		case r.URL.Path == "/api/v2/categories":
			io.WriteString(w, `{"items":[{"id":1,"name":"c1"}],"page":1,"limit":20,"has_more":false}`)
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
			w.WriteHeader(500)
		}
	}))
	defer srv.Close()
	form := url.Values{"name": {"p2"}, "description": {""}, "price": {"3.25"}, "stock_quantity": {"4"}, "category_ids": {"1"}, "etag": {`"old"`}}
	w := webRequest(t, NewWebRouter(NewWebHandler(client.New(srv.URL, nil), "")), "/seller/products/1/edit", form)
	for _, text := range []string{"p2", "3.25", "old", "input is preserved"} {
		if !strings.Contains(w.Body.String(), text) {
			t.Errorf("missing %q body=%s", text, w.Body)
		}
	}
	if patches != 1 || w.Code != 200 {
		t.Fatalf("patches=%d status=%d", patches, w.Code)
	}
}
func TestWeb_CallbackAcknowledgmentReadsActualOrderStatus(t *testing.T) {
	for _, status := range []string{"paid", "cancelled"} {
		t.Run(status, func(t *testing.T) {
			reads := 0
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/api/v2/users/me":
					io.WriteString(w, `{"id":1,"role":"buyer"}`)
				case "/api/v2/payment-callbacks/mock-bank":
					w.WriteHeader(204)
				case "/api/v2/orders/1":
					reads++
					io.WriteString(w, `{"id":1,"status":"`+status+`"}`)
				default:
					t.Errorf("unexpected route %s", r.URL.Path)
					w.WriteHeader(500)
				}
			}))
			defer srv.Close()
			token := base64.URLEncoding.EncodeToString([]byte(`{"order_id":1,"amount":"3.25","success":true}`))
			w := webRequest(t, NewWebRouter(NewWebHandler(client.New(srv.URL, nil), "")), "/mock_bank/payment", url.Values{"token": {token}})
			want := "success"
			if status == "cancelled" {
				want = "failed"
			}
			if w.Code != 303 || reads != 1 || !strings.Contains(w.Header().Get("Location"), "payment="+want) {
				t.Fatalf("status=%d reads=%d redirect=%s", w.Code, reads, w.Header().Get("Location"))
			}
		})
	}
}

func TestWeb_CheckoutGeneratedKeyIsPlainUUID(t *testing.T) {
	key := checkoutKey()
	if _, err := uuid.Parse(key); err != nil || len(key) != 36 {
		t.Fatalf("generated key must be a plain UUID: %q (%v)", key, err)
	}
}
