package app

import (
	"fmt"
	"net/http"
	"time"
)

// eventRoutes: server-sent events for live updates.
func (sv *Server) eventRoutes(mux *http.ServeMux) {
	st := sv.st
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
}
