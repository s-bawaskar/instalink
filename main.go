package main

import (
	"crypto/rand"
	"embed"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	qrcode "github.com/skip2/go-qrcode"
)

//go:embed web
var webFS embed.FS

// ---------- data model ----------

type Item struct {
	ID   string `json:"id"`
	Kind string `json:"kind"` // link | text | file
	Text string `json:"text,omitempty"`
	Name string `json:"name,omitempty"`
	Size int64  `json:"size,omitempty"`
	From string `json:"from"`
	Time int64  `json:"time"`
	Conv bool   `json:"conv,omitempty"` // produced by a conversion
}

type Note struct {
	ID      string `json:"id"`
	Title   string `json:"title"`
	Body    string `json:"body"`
	Version int    `json:"version"`
	Updated int64  `json:"updated"`
}

type Settings struct {
	FilesDir string   `json:"filesDir"` // where received/converted files are saved
	WatchDir string   `json:"watchDir"` // anything dropped here is sent to the phone
	AutoOpen bool     `json:"autoOpen"` // open links from the phone on this PC
	ClipSync bool     `json:"clipSync"` // mirror clipboard text between devices
	AutoJPG  bool     `json:"autoJpg"`  // convert HEIC photos from the phone to JPG on arrival
	Presets  []Preset `json:"presets"`  // user-defined quality/size presets
	Rules    []Rule   `json:"rules"`    // auto-convert folders
}

type Store struct {
	mu        sync.Mutex
	dir       string
	Tokens    map[string]string `json:"tokens"` // device token -> device name
	Items     []Item            `json:"items"`
	Paths     map[string]string `json:"paths"` // file item id -> absolute path on this PC
	Notes     map[string]*Note  `json:"notes"`
	Settings  Settings          `json:"settings"`
	pairing   map[string]time.Time
	subs      map[chan string]bool
	localSubs int // open windows on this PC (SSE streams from loopback)
}

func newID() string {
	b := make([]byte, 8)
	rand.Read(b)
	return hex.EncodeToString(b)
}

func (s *Store) path() string { return filepath.Join(s.dir, "state.json") }

func (s *Store) load() {
	if b, err := os.ReadFile(s.path()); err == nil {
		json.Unmarshal(b, s)
	}
	if s.Tokens == nil {
		s.Tokens = map[string]string{}
	}
	if s.Notes == nil {
		s.Notes = map[string]*Note{}
	}
	if s.Paths == nil {
		s.Paths = map[string]string{}
	}
	home, _ := os.UserHomeDir()
	if s.Settings.FilesDir == "" {
		s.Settings.FilesDir = filepath.Join(home, "Downloads", "Instalink")
	}
	if s.Settings.WatchDir == "" {
		s.Settings.WatchDir = filepath.Join(home, "Instalink", "Send")
	}
}

// save must be called with s.mu held.
func (s *Store) save() {
	b, _ := json.MarshalIndent(s, "", " ")
	tmp := s.path() + ".tmp"
	if os.WriteFile(tmp, b, 0o600) == nil {
		os.Rename(tmp, s.path())
	}
}

// broadcast must be called with s.mu held.
func (s *Store) broadcast(typ string, v any) {
	b, _ := json.Marshal(map[string]any{"type": typ, "data": v})
	for ch := range s.subs {
		select {
		case ch <- string(b):
		default:
		}
	}
}

func uniquePath(dir, name string) string {
	os.MkdirAll(dir, 0o755)
	ext := filepath.Ext(name)
	base := strings.TrimSuffix(name, ext)
	p := filepath.Join(dir, name)
	for i := 2; ; i++ {
		if _, err := os.Stat(p); os.IsNotExist(err) {
			return p
		}
		p = filepath.Join(dir, fmt.Sprintf("%s (%d)%s", base, i, ext))
	}
}

// ---------- server ----------

type Server struct {
	st   *Store
	port int

	stageMu sync.Mutex // files handed over from Explorer, waiting for the Convert tab
	staged  []Item
	stageT  *time.Timer
}

func isLocal(r *http.Request) bool {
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

func (sv *Server) routes() http.Handler {
	mux := http.NewServeMux()
	st := sv.st

	sv.extRoutes(mux)

	// --- pairing ---
	mux.HandleFunc("/api/pair/new", sv.localOnly(func(w http.ResponseWriter, r *http.Request) {
		code := newID()
		st.mu.Lock()
		st.pairing[code] = time.Now().Add(5 * time.Minute)
		st.mu.Unlock()
		writeJSON(w, map[string]string{"url": fmt.Sprintf("http://%s:%d/pair?c=%s", lanIP(), sv.port, code)})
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
		st.mu.Lock()
		defer st.mu.Unlock()
		writeJSON(w, map[string]any{"device": d, "local": isLocal(r), "devices": st.Tokens,
			"ffmpeg": ffmpegPath(st.dir) != ""})
	})
	mux.HandleFunc("/api/revoke", sv.localOnly(func(w http.ResponseWriter, r *http.Request) {
		st.mu.Lock()
		delete(st.Tokens, r.URL.Query().Get("token"))
		st.save()
		st.mu.Unlock()
		w.WriteHeader(204)
	}))

	// --- settings (local only) ---
	mux.HandleFunc("/api/settings", sv.localOnly(func(w http.ResponseWriter, r *http.Request) {
		st.mu.Lock()
		defer st.mu.Unlock()
		if r.Method == http.MethodPost {
			in := st.Settings // fields the client omits keep their current value
			if json.NewDecoder(io.LimitReader(r.Body, 1<<18)).Decode(&in) != nil {
				http.Error(w, "bad json", 400)
				return
			}
			if in.FilesDir == "" {
				in.FilesDir = st.Settings.FilesDir
			}
			if in.WatchDir == "" {
				in.WatchDir = st.Settings.WatchDir
			}
			for i := range in.Rules { // new auto-convert folders get an id and are created right away
				if in.Rules[i].ID == "" {
					in.Rules[i].ID = newID()
				}
				if in.Rules[i].Folder != "" {
					os.MkdirAll(in.Rules[i].Folder, 0o755)
				}
			}
			st.Settings = in
			st.save()
			settingsChanged()
		}
		writeJSON(w, st.Settings)
	}))
	mux.HandleFunc("/api/openfolder", sv.localOnly(func(w http.ResponseWriter, r *http.Request) {
		st.mu.Lock()
		dir := st.Settings.FilesDir
		if r.URL.Query().Get("which") == "watch" {
			dir = st.Settings.WatchDir
		}
		if p := r.URL.Query().Get("path"); p != "" { // only folders that belong to an auto-convert rule
			dir = ""
			for _, ru := range st.Settings.Rules {
				if ru.Folder == p {
					dir = p
				}
			}
		}
		st.mu.Unlock()
		if dir == "" {
			http.NotFound(w, r)
			return
		}
		os.MkdirAll(dir, 0o755)
		openFolder(dir)
		w.WriteHeader(204)
	}))

	// --- inbox ---
	mux.HandleFunc("/api/items", sv.auth(func(w http.ResponseWriter, r *http.Request) {
		st.mu.Lock()
		defer st.mu.Unlock()
		writeJSON(w, st.Items)
	}))
	// POST text or link. Body is plain text (works from an iOS Shortcut) or JSON {"text":...}.
	mux.HandleFunc("/api/send", sv.auth(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "POST only", http.StatusMethodNotAllowed)
			return
		}
		b, _ := io.ReadAll(io.LimitReader(r.Body, 1<<20))
		text := strings.TrimSpace(string(b))
		var j struct{ Text string }
		if json.Unmarshal(b, &j) == nil && j.Text != "" {
			text = strings.TrimSpace(j.Text)
		}
		if text == "" {
			http.Error(w, "empty", http.StatusBadRequest)
			return
		}
		it := sv.addText(text, sv.device(r))
		writeJSON(w, it)
	}))
	// Upload: raw body streamed to disk; filename in ?name=. Works with fetch and iOS Shortcuts.
	mux.HandleFunc("/api/upload", sv.auth(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "POST only", http.StatusMethodNotAllowed)
			return
		}
		name := filepath.Base(r.URL.Query().Get("name"))
		if name == "" || name == "." || name == string(filepath.Separator) {
			name = "file"
		}
		st.mu.Lock()
		dir := st.Settings.FilesDir
		st.mu.Unlock()
		p := uniquePath(dir, name)
		f, err := os.Create(p)
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		n, err := io.Copy(f, r.Body)
		f.Close()
		if err != nil {
			os.Remove(p)
			http.Error(w, err.Error(), 500)
			return
		}
		it := sv.addFile(p, n, sv.device(r))
		st.mu.Lock()
		auto := st.Settings.AutoJPG
		st.mu.Unlock()
		if auto && inList(extOf(p), "heic", "heif") {
			go sv.runTool("img-jpg", []string{it.ID}, "", it.From)
		}
		writeJSON(w, it)
	}))
	// Put a received item straight on this PC's clipboard: text as text, files as files (images also as pixels).
	mux.HandleFunc("/api/items/clip", sv.localOnly(func(w http.ResponseWriter, r *http.Request) {
		id := r.URL.Query().Get("id")
		st.mu.Lock()
		var it Item
		for _, x := range st.Items {
			if x.ID == id {
				it = x
			}
		}
		p := st.Paths[id]
		st.mu.Unlock()
		if it.ID == "" {
			http.NotFound(w, r)
			return
		}
		err := clipOwnWrite(func() error {
			if it.Kind == "file" {
				return clipFile(p, inList(extOf(p), "jpg", "jpeg", "png", "gif", "webp", "bmp", "heic", "heif", "tif", "tiff"))
			}
			clipSet(it.Text)
			return nil
		})
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		w.WriteHeader(204)
	}))
	// Latest text copied on the PC, as plain text — for an iOS Shortcut that sets the phone clipboard.
	mux.HandleFunc("/api/clipboard", sv.auth(func(w http.ResponseWriter, r *http.Request) {
		st.mu.Lock()
		defer st.mu.Unlock()
		for _, it := range st.Items {
			if it.From == "laptop" && it.Kind != "file" {
				w.Header().Set("Content-Type", "text/plain; charset=utf-8")
				io.WriteString(w, it.Text)
				return
			}
		}
		w.WriteHeader(204)
	}))
	mux.HandleFunc("/files/", sv.auth(func(w http.ResponseWriter, r *http.Request) {
		id := strings.TrimPrefix(r.URL.Path, "/files/")
		st.mu.Lock()
		p := st.Paths[id]
		st.mu.Unlock()
		if p == "" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", filepath.Base(p)))
		http.ServeFile(w, r, p)
	}))
	// Removes the entry from the list; the file itself stays on disk.
	mux.HandleFunc("/api/items/delete", sv.auth(func(w http.ResponseWriter, r *http.Request) {
		id := r.URL.Query().Get("id")
		st.mu.Lock()
		defer st.mu.Unlock()
		for i, it := range st.Items {
			if it.ID == id {
				st.Items = append(st.Items[:i], st.Items[i+1:]...)
				break
			}
		}
		delete(st.Paths, id)
		st.save()
		st.broadcast("itemdel", id)
		w.WriteHeader(204)
	}))

	// --- tools (convert / compress) ---
	mux.HandleFunc("/api/tools/ops", sv.auth(func(w http.ResponseWriter, r *http.Request) {
		st.mu.Lock()
		p := st.Paths[r.URL.Query().Get("id")]
		st.mu.Unlock()
		writeJSON(w, sv.allOps(p))
	}))
	mux.HandleFunc("/api/tools/run", sv.auth(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		it, err := sv.runTool(q.Get("op"), strings.Split(q.Get("ids"), ","), q.Get("arg"), sv.device(r))
		if err != nil {
			http.Error(w, err.Error(), http.StatusUnprocessableEntity)
			return
		}
		writeJSON(w, it)
	}))
	mux.HandleFunc("/api/tools/ffmpeg-install", sv.localOnly(func(w http.ResponseWriter, r *http.Request) {
		if err := sv.installFFmpeg(); err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		w.WriteHeader(204)
	}))

	// --- notes ---
	mux.HandleFunc("/api/notes", sv.auth(func(w http.ResponseWriter, r *http.Request) {
		st.mu.Lock()
		defer st.mu.Unlock()
		list := make([]*Note, 0, len(st.Notes))
		for _, n := range st.Notes {
			list = append(list, n)
		}
		sort.Slice(list, func(i, j int) bool { return list[i].Updated > list[j].Updated })
		writeJSON(w, list)
	}))
	// {id?, title, body, base} -> saved note. If base is stale, the incoming edit is kept as a conflict copy.
	mux.HandleFunc("/api/notes/save", sv.auth(func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			ID, Title, Body string
			Base            int
		}
		if json.NewDecoder(io.LimitReader(r.Body, 8<<20)).Decode(&in) != nil {
			http.Error(w, "bad json", 400)
			return
		}
		st.mu.Lock()
		defer st.mu.Unlock()
		cur := st.Notes[in.ID]
		now := time.Now().UnixMilli()
		var out *Note
		switch {
		case in.ID == "" || cur == nil:
			id := in.ID
			if id == "" {
				id = newID()
			}
			out = &Note{ID: id, Title: in.Title, Body: in.Body, Version: 1, Updated: now}
		case cur.Version == in.Base || (cur.Title == in.Title && cur.Body == in.Body):
			cur.Title, cur.Body, cur.Version, cur.Updated = in.Title, in.Body, cur.Version+1, now
			out = cur
		default: // stale edit: never lose data, keep both
			out = &Note{ID: newID(), Title: in.Title + " (conflict copy)", Body: in.Body, Version: 1, Updated: now}
		}
		st.Notes[out.ID] = out
		st.save()
		st.broadcast("note", out)
		writeJSON(w, out)
	}))
	mux.HandleFunc("/api/notes/delete", sv.auth(func(w http.ResponseWriter, r *http.Request) {
		id := r.URL.Query().Get("id")
		st.mu.Lock()
		defer st.mu.Unlock()
		delete(st.Notes, id)
		st.save()
		st.broadcast("notedel", id)
		w.WriteHeader(204)
	}))

	// --- live events (SSE) ---
	mux.HandleFunc("/api/events", sv.auth(func(w http.ResponseWriter, r *http.Request) {
		fl, ok := w.(http.Flusher)
		if !ok {
			http.Error(w, "no streaming", 500)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cache-Control", "no-cache")
		ch := make(chan string, 16)
		st.mu.Lock()
		st.subs[ch] = true
		local := isLocal(r)
		if local {
			st.localSubs++
		}
		st.mu.Unlock()
		defer func() {
			st.mu.Lock()
			delete(st.subs, ch)
			if local {
				st.localSubs--
			}
			st.mu.Unlock()
		}()
		fmt.Fprint(w, ": hi\n\n")
		fl.Flush()
		tick := time.NewTicker(20 * time.Second)
		defer tick.Stop()
		for {
			select {
			case m := <-ch:
				fmt.Fprintf(w, "data: %s\n\n", m)
			case <-tick.C:
				fmt.Fprint(w, ": ping\n\n")
			case <-r.Context().Done():
				return
			}
			fl.Flush()
		}
	}))

	// --- icon + static PWA (public; data is behind auth) ---
	mux.HandleFunc("/icon.png", func(w http.ResponseWriter, r *http.Request) {
		s, _ := strconv.Atoi(r.URL.Query().Get("s"))
		if s < 16 || s > 1024 {
			s = 192
		}
		w.Header().Set("Content-Type", "image/png")
		w.Header().Set("Cache-Control", "public, max-age=86400")
		w.Write(iconPNG(s))
	})
	sub, _ := fs.Sub(webFS, "web")
	mux.Handle("/", http.FileServer(http.FS(sub)))
	return mux
}

// ---------- adding items ----------

func (sv *Server) addItem(it Item, path string) Item {
	st := sv.st
	st.mu.Lock()
	st.Items = append([]Item{it}, st.Items...)
	if path != "" {
		st.Paths[it.ID] = path
	}
	st.save()
	st.broadcast("item", it)
	s := st.Settings
	st.mu.Unlock()

	if it.From != "laptop" { // arrived from the phone: apply PC-side conveniences
		if it.Kind == "link" && s.AutoOpen {
			openURL(it.Text)
		}
	}
	return it
}

func (sv *Server) addText(text, from string) Item {
	kind := "text"
	if (strings.HasPrefix(text, "http://") || strings.HasPrefix(text, "https://")) && !strings.ContainsAny(text, " \n") {
		kind = "link"
	}
	return sv.addItem(Item{ID: newID(), Kind: kind, Text: text, From: from, Time: time.Now().UnixMilli()}, "")
}

func (sv *Server) addFile(path string, size int64, from string) Item {
	return sv.addItem(Item{ID: newID(), Kind: "file", Name: filepath.Base(path), Size: size,
		From: from, Time: time.Now().UnixMilli()}, path)
}

// ---------- main ----------

var theServer *Server

func main() {
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "convert", "compress", "formats", "help", "--help", "-h":
			os.Exit(runCLI(os.Args[1:]))
		}
	}
	port := flag.Int("port", 8765, "port to listen on")
	send := flag.Bool("send", false, "send the given files to the phone instead of opening them in Convert")
	flag.Parse()
	files := flag.Args() // from Explorer's right-click / Send to
	mode := "convert"
	if *send {
		mode = "send"
	}

	appdata, _ := os.UserConfigDir()
	dir := filepath.Join(appdata, "Instalink")
	os.MkdirAll(dir, 0o755)
	if lf, err := os.OpenFile(filepath.Join(dir, "instalink.log"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600); err == nil {
		log.SetOutput(lf)
	}

	ln, err := net.Listen("tcp", fmt.Sprintf("0.0.0.0:%d", *port))
	if err != nil { // already running: hand over the files, or just bring up the window
		if len(files) > 0 && postExt(*port, mode, files) {
			return
		}
		openApp(fmt.Sprintf("http://localhost:%d/", *port))
		return
	}

	st := &Store{dir: dir, pairing: map[string]time.Time{}, subs: map[chan string]bool{}}
	st.load()
	sv := &Server{st: st, port: *port}
	theServer = sv
	log.Printf("Instalink on %s:%d, data %s", lanIP(), *port, dir)

	go func() { log.Fatal(http.Serve(ln, sv.routes())) }()
	go sv.watchLoop()
	go sv.rulesLoop()
	go sv.clipboardLoop()
	if len(files) > 0 {
		go sv.ext(mode, files)
	}
	runDesktop(sv) // tray + hotkeys; blocks until Quit
}
