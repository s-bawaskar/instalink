// Package app is the Instalink server: state, the HTTP API for the PWA, background loops and the tray.
package app

import (
	"context"
	"encoding/json"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// Server holds the live state and serves the API. Create one with New.
type Server struct {
	st   *Store
	port int

	tun *tunnelConf // optional relay through the user's VPS, see tunnel.go

	ipMu sync.Mutex // cached public address, see lan.go
	ip   string
	ipAt time.Time

	stageMu sync.Mutex // files handed over from Explorer, waiting for the Convert tab
	staged  []Item
	stageT  *time.Timer
}

type remoteKey struct{}

// markRemote flags every request on a listener as coming from outside this PC. The VPS tunnel needs it:
// tunnelled connections arrive from 127.0.0.1 and would otherwise pass for the laptop itself.
func markRemote(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), remoteKey{}, true)))
	})
}

func isLocal(r *http.Request) bool {
	if r.Context().Value(remoteKey{}) != nil {
		return false
	}
	h, _, _ := net.SplitHostPort(r.RemoteAddr)
	ip := net.ParseIP(h)
	return ip != nil && ip.IsLoopback()
}

// device returns the paired device name for the request, or "" if unauthorized.
func (sv *Server) device(r *http.Request) string {
	if isLocal(r) {
		return "laptop"
	}
	tok := r.Header.Get("X-Token")
	if tok == "" {
		tok = r.URL.Query().Get("t")
	}
	if tok == "" {
		if c, err := r.Cookie("it"); err == nil {
			tok = c.Value
		}
	}
	sv.st.mu.Lock()
	defer sv.st.mu.Unlock()
	return sv.st.Tokens[tok]
}

func (sv *Server) auth(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if sv.device(r) == "" {
			http.Error(w, "not paired", http.StatusUnauthorized)
			return
		}
		h(w, r)
	}
}

func (sv *Server) localOnly(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !isLocal(r) {
			http.Error(w, "local only", http.StatusForbidden)
			return
		}
		h(w, r)
	}
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(v)
}

func lanIP() string {
	addrs, _ := net.InterfaceAddrs()
	for _, a := range addrs {
		if n, ok := a.(*net.IPNet); ok && !n.IP.IsLoopback() && n.IP.To4() != nil && n.IP.IsPrivate() {
			return n.IP.String()
		}
	}
	return "127.0.0.1"
}

// DataDir is where Instalink keeps its state (%APPDATA%\Instalink).
func DataDir() string {
	base, _ := os.UserConfigDir()
	return filepath.Join(base, "Instalink")
}

// LoadSettings reads the saved settings without starting a server (used by the command line).
func LoadSettings(dir string) Settings {
	st := &Store{dir: dir}
	st.load()
	return st.Settings
}

// New loads the saved state from dir and returns a server that will listen on port.
func New(dir string, port int) *Server {
	st := &Store{dir: dir, pairing: map[string]time.Time{}, subs: map[chan string]bool{}}
	st.load()
	sv := &Server{st: st, port: port}
	if c, ok := loadTunnel(dir); ok {
		sv.tun = &c
	}
	return sv
}

// Serve starts the HTTP server on ln and the background loops. It returns immediately.
func (sv *Server) Serve(ln net.Listener) {
	log.Printf("Instalink on %s:%d, data %s", lanIP(), sv.port, sv.st.dir)
	h := sv.routes()
	go func() { log.Fatal(http.Serve(ln, h)) }()
	if sv.tun != nil {
		sv.serveTunnel(h)
	}
	go sv.watchLoop()
	go sv.rulesLoop()
	go sv.clipboardLoop()
}

// routes wires every HTTP endpoint; each group lives in its own file.
func (sv *Server) routes() http.Handler {
	mux := http.NewServeMux()
	sv.pairRoutes(mux)
	sv.settingsRoutes(mux)
	sv.inboxRoutes(mux)
	sv.toolRoutes(mux)
	sv.noteRoutes(mux)
	sv.eventRoutes(mux)
	sv.extRoutes(mux)
	sv.lanRoutes(mux)
	sv.staticRoutes(mux)
	return mux
}
