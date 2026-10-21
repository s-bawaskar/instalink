package app

import (
	"net/http"
	"strconv"

	"instalink/web"
)

// staticRoutes: app icon and the embedded web UI (data endpoints are behind auth).
func (sv *Server) staticRoutes(mux *http.ServeMux) {
	mux.HandleFunc("/icon.png", func(w http.ResponseWriter, r *http.Request) {
		s, _ := strconv.Atoi(r.URL.Query().Get("s"))
		if s < 16 || s > 1024 {
			s = 192
		}
		w.Header().Set("Content-Type", "image/png")
		w.Header().Set("Cache-Control", "public, max-age=86400")
		w.Write(iconPNG(s))
	})
	// embedded files carry no modification time, so tell browsers to revalidate rather than guess
	files := http.FileServer(http.FS(web.FS))
	mux.Handle("/", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-cache")
		files.ServeHTTP(w, r)
	}))
}
