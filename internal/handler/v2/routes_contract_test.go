package v2_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/beastixq/marketplace/api"
	handler "github.com/beastixq/marketplace/internal/handler/v2"
	svc "github.com/beastixq/marketplace/internal/service/v2"
	"gopkg.in/yaml.v3"
)

func routeProblem(t *testing.T, w *httptest.ResponseRecorder, path string, status int, code string) {
	t.Helper()
	var p struct {
		Status   int    `json:"status"`
		Code     string `json:"code"`
		Instance string `json:"instance"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &p); err != nil {
		t.Fatalf("invalid Problem Details: %v, body=%s", err, w.Body)
	}
	if w.Code != status || p.Status != status || p.Code != code || p.Instance != path || w.Header().Get("Content-Type") != "application/problem+json" || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("status=%d headers=%v body=%s; want %d %s instance=%s", w.Code, w.Header(), w.Body, status, code, path)
	}
	if status == http.StatusUnauthorized && w.Header().Get("WWW-Authenticate") != "Bearer" {
		t.Errorf("WWW-Authenticate=%q", w.Header().Get("WWW-Authenticate"))
	}
}

// Read the consumer contract independently of the handler's validation/route
// metadata. Unknown queries stop public calls before persistence; protected
// routes must require bearer even when the request is otherwise invalid.
func TestRoutes_OpenAPIInventory(t *testing.T) {
	var spec struct {
		Paths map[string]map[string]yaml.Node `yaml:"paths"`
	}
	if err := yaml.Unmarshal(api.Specification, &spec); err != nil {
		t.Fatal(err)
	}
	h := routeRouter(t, svc.New(nil, nil, nil, svc.Config{}))
	ids := map[string]bool{}
	parameter := regexp.MustCompile(`\{[^}]+\}`)
	for path, methods := range spec.Paths {
		var allow []string
		for method, node := range methods {
			if method == "parameters" {
				continue
			}
			var op struct {
				OperationID string            `yaml:"operationId"`
				Security    *[]map[string]any `yaml:"security"`
			}
			if err := node.Decode(&op); err != nil {
				t.Fatal(err)
			}
			if op.OperationID == "" {
				continue
			}
			if ids[op.OperationID] {
				t.Fatalf("duplicate operationId %s", op.OperationID)
			}
			ids[op.OperationID] = true
			allow = append(allow, strings.ToUpper(method))
			t.Run(op.OperationID, func(t *testing.T) {
				url := parameter.ReplaceAllString(path, "1")
				r := httptest.NewRequest(strings.ToUpper(method), url+"?unknown=1", nil)
				w := httptest.NewRecorder()
				h.ServeHTTP(w, r)
				public := false
				if op.Security != nil {
					public = len(*op.Security) == 0
					for _, requirement := range *op.Security {
						public = public || len(requirement) == 0
					}
				}
				if public {
					routeProblem(t, w, url, 400, "invalid_request")
				} else {
					routeProblem(t, w, url, 401, "unauthorized")
				}
			})
		}
		if len(allow) == 0 {
			continue
		}
		slices.Sort(allow)
		t.Run("method "+path, func(t *testing.T) {
			url := parameter.ReplaceAllString(path, "1")
			w := httptest.NewRecorder()
			h.ServeHTTP(w, httptest.NewRequest(http.MethodPut, url, nil))
			routeProblem(t, w, url, 405, "method_not_allowed")
			if got, want := w.Header().Get("Allow"), strings.Join(allow, ", "); got != want {
				t.Errorf("Allow=%q want %q", got, want)
			}
		})
	}
	if len(ids) != 51 {
		t.Fatalf("operation count=%d, want 51", len(ids))
	}
}

func TestRoutes_LiteralPriorityAndMissing(t *testing.T) {
	h := routeRouter(t, svc.New(nil, nil, nil, svc.Config{}))
	for _, tc := range []struct{ method, path, allow string }{
		{"PATCH", "/api/v2/users/me", "GET"},
		{"DELETE", "/api/v2/users/me", "GET"},
		{"POST", "/api/v2/sellers/me", "GET"},
		{"PATCH", "/api/v2/sellers/me", "GET"},
		{"OPTIONS", "/api/v2/users/me/password", "PATCH"},
		{"HEAD", "/api/v2/products/1", "DELETE, GET, PATCH"},
		{"BREW", "/api/v2/products/1", "DELETE, GET, PATCH"},
		{"GET", "/api/v2/unknown", ""},
		{"POST", "/api/v2/products/1/unknown", ""},
	} {
		t.Run(tc.method+tc.path, func(t *testing.T) {
			w := httptest.NewRecorder()
			h.ServeHTTP(w, httptest.NewRequest(tc.method, tc.path, nil))
			status, code := 404, "resource_not_found"
			if tc.allow != "" {
				status, code = 405, "method_not_allowed"
			}
			routeProblem(t, w, tc.path, status, code)
			if w.Header().Get("Allow") != tc.allow {
				t.Errorf("Allow=%q want %q", w.Header().Get("Allow"), tc.allow)
			}
		})
	}
}

func TestRoutes_RejectNilService(t *testing.T) {
	h, err := handler.NewRouter(nil, nil, false, "")
	if err == nil || h != nil {
		t.Fatalf("handler=%v err=%v; want startup error and no handler", h, err)
	}
}

func TestRoutes_InvalidBearerNeverBecomesGuest(t *testing.T) {
	h := routeRouter(t, svc.New(nil, nil, nil, svc.Config{}))
	for _, path := range []string{"/api/v2/users/me", "/api/v2/products", "/api/v2/products/1"} {
		for _, auth := range [][]string{{"Bearer x"}, {"Basic x"}, {""}, {"Bearer"}, {"Bearer x", "Bearer y"}} {
			t.Run(path+strings.Join(auth, ","), func(t *testing.T) {
				r := httptest.NewRequest("GET", path, nil)
				for _, v := range auth {
					r.Header.Add("Authorization", v)
				}
				w := httptest.NewRecorder()
				h.ServeHTTP(w, r)
				routeProblem(t, w, path, 401, "unauthorized")
			})
		}
	}
}

func TestRoutes_StrictQueryAndBodyValidation(t *testing.T) {
	h := routeRouter(t, svc.New(nil, nil, nil, svc.Config{}))
	for _, query := range []string{"page=1&page=2", "page=", "page=1.0", "limit=101", "category_ids=1,1", "category_ids=0", "sorting_order=up", "min_price=1.1", "unknown=1", "name=%FF", "name=%GG", "name=p1;x=1"} {
		t.Run(query, func(t *testing.T) {
			w := httptest.NewRecorder()
			h.ServeHTTP(w, httptest.NewRequest("GET", "/api/v2/products?"+query, nil))
			routeProblem(t, w, "/api/v2/products", 400, "invalid_request")
		})
	}
	for _, tc := range []struct {
		body, media string
		status      int
		code        string
	}{
		{`{`, "application/json", 400, "invalid_request"},
		{`{"email":"b1@example.test","email":"b2@example.test"}`, "application/json", 400, "invalid_request"},
		{`{} {}`, "application/json", 400, "invalid_request"},
		{`{}`, "application/json", 422, "validation_failed"},
		{`{"email":"b1@example.test","password":"password1","extra":1}`, "application/json", 422, "validation_failed"},
		{`{}`, "text/plain", 415, "unsupported_media_type"},
	} {
		t.Run(tc.body+tc.media, func(t *testing.T) {
			r := httptest.NewRequest("POST", "/api/v2/tokens", strings.NewReader(tc.body))
			r.Header.Set("Content-Type", tc.media)
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			routeProblem(t, w, "/api/v2/tokens", tc.status, tc.code)
		})
	}
}

func TestRoutes_CurrentUserAndParameterizedUser(t *testing.T) {
	for _, tc := range []struct {
		path          string
		status, reads int
	}{{"/api/v2/users/me", 200, 2}, {"/api/v2/users/1", 200, 2}, {"/api/v2/users/2", 403, 1}, {"/api/v2/users/0", 400, 1}, {"/api/v2/users/me?unknown=1", 400, 1}} {
		t.Run(tc.path, func(t *testing.T) {
			repo := &routeAuthRepo{}
			h := routeRouter(t, svc.New(repo, routeRevocations{}, nil, svc.Config{JWTSecret: "qa"}))
			r := httptest.NewRequest("GET", tc.path, nil)
			r.Header.Set("Authorization", routeBearer(t))
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			if w.Code != tc.status || len(repo.reads) != tc.reads {
				t.Fatalf("status=%d reads=%v body=%s; want status=%d reads=%d", w.Code, repo.reads, w.Body, tc.status, tc.reads)
			}
			if tc.status == 200 {
				var u struct {
					ID int64 `json:"id"`
				}
				if err := json.Unmarshal(w.Body.Bytes(), &u); err != nil || u.ID != 1 {
					t.Fatalf("current user body=%s err=%v", w.Body, err)
				}
			}
		})
	}
}
