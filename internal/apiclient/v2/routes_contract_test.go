package v2_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"regexp"
	"strings"
	"testing"

	client "github.com/beastixq/marketplace/internal/apiclient/v2"
	"gopkg.in/yaml.v3"
)

// The YAML selects expected HTTP paths and verbs; the client is exercised over HTTP.
func TestClient_AllCanonicalOperationRoutes(t *testing.T) {
	raw, err := os.ReadFile("../../../api/openapi.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var contract struct {
		Paths map[string]map[string]yaml.Node `yaml:"paths"`
	}
	if err := yaml.Unmarshal(raw, &contract); err != nil {
		t.Fatal(err)
	}
	count := 0
	parameter := regexp.MustCompile(`\{[^}]+\}`)
	for path, item := range contract.Paths {
		for method, node := range item {
			if method == "parameters" {
				continue
			}
			var operation struct {
				OperationID string `yaml:"operationId"`
			}
			if err := node.Decode(&operation); err != nil {
				t.Fatal(err)
			}
			if operation.OperationID == "" {
				continue
			}
			count++
			t.Run(operation.OperationID, func(t *testing.T) {
				requests := 0
				srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					requests++
					if r.Method != strings.ToUpper(method) || r.URL.Path != parameter.ReplaceAllString(path, "17") {
						t.Errorf("got %s %s, want %s %s", r.Method, r.URL.Path, strings.ToUpper(method), parameter.ReplaceAllString(path, "17"))
					}
					if r.Header.Get("Authorization") != "Bearer u1" {
						t.Error("session bearer missing")
					}
					io.WriteString(w, `{}`)
				}))
				defer srv.Close()
				name := strings.ToUpper(operation.OperationID[:1]) + operation.OperationID[1:]
				fn := reflect.ValueOf(client.New(srv.URL, nil).WithToken("u1")).MethodByName(name)
				if !fn.IsValid() {
					t.Fatalf("missing typed method %s", name)
				}
				args := []reflect.Value{reflect.ValueOf(context.Background())}
				for i := 1; i < fn.Type().NumIn(); i++ {
					typ := fn.Type().In(i)
					v := reflect.New(typ).Elem()
					switch typ.Kind() {
					case reflect.Int64:
						v.SetInt(17)
					case reflect.String:
						v.SetString(`"v1"`)
					}
					args = append(args, v)
				}
				result := fn.Call(args)
				if err := result[len(result)-1]; !err.IsNil() {
					t.Fatalf("client error=%v", err.Interface())
				}
				if requests != 1 {
					t.Fatalf("requests=%d", requests)
				}
			})
		}
	}
	if count != 54 {
		t.Fatalf("operation count=%d, expected 54", count)
	}
}
