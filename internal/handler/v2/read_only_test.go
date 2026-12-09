package v2_test

import (
	"bytes"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	handler "github.com/beastixq/marketplace/internal/handler/v2"
	svc "github.com/beastixq/marketplace/internal/service/v2"
)

func TestReadOnly(t *testing.T) {
	var logs bytes.Buffer
	service := svc.New(nil, nil, nil, svc.Config{})
	router, err := handler.NewRouter(service, slog.New(slog.NewJSONHandler(&logs, nil)), true, "")
	if err != nil {
		t.Fatal(err)
	}
	const path = "/api/v2/users"
	for _, method := range []string{http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete} {
		t.Run(method, func(t *testing.T) {
			response := httptest.NewRecorder()
			router.ServeHTTP(response, httptest.NewRequest(method, path, nil))
			routeProblem(t, response, path, http.StatusForbidden, "read_only_instance")
			if !strings.Contains(logs.String(), `"status":403`) {
				t.Fatal("rejection was not logged")
			}
			logs.Reset()
		})
	}
	// Reads still use the ordinary auth middleware; unsupported verbs retain 405.
	for _, tc := range []struct {
		method string
		status int
	}{{http.MethodGet, http.StatusUnauthorized}, {http.MethodOptions, http.StatusMethodNotAllowed}} {
		response := httptest.NewRecorder()
		router.ServeHTTP(response, httptest.NewRequest(tc.method, path, nil))
		if response.Code != tc.status {
			t.Errorf("%s: got HTTP %d, wanted %d", tc.method, response.Code, tc.status)
		}
	}
}
