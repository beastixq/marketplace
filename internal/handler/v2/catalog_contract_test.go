package v2_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"testing"

	handler "github.com/beastixq/marketplace/internal/handler/v2"
	m "github.com/beastixq/marketplace/internal/model"
	d "github.com/beastixq/marketplace/internal/model/v2"
	svc "github.com/beastixq/marketplace/internal/service/v2"
	"github.com/shopspring/decimal"
)

type catalogRepo struct {
	svc.Repository
	categories func(d.CategoryFilter) (d.List[d.Category], error)
	product    func(int64) (d.Product, error)
}

func (r catalogRepo) ListCategories(_ context.Context, f d.CategoryFilter) (d.List[d.Category], error) {
	return r.categories(f)
}
func (r catalogRepo) GetProduct(_ context.Context, id int64) (d.Product, error) { return r.product(id) }

func TestCatalog_PublicListFilterAndPage(t *testing.T) {
	repo := catalogRepo{categories: func(f d.CategoryFilter) (d.List[d.Category], error) {
		if f.Page.Page != 2 || f.Page.Limit != 1 || f.Search != "c1" || !f.Root {
			t.Errorf("filter=%+v", f)
		}
		return d.List[d.Category]{Items: []d.Category{{ID: 1, Name: "c1"}}, Page: 2, Limit: 1, HasMore: true}, nil
	}}
	h := handler.NewRouter(svc.New(repo, nil, nil, svc.Config{}), nil)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "/api/v2/categories?page=2&limit=1&search=c1&parent=root", nil))
	if w.Code != 200 {
		t.Fatalf("status=%d body=%s", w.Code, w.Body)
	}
	var got map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got["page"] != float64(2) || got["limit"] != float64(1) || got["has_more"] != true {
		t.Fatalf("body=%v", got)
	}
	item := got["items"].([]any)[0].(map[string]any)
	for _, key := range []string{"parent_id", "description"} {
		if v, ok := item[key]; !ok || v != nil {
			t.Errorf("missing required nullable %s: %v", key, item)
		}
	}
}

func TestCatalog_PublicProductInventoryAndStrongETag(t *testing.T) {
	repo := catalogRepo{product: func(id int64) (d.Product, error) {
		return d.Product{Product: m.Product{ID: id, SellerID: 2, Name: "p1", Price: decimal.RequireFromString("9999999999.99"), StockQuantity: 10, ReservedQuantity: 3}, Revision: 7, CategoryIDs: []int64{}}, nil
	}}
	h := handler.NewRouter(svc.New(repo, nil, nil, svc.Config{}), nil)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "/api/v2/products/9223372036854775807", nil))
	if w.Code != 200 {
		t.Fatalf("status=%d body=%s", w.Code, w.Body)
	}
	if tag := w.Header().Get("ETag"); len(tag) < 2 || tag[0] != '"' || tag[len(tag)-1] != '"' {
		t.Fatalf("ETag=%q", tag)
	}
	var got map[string]json.RawMessage
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if string(got["id"]) != "9223372036854775807" || string(got["price"]) != `"9999999999.99"` || string(got["available_quantity"]) != "7" {
		t.Errorf("body=%s", w.Body)
	}
	for _, key := range []string{"stock_quantity", "reserved_quantity"} {
		if _, ok := got[key]; ok {
			t.Errorf("public inventory leaked: %s", key)
		}
	}
}

func TestCatalog_InvalidRequestsDoNotReachPersistence(t *testing.T) {
	h := handler.NewRouter(svc.New(nil, nil, nil, svc.Config{}), nil)
	for _, path := range []string{"/api/v2/categories?page=0", "/api/v2/categories?limit=101", "/api/v2/categories?parent=0", "/api/v2/products/9223372036854775808", "/api/v2/products/0"} {
		t.Run(path, func(t *testing.T) {
			w := httptest.NewRecorder()
			h.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
			if w.Code != 400 {
				t.Fatalf("status=%d body=%s", w.Code, w.Body)
			}
			if got := w.Header().Get("Content-Type"); got != "application/problem+json" {
				t.Errorf("Content-Type=%s", got)
			}
		})
	}
}

func TestCatalog_NotFoundAndInternalProblem(t *testing.T) {
	for _, tc := range []struct {
		name   string
		err    error
		status int
		code   string
	}{{"missing", svc.ErrNotFound, 404, "resource_not_found"}, {"internal", errors.New("private database detail"), 500, "internal_error"}} {
		t.Run(tc.name, func(t *testing.T) {
			repo := catalogRepo{product: func(int64) (d.Product, error) { return d.Product{}, tc.err }}
			h := handler.NewRouter(svc.New(repo, nil, nil, svc.Config{}), nil)
			w := httptest.NewRecorder()
			h.ServeHTTP(w, httptest.NewRequest("GET", "/api/v2/products/1", nil))
			var got struct {
				Status int    `json:"status"`
				Code   string `json:"code"`
				Detail string `json:"detail"`
			}
			json.Unmarshal(w.Body.Bytes(), &got)
			if w.Code != tc.status || got.Status != tc.status || got.Code != tc.code || got.Detail == "private database detail" {
				t.Fatalf("status=%d body=%s", w.Code, w.Body)
			}
		})
	}
}

func TestCatalog_CanonicalLiteralRoutesDoNotFallThroughToIDs(t *testing.T) {
	h := handler.NewRouter(nil, nil)
	for _, tc := range []struct{ method, path, allow string }{{"PATCH", "/api/v2/users/me", "GET"}, {"GET", "/api/v2/users/me/password", "PATCH"}, {"PUT", "/api/v2/products/1", "DELETE, GET, PATCH"}} {
		t.Run(tc.method+tc.path, func(t *testing.T) {
			w := httptest.NewRecorder()
			h.ServeHTTP(w, httptest.NewRequest(tc.method, tc.path, nil))
			if w.Code != 405 || w.Header().Get("Allow") != tc.allow {
				t.Fatalf("status=%d Allow=%q body=%s", w.Code, w.Header().Get("Allow"), w.Body)
			}
		})
	}
}
