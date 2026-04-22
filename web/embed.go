package web

import (
	"embed"
	"io/fs"
	"net/http"
)

//go:embed index.html app.js style.css
var assets embed.FS

func Handler() http.Handler {
	assetFS, err := fs.Sub(assets, ".")
	if err != nil {
		return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			http.Error(w, "embedded assets unavailable", http.StatusInternalServerError)
		})
	}

	fileServer := http.FileServer(http.FS(assetFS))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/" {
			http.ServeFileFS(w, r, assetFS, "index.html")
			return
		}
		fileServer.ServeHTTP(w, r)
	})
}
