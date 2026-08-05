package setup

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// remoteManifest differs from the embedded one so tests can tell them apart.
const remoteManifest = `
schema_version: 1
tools:
  - id: claude-code
    label: Claude Code (remote)
    detect: { command: claude, args: ["--version"] }
    install: { winget: Anthropic.ClaudeCode }
packs:
  - id: creator
    label: Creator
    tools: [claude-code]
`

const embeddedManifest = `
schema_version: 1
tools:
  - id: claude-code
    label: Claude Code (embedded)
    detect: { command: claude, args: ["--version"] }
    install: { winget: Anthropic.ClaudeCode }
packs:
  - id: creator
    label: Creator
    tools: [claude-code]
`

func serving(t *testing.T, status int, body string) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestSource_PrefersRemote(t *testing.T) {
	srv := serving(t, http.StatusOK, remoteManifest)
	cache := filepath.Join(t.TempDir(), "manifest-cache.yaml")

	src := Source{URL: srv.URL, Embedded: []byte(embeddedManifest), CachePath: cache}
	m, origin, err := src.Load(context.Background())
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}

	if origin != OriginRemote {
		t.Errorf("origin = %v, want remote", origin)
	}
	tool, _ := m.Tool("claude-code")
	if tool.Label != "Claude Code (remote)" {
		t.Errorf("label = %q, want the remote document", tool.Label)
	}

	if _, err := os.Stat(cache); err != nil {
		t.Errorf("a successful fetch was not cached: %v", err)
	}
}

func TestSource_FallsBackToCacheWhenOffline(t *testing.T) {
	cache := filepath.Join(t.TempDir(), "manifest-cache.yaml")
	if err := os.WriteFile(cache, []byte(remoteManifest), 0o644); err != nil {
		t.Fatal(err)
	}

	// An unroutable URL stands in for "no network".
	src := Source{
		URL:       "http://127.0.0.1:1/manifest.yaml",
		Embedded:  []byte(embeddedManifest),
		CachePath: cache,
		Timeout:   50 * time.Millisecond,
	}

	m, origin, err := src.Load(context.Background())
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if origin != OriginCache {
		t.Errorf("origin = %v, want cache", origin)
	}
	tool, _ := m.Tool("claude-code")
	if tool.Label != "Claude Code (remote)" {
		t.Errorf("label = %q, want the cached document", tool.Label)
	}
}

func TestSource_FallsBackToEmbedded(t *testing.T) {
	src := Source{
		URL:      "http://127.0.0.1:1/manifest.yaml",
		Embedded: []byte(embeddedManifest),
		Timeout:  50 * time.Millisecond,
	}

	m, origin, err := src.Load(context.Background())
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if origin != OriginEmbedded {
		t.Errorf("origin = %v, want embedded", origin)
	}
	tool, _ := m.Tool("claude-code")
	if tool.Label != "Claude Code (embedded)" {
		t.Errorf("label = %q, want the embedded document", tool.Label)
	}
}

// TestSource_UnparseableRemoteFallsBack pins that a broken published manifest
// degrades to a valid local one instead of breaking setup for everybody.
func TestSource_UnparseableRemoteFallsBack(t *testing.T) {
	srv := serving(t, http.StatusOK, "schema_version: 1\ntools: [{{{")

	src := Source{URL: srv.URL, Embedded: []byte(embeddedManifest)}
	m, origin, err := src.Load(context.Background())
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if origin != OriginEmbedded {
		t.Errorf("origin = %v, want embedded", origin)
	}
	if _, ok := m.Pack("creator"); !ok {
		t.Error("fell back to a manifest without the creator pack")
	}
}

func TestSource_HTTPErrorFallsBack(t *testing.T) {
	srv := serving(t, http.StatusNotFound, "nope")

	src := Source{URL: srv.URL, Embedded: []byte(embeddedManifest)}
	_, origin, err := src.Load(context.Background())
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if origin != OriginEmbedded {
		t.Errorf("origin = %v, want embedded on a 404", origin)
	}
}

func TestSource_CorruptCacheFallsBackToEmbedded(t *testing.T) {
	cache := filepath.Join(t.TempDir(), "manifest-cache.yaml")
	if err := os.WriteFile(cache, []byte("{{{ not yaml"), 0o644); err != nil {
		t.Fatal(err)
	}

	src := Source{Embedded: []byte(embeddedManifest), CachePath: cache}
	_, origin, err := src.Load(context.Background())
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if origin != OriginEmbedded {
		t.Errorf("origin = %v, want embedded when the cache is corrupt", origin)
	}
}

func TestSource_NoURLSkipsNetwork(t *testing.T) {
	src := Source{Embedded: []byte(embeddedManifest)}
	_, origin, err := src.Load(context.Background())
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if origin != OriginEmbedded {
		t.Errorf("origin = %v, want embedded", origin)
	}
}

func TestSource_UnusableEmbeddedIsAnError(t *testing.T) {
	src := Source{Embedded: []byte("schema_version: 99")}
	if _, _, err := src.Load(context.Background()); err == nil {
		t.Fatal("Load() error = nil with an unusable embedded manifest, want an error")
	}
}

func TestOrigin_String(t *testing.T) {
	tests := map[Origin]string{
		OriginRemote:   "remote",
		OriginCache:    "cache",
		OriginEmbedded: "embedded",
	}
	for o, want := range tests {
		if got := o.String(); got != want {
			t.Errorf("Origin(%d).String() = %q, want %q", o, got, want)
		}
	}
}
