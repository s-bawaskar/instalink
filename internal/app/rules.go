package app

import (
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	"instalink/internal/convert"
)

// Rule turns a folder into an auto-converter: anything dropped in is converted with Action
// ("op|arg", matching one of the ops offered for that file), the result goes to <folder>\Converted,
// and the original is filed under <folder>\Done.
type Rule struct {
	ID        string `json:"id"`
	Folder    string `json:"folder"`
	Action    string `json:"action"`
	SendPhone bool   `json:"sendPhone,omitempty"` // also put the result in the inbox
	On        bool   `json:"on"`
}

func (sv *Server) rulesLoop() {
	type sig struct {
		size int64
		mod  time.Time
	}
	prev := map[string]sig{}
	ignored := map[string]bool{} // files no rule can handle; don't retry every tick
	for range time.Tick(3 * time.Second) {
		sv.st.mu.Lock()
		rules := append([]Rule{}, sv.st.Settings.Rules...)
		sv.st.mu.Unlock()
		for _, r := range rules {
			if !r.On || r.Folder == "" {
				continue
			}
			entries, err := os.ReadDir(r.Folder)
			if err != nil {
				continue
			}
			for _, e := range entries {
				name := e.Name()
				low := strings.ToLower(name)
				p := filepath.Join(r.Folder, name)
				if e.IsDir() || strings.HasPrefix(name, ".") || strings.HasPrefix(name, "~") || ignored[p] ||
					convert.InList(filepath.Ext(low), ".tmp", ".crdownload", ".part", ".partial") {
					continue
				}
				info, err := e.Info()
				if err != nil {
					continue
				}
				cur := sig{info.Size(), info.ModTime()}
				if prev[p] != cur { // still being written; wait for one stable tick
					prev[p] = cur
					continue
				}
				delete(prev, p)
				sv.applyRule(r, p, ignored)
			}
		}
	}
}

func (sv *Server) applyRule(r Rule, p string, ignored map[string]bool) {
	var op convert.Op
	found := false
	for _, o := range sv.allOps(p) {
		if o.Op+"|"+o.Arg == r.Action && o.Needs == "" {
			op, found = o, true
			break
		}
	}
	if !found {
		ignored[p] = true // wrong file type for this rule — leave it where it is
		return
	}
	name := filepath.Base(p)
	outs, err := convert.Run(sv.st.dir, op.Op, []string{p}, op.Arg, filepath.Join(r.Folder, "Converted"))
	dest := "Done"
	if err != nil {
		dest = "Failed"
		log.Printf("rule %s: %s: %v", r.Folder, name, err)
		sv.toast("Couldn't convert " + name + ": " + err.Error())
	}
	os.Rename(p, convert.UniquePath(filepath.Join(r.Folder, dest), name))
	if err != nil {
		return
	}
	if r.SendPhone {
		for _, o := range outs {
			if fi, e := os.Stat(o); e == nil {
				sv.markConv(sv.addFile(o, fi.Size(), "laptop").ID)
			}
		}
	}
	sv.toast("Auto-converted " + name + " → " + filepath.Base(outs[0]))
}

// toast shows a short message in every open Instalink window.
func (sv *Server) toast(msg string) {
	sv.st.mu.Lock()
	sv.st.broadcast("toast", msg)
	sv.st.mu.Unlock()
}
