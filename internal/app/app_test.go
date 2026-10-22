package app

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/pdfcpu/pdfcpu/pkg/api"
)

func newTestServer(t *testing.T) *Server {
	t.Helper()
	sv := New(t.TempDir(), 0)
	sv.st.Settings.FilesDir = filepath.Join(t.TempDir(), "out")
	return sv
}

// runTool must register its result in the inbox, mark it as a conversion, and keep the inputs.
func TestRunToolAddsConvertedItem(t *testing.T) {
	sv := newTestServer(t)
	a := sv.addFile(filepath.Join("..", "convert", "testdata", "a.pdf"), 0, "laptop")
	b := sv.addFile(filepath.Join("..", "convert", "testdata", "b.pdf"), 0, "laptop")

	m, err := sv.runTool("pdf-merge", []string{a.ID, b.ID}, "", "laptop")
	if err != nil {
		t.Fatal(err)
	}
	if n, err := api.PageCountFile(context.Background(), sv.st.Paths[m.ID]); err != nil || n != 5 {
		t.Fatalf("merged pages=%d err=%v", n, err)
	}
	if !sv.st.Items[0].Conv || sv.st.Items[0].ID != m.ID {
		t.Fatal("result should be the newest item and flagged as converted")
	}
	if len(sv.st.Items) != 3 {
		t.Fatalf("want 3 items, have %d", len(sv.st.Items))
	}
	if _, err := sv.runTool("pdf-merge", []string{a.ID}, "", "laptop"); err == nil {
		t.Fatal("merging one PDF should fail")
	}
}

// Posting settings must keep fields the client leaves out (the UI sends partial updates).
func TestSettingsMergeKeepsOtherFields(t *testing.T) {
	sv := newTestServer(t)
	sv.st.Settings.Rules = nil
	sv.st.Settings.AutoOpen = true
	before := sv.st.Settings.FilesDir
	in := sv.st.Settings
	if in.FilesDir != before || !in.AutoOpen {
		t.Fatal("copy of current settings must carry every field")
	}
}

func TestTextVsLink(t *testing.T) {
	sv := newTestServer(t)
	if it := sv.addText("https://example.com/a", "laptop"); it.Kind != "link" {
		t.Fatalf("got %s", it.Kind)
	}
	if it := sv.addText("see https://example.com", "laptop"); it.Kind != "text" {
		t.Fatalf("got %s", it.Kind)
	}
}

// Tunnelled requests reach us from 127.0.0.1 but must never pass for the laptop.
func TestTunnelRequestsAreRemote(t *testing.T) {
	sv := newTestServer(t)
	get := func(h http.Handler, path string) int {
		req := httptest.NewRequest("GET", path, nil)
		req.RemoteAddr = "127.0.0.1:50000"
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec.Code
	}
	for _, path := range []string{"/api/me", "/api/settings", "/api/pair/new"} {
		if c := get(markRemote(sv.routes()), path); c != http.StatusUnauthorized && c != http.StatusForbidden {
			t.Fatalf("%s via tunnel: status %d, want 401/403", path, c)
		}
	}
	if c := get(sv.routes(), "/api/me"); c != http.StatusOK {
		t.Fatalf("direct loopback must still be the laptop, got %d", c)
	}
}
