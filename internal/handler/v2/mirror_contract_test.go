package v2_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/beastixq/marketplace/api"
	handler "github.com/beastixq/marketplace/internal/handler/v2"
	d "github.com/beastixq/marketplace/internal/model/v2"
	svc "github.com/beastixq/marketplace/internal/service/v2"
	"gopkg.in/yaml.v3"
)

type registrationRepo struct{ svc.Repository }

func (registrationRepo) InsertUser(_ context.Context, user d.User) (d.User, error) {
	user.ID = 1
	return user, nil
}

func TestMirrorPublicReferences(t *testing.T) {
	service := svc.New(registrationRepo{}, nil, nil, svc.Config{BcryptCost: 4})
	router, err := handler.NewRouter(service, nil, false, "/mirror")
	if err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest(http.MethodPost, "/api/v2/users", strings.NewReader(
		`{"email":"p1@example.test","password":"DemoPassword42!","full_name":"p1","role":"buyer"}`))
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, r)
	if w.Code != http.StatusCreated || w.Header().Get("Location") != "/mirror/api/v2/users/1" {
		t.Fatalf("status=%d location=%q body=%s", w.Code, w.Header().Get("Location"), w.Body)
	}

	w = httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v2/users/me", nil))
	routeProblem(t, w, "/mirror/api/v2/users/me", http.StatusUnauthorized, "unauthorized")
}

func TestMirrorSwaggerServers(t *testing.T) {
	var original, mirror map[string]any
	if err := yaml.Unmarshal(api.Specification, &original); err != nil {
		t.Fatal(err)
	}
	h, err := handler.Swagger("/mirror")
	if err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/swagger/openapi.yaml", nil))
	if w.Code != http.StatusOK || yaml.Unmarshal(w.Body.Bytes(), &mirror) != nil {
		t.Fatalf("invalid mirror specification: status=%d body=%s", w.Code, w.Body)
	}
	servers := mirror["servers"].([]any)
	if len(servers) != 1 || servers[0].(map[string]any)["url"] != "/mirror" {
		t.Fatalf("unexpected mirror servers: %v", servers)
	}
	delete(original, "servers")
	delete(mirror, "servers")
	if !reflect.DeepEqual(original, mirror) {
		t.Fatal("mirror changed the canonical API contract beyond servers")
	}
}
