package setup

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

// Origin records where the manifest actually came from, so the UI can tell the
// user whether they are looking at the published catalog or a local fallback.
type Origin int

const (
	// OriginEmbedded is the manifest compiled into this binary.
	OriginEmbedded Origin = iota
	// OriginCache is the last manifest successfully fetched.
	OriginCache
	// OriginRemote is a manifest fetched during this run.
	OriginRemote
)

// String renders the origin for messages.
func (o Origin) String() string {
	switch o {
	case OriginRemote:
		return "remote"
	case OriginCache:
		return "cache"
	default:
		return "embedded"
	}
}

// maxManifestBytes bounds what will be read from the network, so a hostile or
// broken endpoint cannot exhaust memory.
const maxManifestBytes = 1 << 20 // 1 MiB

// Source resolves the manifest, preferring the published document and falling
// back to what is available locally.
//
// The order is deliberate (design §5.3 addendum): remote first so a wrong
// package id can be corrected without shipping a new binary; then the last
// good cached copy; then the embedded document, which always works. Resolution
// never fails — the worst case is an older but valid manifest.
type Source struct {
	// URL is the published manifest. Empty disables remote fetching.
	URL string
	// Embedded is the manifest compiled into the binary. Required.
	Embedded []byte
	// CachePath is where a successful fetch is stored.
	CachePath string
	// Client performs the fetch. Defaults to a client bounded by Timeout.
	Client *http.Client
	// Timeout bounds the fetch. Defaults to 5 seconds — setup must not hang on
	// a slow network when a perfectly good local copy exists.
	Timeout time.Duration
}

// Load resolves the manifest and reports where it came from.
func (s Source) Load(ctx context.Context) (Manifest, Origin, error) {
	if s.URL != "" {
		if data, err := s.fetch(ctx); err == nil {
			if m, err := ParseManifest(data); err == nil {
				s.writeCache(data)
				return m, OriginRemote, nil
			}
			// A published manifest that does not parse is not usable. Fall
			// through rather than failing: a stale valid catalog beats none.
		}
	}

	if s.CachePath != "" {
		if data, err := os.ReadFile(s.CachePath); err == nil {
			if m, err := ParseManifest(data); err == nil {
				return m, OriginCache, nil
			}
		}
	}

	m, err := ParseManifest(s.Embedded)
	if err != nil {
		// The embedded manifest is verified by a test at build time, so this
		// is unreachable in a correctly built binary.
		return Manifest{}, OriginEmbedded, fmt.Errorf("embedded manifest is unusable: %w", err)
	}
	return m, OriginEmbedded, nil
}

// fetch downloads the published manifest.
func (s Source) fetch(ctx context.Context) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, s.timeout())
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.URL, nil)
	if err != nil {
		return nil, err
	}

	resp, err := s.client().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("manifest fetch returned %s", resp.Status)
	}
	return io.ReadAll(io.LimitReader(resp.Body, maxManifestBytes))
}

// writeCache stores a successful fetch, best effort: a cache that cannot be
// written is not a reason to fail a setup run.
func (s Source) writeCache(data []byte) {
	if s.CachePath == "" {
		return
	}
	if err := os.MkdirAll(filepath.Dir(s.CachePath), 0o755); err != nil {
		return
	}
	_ = writeFileAtomic(s.CachePath, data)
}

func (s Source) timeout() time.Duration {
	if s.Timeout <= 0 {
		return 5 * time.Second
	}
	return s.Timeout
}

func (s Source) client() *http.Client {
	if s.Client != nil {
		return s.Client
	}
	return &http.Client{Timeout: s.timeout()}
}

// DefaultCachePath returns ~/.atelier/manifest-cache.yaml.
func DefaultCachePath() string { return userPath(os.UserHomeDir, ".atelier", "manifest-cache.yaml") }
