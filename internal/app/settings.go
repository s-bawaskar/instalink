package app

import (
	"encoding/json"
	"io"
	"net/http"
	"os"

	"instalink/internal/winos"
)

// settingsRoutes: PC-only settings and folders.
func (sv *Server) settingsRoutes(mux *http.ServeMux) {
	st := sv.st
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
		winos.OpenFolder(dir)
		w.WriteHeader(204)
	}))
}
