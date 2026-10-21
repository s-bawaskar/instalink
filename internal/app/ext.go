package app

import (
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"time"

	"instalink/internal/convert"
	"instalink/internal/winos"
)

// Ext handles files handed over from outside the app (Explorer right-click, Send to, command line).
//
//	mode "send":    add each file to the inbox so the phone gets it
//	mode "convert": stage the files and open the Convert tab with them loaded
func (sv *Server) Ext(mode string, paths []string) {
	sent := 0
	for _, p := range paths {
		abs, err := filepath.Abs(p)
		if err != nil {
			continue
		}
		fi, err := os.Stat(abs)
		if err != nil || fi.IsDir() {
			continue
		}
		if mode == "send" {
			sv.addFile(abs, fi.Size(), "laptop") // referenced in place, not copied
			sent++
			continue
		}
		id := newID()
		sv.st.mu.Lock()
		sv.st.Paths[id] = abs
		sv.st.mu.Unlock()
		sv.stageMu.Lock()
		sv.staged = append(sv.staged, Item{ID: id, Kind: "file", Name: filepath.Base(abs), Size: fi.Size()})
		sv.stageMu.Unlock()
	}
	if mode == "send" {
		if sent > 0 {
			sv.toast(fmt.Sprintf("Sent %d file(s) to your phone", sent))
		}
		return
	}
	// Explorer starts one process per selected file; wait briefly so a multi-select opens one batch.
	sv.stageMu.Lock()
	if sv.stageT != nil {
		sv.stageT.Stop()
	}
	sv.stageT = time.AfterFunc(600*time.Millisecond, sv.flushStage)
	sv.stageMu.Unlock()
}

func (sv *Server) flushStage() {
	sv.st.mu.Lock()
	local := sv.st.localSubs > 0
	sv.st.broadcast("stage", nil)
	sv.st.mu.Unlock()
	if !local { // no Instalink window open: bring one up; it picks the files up on load
		winos.OpenApp(fmt.Sprintf("http://localhost:%d/", sv.port))
	}
}

// PostExt hands files to an already-running instance.
func PostExt(port int, mode string, paths []string) bool {
	v := url.Values{"mode": {mode}}
	for _, p := range paths {
		if abs, err := filepath.Abs(p); err == nil {
			v.Add("path", abs)
		}
	}
	c := http.Client{Timeout: 5 * time.Second}
	r, err := c.PostForm(fmt.Sprintf("http://127.0.0.1:%d/api/ext/add", port), v)
	if err != nil {
		return false
	}
	r.Body.Close()
	return r.StatusCode < 300
}

func (sv *Server) extRoutes(mux *http.ServeMux) {
	mux.HandleFunc("/api/ext/add", sv.localOnly(func(w http.ResponseWriter, r *http.Request) {
		r.ParseForm()
		mode := r.FormValue("mode")
		if mode != "send" {
			mode = "convert"
		}
		sv.Ext(mode, r.Form["path"])
		w.WriteHeader(204)
	}))
	// Files staged for conversion; reading them clears the queue.
	mux.HandleFunc("/api/stage", sv.localOnly(func(w http.ResponseWriter, r *http.Request) {
		sv.stageMu.Lock()
		out := sv.staged
		sv.staged = nil
		sv.stageMu.Unlock()
		if out == nil {
			out = []Item{}
		}
		writeJSON(w, out)
	}))
	// Every preset as a ready-to-use op, for the auto-convert folder picker.
	mux.HandleFunc("/api/presets", sv.localOnly(func(w http.ResponseWriter, r *http.Request) {
		sv.st.mu.Lock()
		all := append(append([]convert.Preset{}, convert.BuiltinPresets...), sv.st.Settings.Presets...)
		sv.st.mu.Unlock()
		type pa struct {
			Label string `json:"label"`
			Key   string `json:"key"`
			Kind  string `json:"kind"`
		}
		out := []pa{}
		for _, p := range all {
			o := p.ToOp(true)
			out = append(out, pa{p.Name, o.Op + "|" + o.Arg, p.Kind})
		}
		writeJSON(w, out)
	}))
	// Explorer right-click menu + Send to
	mux.HandleFunc("/api/shell", sv.localOnly(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			winos.SetShell(r.URL.Query().Get("on") == "1")
		}
		writeJSON(w, map[string]bool{"on": winos.ShellEnabled()})
	}))
}
