package convert

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// UniquePath returns dir\name, or "name (2).ext" etc. if that file already exists. Creates dir.
func UniquePath(dir, name string) string {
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

// AllOps is every conversion offered for a file: formats, tools and presets (built-in plus the user's).
func AllOps(path, dataDir string, user []Preset) []Op {
	ff := FFmpegPath(dataDir) != ""
	return append(OpsFor(path, ff), PresetOps(path, ff, user)...)
}
