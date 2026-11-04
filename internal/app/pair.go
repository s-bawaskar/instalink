package app

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"instalink/internal/convert"

	"github.com/skip2/go-qrcode"
)

// pairRoutes: QR pairing, device identity and the iOS manifest.
func (sv *Server) pairRoutes(mux *http.ServeMux) {
	st := sv.st
	mux.HandleFunc("/api/pair/new", sv.localOnly(func(w http.ResponseWriter, r *http.Request) {
		code := newID()
		st.mu.Lock()
		st.pairing[code] = time.Now().Add(5 * time.Minute)
		st.mu.Unlock()
		writeJSON(w, map[string]string{"url": sv.baseURL() + "/pair?c=" + code})
	}))
	mux.HandleFunc("/api/pair/qr", sv.localOnly(func(w http.ResponseWriter, r *http.Request) {
		png, _ := qrcode.Encode(r.URL.Query().Get("u"), qrcode.Medium, 280)
		w.Header().Set("Content-Type", "image/png")
		w.Write(png)
	}))
	mux.HandleFunc("/pair", func(w http.ResponseWriter, r *http.Request) {
		code := r.URL.Query().Get("c")
		st.mu.Lock()
		exp, ok := st.pairing[code]
		delete(st.pairing, code)
		var tok string
		if ok && time.Now().Before(exp) {
			tok = newID() + newID()
			name := "phone"
			if strings.Contains(r.UserAgent(), "iPhone") {
				name = "iPhone"
			}
			st.Tokens[tok] = name
			st.save()
		}
		st.mu.Unlock()
		if tok == "" {
			http.Error(w, "pairing code expired or already used", http.StatusForbidden)
			return
		}
		http.SetCookie(w, &http.Cookie{Name: "it", Value: tok, Path: "/", MaxAge: 10 * 365 * 24 * 3600})
		// The token rides in the URL (not just storage): a home-screen web app on iOS has its own
		// empty storage, so the page it launches must be able to log itself in.
		http.Redirect(w, r, "/?t="+tok, http.StatusSeeOther)
	})
	// Manifest whose start_url carries the device token, so "Add to Home Screen" launches already paired.
	mux.HandleFunc("/manifest.json", func(w http.ResponseWriter, r *http.Request) {
		start := "/"
		if t := r.URL.Query().Get("t"); t != "" {
			st.mu.Lock()
			_, ok := st.Tokens[t]
			st.mu.Unlock()
			if ok {
				start = "/?t=" + t
			}
		}
		w.Header().Set("Content-Type", "application/manifest+json")
		w.Header().Set("Cache-Control", "no-store")
		json.NewEncoder(w).Encode(map[string]any{
			"name": "Instalink", "short_name": "Instalink", "start_url": start, "scope": "/", "display": "standalone",
			"background_color": "#090b12", "theme_color": "#5b5cf0",
			"icons": []map[string]string{
				{"src": "/icon.png?s=192", "sizes": "192x192", "type": "image/png"},
				{"src": "/icon.png?s=512", "sizes": "512x512", "type": "image/png"},
			},
		})
	})
	mux.HandleFunc("/api/me", func(w http.ResponseWriter, r *http.Request) {
		d := sv.device(r)
		if d == "" {
			http.Error(w, "not paired", http.StatusUnauthorized)
			return
		}
		inet := ""
		if sv.tun != nil {
			inet = strings.TrimRight(sv.tun.PublicURL, "/")
		}
		st.mu.Lock()
		defer st.mu.Unlock()
		writeJSON(w, map[string]any{"device": d, "local": isLocal(r), "devices": st.Tokens,
			"ffmpeg": convert.FFmpegPath(st.dir) != "", "inet": inet})
	})
	mux.HandleFunc("/api/revoke", sv.localOnly(func(w http.ResponseWriter, r *http.Request) {
		st.mu.Lock()
		delete(st.Tokens, r.URL.Query().Get("token"))
		st.save()
		st.mu.Unlock()
		w.WriteHeader(204)
	}))
}
