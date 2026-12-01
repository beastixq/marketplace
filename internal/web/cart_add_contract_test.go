package web

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"

	api "github.com/beastixq/marketplace/internal/api/v2"
	client "github.com/beastixq/marketplace/internal/apiclient/v2"
)

func TestWeb_CartAddFeedback(t *testing.T) {
	for _, tc := range []struct {
		name   string
		status int
		code   string
		notice string
	}{
		{name: "duplicate product", status: http.StatusConflict, code: "cart_item_exists", notice: "already-in-cart"},
		{name: "new product", status: http.StatusCreated, notice: "added-to-cart"},
		{name: "unknown server error", status: http.StatusInternalServerError, code: "internal_error"},
		{name: "other conflict is not a duplicate", status: http.StatusConflict, code: "resource_conflict"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var mutations []string
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Header.Get("Authorization") != "Bearer u1" {
					t.Errorf("upstream bearer = %q, want Bearer u1", r.Header.Get("Authorization"))
				}
				if r.Method != http.MethodGet {
					mutations = append(mutations, r.Method+" "+r.URL.Path)
				}
				switch {
				case r.Method == http.MethodPost && r.URL.Path == "/api/v2/users/me/cart/items":
					var body api.CartItemCreate
					if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
						t.Errorf("decode cart request: %v", err)
					}
					if body.ProductID != 1 || body.Quantity != 2 {
						t.Errorf("cart request = %+v, want product 1 quantity 2", body)
					}
					if tc.status == http.StatusCreated {
						w.Header().Set("Content-Type", "application/json")
						w.Header().Set("Location", "/api/v2/users/me/cart/items/1")
						w.WriteHeader(tc.status)
						io.WriteString(w, `{"product_id":1,"name":"p1","quantity":2,"unit_price":"1.00","line_amount":"2.00","available_quantity":3,"deleted_at":null}`)
						return
					}
					w.Header().Set("Content-Type", "application/problem+json")
					w.WriteHeader(tc.status)
					json.NewEncoder(w).Encode(map[string]any{"status": tc.status, "code": tc.code, "title": http.StatusText(tc.status), "detail": "d1"})
				case r.Method == http.MethodGet && r.URL.Path == "/api/v2/users/me":
					io.WriteString(w, `{"id":1,"role":"buyer","full_name":"b1"}`)
				case r.Method == http.MethodGet && r.URL.Path == "/api/v2/products/1":
					io.WriteString(w, `{"id":1,"seller_id":1,"name":"p1","description":"","price":"1.00","available_quantity":3,"category_ids":[],"rating":null,"created_at":"2026-11-11T00:00:00Z"}`)
				case r.Method == http.MethodGet && r.URL.Path == "/api/v2/sellers/1":
					io.WriteString(w, `{"id":1,"user_id":2,"company_name":"s1","description":"","rating":null,"created_at":"2026-11-11T00:00:00Z"}`)
				case r.Method == http.MethodGet && r.URL.Path == "/api/v2/products/1/review-eligibility":
					io.WriteString(w, `{"can_review":false}`)
				case r.Method == http.MethodGet && (r.URL.Path == "/api/v2/products/1/price-history" || r.URL.Path == "/api/v2/products/1/reviews" || r.URL.Path == "/api/v2/reviews"):
					io.WriteString(w, `{"items":[],"page":1,"limit":100,"has_more":false}`)
				default:
					t.Errorf("unexpected upstream request: %s %s", r.Method, r.URL.Path)
					w.WriteHeader(http.StatusInternalServerError)
				}
			}))
			defer upstream.Close()
			router := NewWebRouter(NewWebHandler(client.New(upstream.URL, nil), ""))

			response := webRequest(t, router, "/cart/add", url.Values{"product_id": {"1"}, "quantity": {"2"}})

			if response.Code != http.StatusSeeOther {
				t.Fatalf("POST status = %d, want 303; body = %s", response.Code, response.Body)
			}
			location := response.Header().Get("Location")
			redirect, err := url.Parse(location)
			if err != nil || redirect.Path != "/products/1" || redirect.IsAbs() {
				t.Fatalf("redirect = %q, want local product page; error = %v", location, err)
			}
			if tc.notice != "" && redirect.Query().Get("notice") != tc.notice {
				t.Errorf("notice = %q, want %q", redirect.Query().Get("notice"), tc.notice)
			}
			page := webRequest(t, router, location, nil)
			if page.Code != http.StatusOK {
				t.Fatalf("product page status = %d, want 200; body = %s", page.Code, page.Body)
			}
			body := page.Body.String()
			if tc.notice != "" {
				message := "This product is already in your cart."
				if tc.notice == "added-to-cart" {
					message = "Added to cart!"
				}
				if !strings.Contains(body, message) || !strings.Contains(body, `<a href="/cart">Go to cart</a>`) {
					t.Errorf("product page lacks friendly cart notice and cart link: %s", body)
				}
			} else {
				alerts := regexp.MustCompile(`(?s)<div class="alert alert--error"[^>]*>(.*?)</div>`).FindAllStringSubmatch(body, -1)
				friendly := false
				for _, alert := range alerts {
					message := strings.ToLower(alert[1])
					friendly = friendly || (strings.Contains(message, "cart") && strings.Contains(message, "try"))
				}
				if !friendly {
					t.Error("product page must show a safe cart error with retry guidance")
				}
				if strings.Contains(body, "This product is already in your cart.") || strings.Contains(body, "Added to cart!") {
					t.Error("unknown failure must not claim duplicate or successful addition")
				}
			}
			if tc.code != "" {
				for _, technical := range []string{fmt.Sprintf("HTTP %d", tc.status), tc.code, "d1"} {
					if strings.Contains(redirect.RawQuery, url.QueryEscape(technical)) || strings.Contains(body, technical) {
						t.Errorf("upstream error %q leaked into redirect or product page", technical)
					}
				}
			}
			if len(mutations) != 1 || mutations[0] != "POST /api/v2/users/me/cart/items" {
				t.Errorf("mutations = %v, want exactly one POST without retry or implicit quantity update", mutations)
			}
		})
	}
}
