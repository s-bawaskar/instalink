package app

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"time"

	"instalink/internal/convert"
)

// Item is one entry in the shared inbox: a link, a piece of text, or a file.
type Item struct {
	ID   string `json:"id"`
	Kind string `json:"kind"` // link | text | file
	Text string `json:"text,omitempty"`
	Name string `json:"name,omitempty"`
	Size int64  `json:"size,omitempty"`
	From string `json:"from"`
	Time int64  `json:"time"`
	Conv bool   `json:"conv,omitempty"` // produced by a conversion
}

// Note is a synced note; Version increases on every accepted edit (see the conflict-copy logic in notes.go).
type Note struct {
	ID      string `json:"id"`
	Title   string `json:"title"`
	Body    string `json:"body"`
	Version int    `json:"version"`
	Updated int64  `json:"updated"`
}

// Settings are the PC-side preferences, edited from the Devices tab and the tray menu.
type Settings struct {
	FilesDir string           `json:"filesDir"` // where received/converted files are saved
	WatchDir string           `json:"watchDir"` // anything dropped here is sent to the phone
	AutoOpen bool             `json:"autoOpen"` // open links from the phone on this PC
	ClipSync bool             `json:"clipSync"` // mirror clipboard text between devices
	AutoJPG  bool             `json:"autoJpg"`  // convert HEIC photos from the phone to JPG on arrival
	Presets  []convert.Preset `json:"presets"`  // user-defined quality/size presets
	Rules    []Rule           `json:"rules"`    // auto-convert folders
}

// Store is the persisted state (state.json) plus the in-memory bits (pairing codes, live subscribers).
// Every field is guarded by mu.
type Store struct {
	mu        sync.Mutex
	dir       string
	Tokens    map[string]string `json:"tokens"` // device token -> device name
	Items     []Item            `json:"items"`
	Paths     map[string]string `json:"paths"` // file item id -> absolute path on this PC
	Notes     map[string]*Note  `json:"notes"`
	Settings  Settings          `json:"settings"`
	pairing   map[string]time.Time
	subs      map[chan string]bool
	localSubs int // open windows on this PC (SSE streams from loopback)
}

func newID() string {
	b := make([]byte, 8)
	rand.Read(b)
	return hex.EncodeToString(b)
}

func (s *Store) path() string { return filepath.Join(s.dir, "state.json") }

func (s *Store) load() {
	if b, err := os.ReadFile(s.path()); err == nil {
		json.Unmarshal(b, s)
	}
	if s.Tokens == nil {
		s.Tokens = map[string]string{}
	}
	if s.Notes == nil {
		s.Notes = map[string]*Note{}
	}
	if s.Paths == nil {
		s.Paths = map[string]string{}
	}
	home, _ := os.UserHomeDir()
	if s.Settings.FilesDir == "" {
		s.Settings.FilesDir = filepath.Join(home, "Downloads", "Instalink")
	}
	if s.Settings.WatchDir == "" {
		s.Settings.WatchDir = filepath.Join(home, "Instalink", "Send")
	}
}

// save must be called with s.mu held.
func (s *Store) save() {
	b, _ := json.MarshalIndent(s, "", " ")
	tmp := s.path() + ".tmp"
	if os.WriteFile(tmp, b, 0o600) == nil {
		os.Rename(tmp, s.path())
	}
}

// broadcast must be called with s.mu held.
func (s *Store) broadcast(typ string, v any) {
	b, _ := json.Marshal(map[string]any{"type": typ, "data": v})
	for ch := range s.subs {
		select {
		case ch <- string(b):
		default:
		}
	}
}
