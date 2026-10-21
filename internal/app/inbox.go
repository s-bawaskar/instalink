package app

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"instalink/internal/convert"
	"instalink/internal/winos"
)

// inboxRoutes: links, text and files in both directions, plus PC clipboard copy.
func (sv *Server) inboxRoutes(mux *http.ServeMux) {
	st := sv.st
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
		p := convert.UniquePath(dir, name)
		f, err := os.Create(p)
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		n, err := copySynced(f, r.Body)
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
		if auto && convert.InList(convert.ExtOf(p), "heic", "heif") {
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
				return winos.ClipFile(p, convert.InList(convert.ExtOf(p), "jpg", "jpeg", "png", "gif", "webp", "bmp", "heic", "heif", "tif", "tiff"))
			}
			winos.ClipSet(it.Text)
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
}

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
			winos.OpenURL(it.Text)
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

// copySynced copies src to f, flushing to disk every 32 MB. Without it a large upload piles up
// in Windows' write cache and then flushes in one burst that freezes the whole PC.
func copySynced(f *os.File, src io.Reader) (int64, error) {
	const step = 32 << 20
	buf := make([]byte, 1<<20)
	var total, unsynced int64
	for {
		n, rerr := src.Read(buf)
		if n > 0 {
			if _, err := f.Write(buf[:n]); err != nil {
				return total, err
			}
			total += int64(n)
			if unsynced += int64(n); unsynced >= step {
				f.Sync()
				unsynced = 0
			}
		}
		if rerr == io.EOF {
			return total, nil
		}
		if rerr != nil {
			return total, rerr
		}
	}
}

func (sv *Server) addFile(path string, size int64, from string) Item {
	return sv.addItem(Item{ID: newID(), Kind: "file", Name: filepath.Base(path), Size: size,
		From: from, Time: time.Now().UnixMilli()}, path)
}

func (sv *Server) markConv(id string) {
	sv.st.mu.Lock()
	defer sv.st.mu.Unlock()
	for i := range sv.st.Items {
		if sv.st.Items[i].ID == id {
			sv.st.Items[i].Conv = true
			sv.st.save()
			return
		}
	}
}
