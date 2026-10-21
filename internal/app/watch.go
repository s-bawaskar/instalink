package app

import (
	"os"
	"path/filepath"
	"strings"
	"time"

	"instalink/internal/convert"
)

// watchLoop sends anything dropped into the watch folder to the phone, then files it under Sent/.
func (sv *Server) watchLoop() {
	type sig struct {
		size int64
		mod  time.Time
	}
	prev := map[string]sig{}
	for range time.Tick(2 * time.Second) {
		sv.st.mu.Lock()
		dir := sv.st.Settings.WatchDir
		sv.st.mu.Unlock()
		os.MkdirAll(dir, 0o755)
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		seen := map[string]bool{}
		for _, e := range entries {
			name := e.Name()
			low := strings.ToLower(name)
			if e.IsDir() || strings.HasPrefix(name, ".") || strings.HasPrefix(name, "~") ||
				strings.HasSuffix(low, ".tmp") || strings.HasSuffix(low, ".crdownload") ||
				strings.HasSuffix(low, ".part") || strings.HasSuffix(low, ".partial") {
				continue
			}
			info, err := e.Info()
			if err != nil {
				continue
			}
			seen[name] = true
			cur := sig{info.Size(), info.ModTime()}
			if prev[name] != cur { // still being written; wait until stable for one tick
				prev[name] = cur
				continue
			}
			dest := convert.UniquePath(filepath.Join(dir, "Sent"), name)
			if os.Rename(filepath.Join(dir, name), dest) != nil {
				continue // locked; retry next tick
			}
			delete(prev, name)
			sv.addFile(dest, info.Size(), "laptop")
		}
		for n := range prev {
			if !seen[n] {
				delete(prev, n)
			}
		}
	}
}
