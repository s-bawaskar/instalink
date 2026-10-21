package app

import (
	"errors"
	"net/http"
	"os"
	"strings"

	"instalink/internal/convert"
)

// toolRoutes: the convert / compress menu.
func (sv *Server) toolRoutes(mux *http.ServeMux) {
	st := sv.st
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
		if err := convert.InstallFFmpeg(st.dir); err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		w.WriteHeader(204)
	}))
}

func (sv *Server) runTool(op string, ids []string, arg, from string) (Item, error) {
	st := sv.st
	st.mu.Lock()
	var in []string
	for _, id := range ids {
		if p := st.Paths[id]; p != "" {
			in = append(in, p)
		}
	}
	outDir := st.Settings.FilesDir
	st.mu.Unlock()
	if len(in) == 0 {
		return Item{}, errors.New("file not found")
	}
	outs, err := convert.Run(st.dir, op, in, arg, outDir)
	if err != nil {
		return Item{}, err
	}
	var last Item
	for _, o := range outs {
		fi, err := os.Stat(o)
		if err != nil {
			continue
		}
		last = sv.addFile(o, fi.Size(), from)
		sv.markConv(last.ID)
	}
	if last.ID == "" {
		return Item{}, errors.New("nothing was produced")
	}
	return last, nil
}

// allOps lists every conversion offered for a stored file, including the user's presets.
func (sv *Server) allOps(path string) []convert.Op {
	sv.st.mu.Lock()
	user := append([]convert.Preset{}, sv.st.Settings.Presets...)
	sv.st.mu.Unlock()
	return convert.AllOps(path, sv.st.dir, user)
}
