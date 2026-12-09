package v2

import (
	"embed"
	"fmt"
	"io/fs"
	"net/http"

	"github.com/beastixq/marketplace/api"
	"gopkg.in/yaml.v3"
)

//go:embed swagger/*
var swaggerAssets embed.FS

func Swagger(publicPrefix string) (http.Handler, error) {
	assets, err := fs.Sub(swaggerAssets, "swagger")
	if err != nil {
		return nil, err
	}
	spec := api.Specification
	if publicPrefix != "" {
		// Publish the same contract at the mirror's public server URL. Keep
		// the embedded canonical specification unchanged for the main site.
		var document map[string]any
		if err := yaml.Unmarshal(spec, &document); err != nil {
			return nil, fmt.Errorf("decode OpenAPI: %w", err)
		}
		document["servers"] = []map[string]string{{"url": publicPrefix}}
		spec, err = yaml.Marshal(document)
		if err != nil {
			return nil, fmt.Errorf("encode mirror OpenAPI: %w", err)
		}
	}
	files := http.FileServer(http.FS(assets))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/swagger/openapi.yaml" {
			if r.Method != http.MethodGet && r.Method != http.MethodHead {
				w.Header().Set("Allow", "GET, HEAD")
				w.WriteHeader(http.StatusMethodNotAllowed)
				return
			}
			w.Header().Set("Content-Type", "application/yaml")
			if r.Method != http.MethodHead {
				_, _ = w.Write(spec)
			}
			return
		}
		http.StripPrefix("/swagger/", files).ServeHTTP(w, r)
	}), nil
}
