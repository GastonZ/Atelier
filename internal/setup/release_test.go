package setup

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const engramBinaryBody = "MZ fake engram executable"

// zipWith builds an in-memory zip holding one file.
func zipWith(t *testing.T, name, body string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, err := zw.Create(name)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write([]byte(body)); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func sha256Hex(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// releaseServer serves a fake GitHub release. checksumOverride, when non-empty,
// replaces the published digest so tampering can be simulated.
func releaseServer(t *testing.T, archive []byte, assetName, checksumOverride string) *httptest.Server {
	t.Helper()

	digest := sha256Hex(archive)
	if checksumOverride != "" {
		digest = checksumOverride
	}
	checksums := fmt.Sprintf("%s  %s\nffff  other_file.tar.gz\n", digest, assetName)

	mux := http.NewServeMux()
	mux.HandleFunc("/repos/", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"tag_name":"v1.20.0"}`))
	})
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, assetName):
			_, _ = w.Write(archive)
		case strings.HasSuffix(r.URL.Path, "checksums.txt"):
			_, _ = w.Write([]byte(checksums))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	})

	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

func engramRelease() GitHubRelease {
	return GitHubRelease{
		Repo:      "Gentleman-Programming/engram",
		Asset:     "engram_{version}_windows_amd64.zip",
		Checksums: "checksums.txt",
		Binary:    "engram.exe",
	}
}

func fetcherFor(srv *httptest.Server) *ReleaseFetcher {
	f := NewReleaseFetcher()
	f.APIBase = srv.URL
	f.DownloadBase = srv.URL
	return f
}

func TestReleaseFetcher_LatestVersion(t *testing.T) {
	srv := releaseServer(t, nil, "none", "")

	got, err := fetcherFor(srv).LatestVersion(context.Background(), "Gentleman-Programming/engram")
	if err != nil {
		t.Fatalf("LatestVersion() error = %v", err)
	}
	if got != "1.20.0" {
		t.Errorf("LatestVersion() = %q, want %q with the leading v stripped", got, "1.20.0")
	}
}

func TestReleaseFetcher_Fetch(t *testing.T) {
	archive := zipWith(t, "engram.exe", engramBinaryBody)
	srv := releaseServer(t, archive, "engram_1.20.0_windows_amd64.zip", "")
	dest := filepath.Join(t.TempDir(), "bin", "engram.exe")

	version, err := fetcherFor(srv).Fetch(context.Background(), engramRelease(), dest)
	if err != nil {
		t.Fatalf("Fetch() error = %v", err)
	}
	if version != "1.20.0" {
		t.Errorf("Fetch() version = %q, want 1.20.0", version)
	}

	got, err := os.ReadFile(dest)
	if err != nil {
		t.Fatalf("binary was not written: %v", err)
	}
	if string(got) != engramBinaryBody {
		t.Errorf("written binary = %q, want the archive contents", got)
	}
}

// TestReleaseFetcher_RefusesTamperedAsset is the integrity guard. A download
// whose digest does not match the published checksum must never be written —
// this is the one place Atelier puts a foreign executable on someone's machine.
func TestReleaseFetcher_RefusesTamperedAsset(t *testing.T) {
	archive := zipWith(t, "engram.exe", engramBinaryBody)
	tampered := sha256Hex([]byte("something else entirely"))
	srv := releaseServer(t, archive, "engram_1.20.0_windows_amd64.zip", tampered)
	dest := filepath.Join(t.TempDir(), "bin", "engram.exe")

	_, err := fetcherFor(srv).Fetch(context.Background(), engramRelease(), dest)
	if err == nil {
		t.Fatal("Fetch() error = nil for a checksum mismatch, want an error")
	}
	if !strings.Contains(err.Error(), "checksum mismatch") {
		t.Errorf("error = %q, want it to name the checksum mismatch", err)
	}
	if _, statErr := os.Stat(dest); statErr == nil {
		t.Fatal("a binary failing checksum verification was written to disk")
	}
}

// TestReleaseFetcher_RefusesUnlistedAsset covers the subtler case: the asset
// downloads fine but is absent from the checksums file, so nothing vouches for
// it. Installing it anyway would make the whole verification decorative.
func TestReleaseFetcher_RefusesUnlistedAsset(t *testing.T) {
	archive := zipWith(t, "engram.exe", engramBinaryBody)

	mux := http.NewServeMux()
	mux.HandleFunc("/repos/", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"tag_name":"v1.20.0"}`))
	})
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "checksums.txt") {
			_, _ = w.Write([]byte("aaaa  a_completely_different_file.zip\n"))
			return
		}
		_, _ = w.Write(archive)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	f := NewReleaseFetcher()
	f.APIBase, f.DownloadBase = srv.URL, srv.URL
	dest := filepath.Join(t.TempDir(), "engram.exe")

	_, err := f.Fetch(context.Background(), engramRelease(), dest)
	if err == nil {
		t.Fatal("Fetch() error = nil for an unlisted asset, want a refusal")
	}
	if !strings.Contains(err.Error(), "not listed") {
		t.Errorf("error = %q, want it to say the asset is not listed", err)
	}
}

func TestReleaseFetcher_MissingBinaryInArchive(t *testing.T) {
	archive := zipWith(t, "README.md", "not a binary")
	srv := releaseServer(t, archive, "engram_1.20.0_windows_amd64.zip", "")
	dest := filepath.Join(t.TempDir(), "engram.exe")

	_, err := fetcherFor(srv).Fetch(context.Background(), engramRelease(), dest)
	if err == nil || !strings.Contains(err.Error(), "does not contain") {
		t.Fatalf("Fetch() error = %v, want a missing-binary error", err)
	}
}

func TestReleaseFetcher_ReleaseNotFound(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}))
	t.Cleanup(srv.Close)

	f := NewReleaseFetcher()
	f.APIBase, f.DownloadBase = srv.URL, srv.URL

	if _, err := f.LatestVersion(context.Background(), "ghost/repo"); err == nil {
		t.Fatal("LatestVersion() error = nil for a 404, want an error")
	}
}

func TestChecksumFor(t *testing.T) {
	valid := sha256Hex([]byte("x"))
	contents := fmt.Sprintf("%s  engram_1.20.0_windows_amd64.zip\n%s *engram_1.20.0_linux_amd64.tar.gz\n",
		valid, valid)

	t.Run("finds the asset", func(t *testing.T) {
		got, ok := checksumFor(contents, "engram_1.20.0_windows_amd64.zip")
		if !ok || got != valid {
			t.Errorf("checksumFor() = %q, %v, want %q, true", got, ok, valid)
		}
	})

	t.Run("handles the binary-mode asterisk", func(t *testing.T) {
		if _, ok := checksumFor(contents, "engram_1.20.0_linux_amd64.tar.gz"); !ok {
			t.Error("checksumFor() ok = false for an entry marked with *, want true")
		}
	})

	t.Run("missing asset", func(t *testing.T) {
		if _, ok := checksumFor(contents, "ghost.zip"); ok {
			t.Error("checksumFor() ok = true for an absent asset, want false")
		}
	})

	t.Run("rejects a malformed digest", func(t *testing.T) {
		if _, ok := checksumFor("nothex  engram.zip", "engram.zip"); ok {
			t.Error("checksumFor() accepted a digest that is not sha256")
		}
	})
}

// TestExtractFromZip_IgnoresTraversalEntries guards the archive-traversal case.
func TestExtractFromZip_IgnoresTraversalEntries(t *testing.T) {
	archive := zipWith(t, "../../evil.exe", "payload")

	if _, err := extractFromZip(archive, "evil.exe"); err == nil {
		t.Fatal("extractFromZip() returned an entry whose path escapes the archive")
	}
}

func TestValidateRelease(t *testing.T) {
	tests := []struct {
		name    string
		release *GitHubRelease
		wantErr bool
	}{
		{"nil is fine", nil, false},
		{"valid", &GitHubRelease{Repo: "a/b", Asset: "x_{version}.zip", Checksums: "c.txt", Binary: "x.exe"}, false},
		{"no owner", &GitHubRelease{Repo: "/b", Asset: "a", Checksums: "c", Binary: "d"}, true},
		{"three segments", &GitHubRelease{Repo: "a/b/c", Asset: "a", Checksums: "c", Binary: "d"}, true},
		{"host injection", &GitHubRelease{Repo: "a@evil.com/b", Asset: "a", Checksums: "c", Binary: "d"}, true},
		{"traversal in repo", &GitHubRelease{Repo: "../../x/b", Asset: "a", Checksums: "c", Binary: "d"}, true},
		{"empty asset", &GitHubRelease{Repo: "a/b", Asset: "", Checksums: "c", Binary: "d"}, true},
		{"absolute binary", &GitHubRelease{Repo: "a/b", Asset: "a", Checksums: "c", Binary: "/etc/passwd"}, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validateRelease(tt.release)
			if tt.wantErr && err == nil {
				t.Error("validateRelease() error = nil, want an error")
			}
			if !tt.wantErr && err != nil {
				t.Errorf("validateRelease() error = %v, want nil", err)
			}
		})
	}
}
