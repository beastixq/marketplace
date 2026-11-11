package v2

import (
	"embed"
	"github.com/beastixq/marketplace/api"
	"io/fs"
	"net/http"
)

//go:embed swagger/*
var swaggerAssets embed.FS

func Swagger() http.Handler {
	assets, err := fs.Sub(swaggerAssets, "swagger")
	if err != nil {
		panic(err)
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
				_, _ = w.Write(api.Specification)
			}
			return
		}
		http.StripPrefix("/swagger/", files).ServeHTTP(w, r)
	})
}
