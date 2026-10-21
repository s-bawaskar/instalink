package app

import (
	"sync"
	"time"

	"instalink/internal/winos"
)

var (
	clipMu      sync.Mutex
	clipLastSeq uint32
)

// clipboardLoop pushes new PC clipboard text to the phone when clipboard sync is on.
func (sv *Server) clipboardLoop() {
	clipMu.Lock()
	clipLastSeq = winos.ClipSeq()
	clipMu.Unlock()
	for range time.Tick(700 * time.Millisecond) {
		clipMu.Lock()
		seq := winos.ClipSeq()
		changed := seq != clipLastSeq
		clipLastSeq = seq
		clipMu.Unlock()
		if !changed {
			continue
		}
		sv.st.mu.Lock()
		on := sv.st.Settings.ClipSync
		sv.st.mu.Unlock()
		if !on {
			continue
		}
		if t := winos.ClipGet(); t != "" && len(t) < 100000 {
			sv.addText(t, "laptop")
		}
	}
}

// clipOwnWrite runs a clipboard write and marks it as ours so the watcher doesn't echo it to the phone.
func clipOwnWrite(fn func() error) error {
	clipMu.Lock()
	defer clipMu.Unlock()
	err := fn()
	clipLastSeq = winos.ClipSeq()
	return err
}
