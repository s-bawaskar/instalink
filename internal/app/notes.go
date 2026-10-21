package app

import (
	"encoding/json"
	"io"
	"net/http"
	"sort"
	"time"
)

// noteRoutes: synced notes with conflict copies.
func (sv *Server) noteRoutes(mux *http.ServeMux) {
	st := sv.st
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
}
