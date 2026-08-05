package setup

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"
)

// maxAssetBytes bounds a downloaded asset. Engram's archive is a few megabytes;
// this leaves generous room without letting a bad response exhaust memory.
const maxAssetBytes = 128 << 20 // 128 MiB

// githubAPI is the API host. It is a constant, not manifest data — a manifest
// names a repository, never a host.
const githubAPI = "https://api.github.com"

// githubDownload is the release download host, likewise fixed.
const githubDownload = "https://github.com"

// ReleaseFetcher downloads and verifies a published GitHub release asset.
//
// Nothing a manifest supplies becomes a host or a command. The manifest names
// "owner/name" plus file names inside the release; the URLs are assembled here.
// The asset is verified against the release's own checksums file before a
// single byte is extracted, so a tampered or truncated download never reaches
// the user's disk as an executable.
type ReleaseFetcher struct {
	Client  *http.Client
	Timeout time.Duration
	// APIBase and DownloadBase exist so tests can point at a local server.
	APIBase      string
	DownloadBase string
}

// NewReleaseFetcher returns a fetcher pointed at github.com.
func NewReleaseFetcher() *ReleaseFetcher {
	return &ReleaseFetcher{
		Timeout:      5 * time.Minute,
		APIBase:      githubAPI,
		DownloadBase: githubDownload,
	}
}

// releaseInfo is the slice of the GitHub release API response we rely on.
type releaseInfo struct {
	TagName string `json:"tag_name"`
}

// LatestVersion resolves the newest release tag, with any leading "v" removed.
func (f *ReleaseFetcher) LatestVersion(ctx context.Context, repo string) (string, error) {
	url := fmt.Sprintf("%s/repos/%s/releases/latest", f.apiBase(), repo)

	body, err := f.get(ctx, url, 1<<20)
	if err != nil {
		return "", fmt.Errorf("resolve latest release of %s: %w", repo, err)
	}

	var info releaseInfo
	if err := json.Unmarshal(body, &info); err != nil {
		return "", fmt.Errorf("parse release info for %s: %w", repo, err)
	}
	if info.TagName == "" {
		return "", fmt.Errorf("%s published a release with no tag", repo)
	}
	return strings.TrimPrefix(info.TagName, "v"), nil
}

// Fetch downloads the release asset, verifies it against the checksums file,
// extracts the requested binary, and writes it to destPath.
func (f *ReleaseFetcher) Fetch(ctx context.Context, r GitHubRelease, destPath string) (string, error) {
	version, err := f.LatestVersion(ctx, r.Repo)
	if err != nil {
		return "", err
	}

	assetName := strings.ReplaceAll(r.Asset, "{version}", version)
	checksumName := strings.ReplaceAll(r.Checksums, "{version}", version)

	asset, err := f.downloadAsset(ctx, r.Repo, version, assetName, maxAssetBytes)
	if err != nil {
		return "", err
	}

	sums, err := f.downloadAsset(ctx, r.Repo, version, checksumName, 1<<20)
	if err != nil {
		return "", fmt.Errorf("download checksums for %s: %w", r.Repo, err)
	}

	want, ok := checksumFor(string(sums), assetName)
	if !ok {
		return "", fmt.Errorf("%s is not listed in %s — refusing to install an unverifiable download",
			assetName, checksumName)
	}

	if got := sha256Of(asset); got != want {
		return "", fmt.Errorf("checksum mismatch for %s:\n  published: %s\n  downloaded: %s",
			assetName, want, got)
	}

	binary, err := extractFromZip(asset, r.Binary)
	if err != nil {
		return "", err
	}

	if err := os.MkdirAll(filepath.Dir(destPath), 0o755); err != nil {
		return "", fmt.Errorf("create %s: %w", filepath.Dir(destPath), err)
	}
	if err := writeFileAtomic(destPath, binary); err != nil {
		return "", err
	}
	if err := os.Chmod(destPath, 0o755); err != nil {
		return "", fmt.Errorf("make %s executable: %w", destPath, err)
	}
	return version, nil
}

// downloadAsset fetches one file from a release.
func (f *ReleaseFetcher) downloadAsset(ctx context.Context, repo, version, name string, limit int64) ([]byte, error) {
	url := fmt.Sprintf("%s/%s/releases/download/v%s/%s", f.downloadBase(), repo, version, name)
	body, err := f.get(ctx, url, limit)
	if err != nil {
		return nil, fmt.Errorf("download %s: %w", name, err)
	}
	return body, nil
}

// get performs a bounded GET.
func (f *ReleaseFetcher) get(ctx context.Context, url string, limit int64) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, f.timeout())
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/octet-stream, application/json")

	resp, err := f.client().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s returned %s", url, resp.Status)
	}
	return io.ReadAll(io.LimitReader(resp.Body, limit))
}

// checksumFor finds the digest for name in a checksums file. The format is the
// sha256sum convention: "<hex>  <filename>" per line.
func checksumFor(contents, name string) (string, bool) {
	for _, line := range strings.Split(contents, "\n") {
		fields := strings.Fields(strings.TrimSpace(line))
		if len(fields) != 2 {
			continue
		}
		digest := fields[0]
		file := strings.TrimPrefix(fields[1], "*") // some tools mark binary mode
		if file == name && isSHA256(digest) {
			return strings.ToLower(digest), true
		}
	}
	return "", false
}

// extractFromZip pulls one file out of a zip archive.
//
// Entry names are matched on their base name and validated before use: a zip
// entry is attacker-influenced data, and an entry called "../../evil.exe" is
// the classic archive traversal. Here nothing is written from the entry path at
// all — the caller supplies the destination — but the guard stays so the
// property survives future edits.
func extractFromZip(archive []byte, want string) ([]byte, error) {
	zr, err := zip.NewReader(bytes.NewReader(archive), int64(len(archive)))
	if err != nil {
		return nil, fmt.Errorf("open archive: %w", err)
	}

	for _, file := range zr.File {
		if strings.Contains(file.Name, "..") || path.IsAbs(file.Name) {
			continue
		}
		if path.Base(file.Name) != path.Base(want) {
			continue
		}

		rc, err := file.Open()
		if err != nil {
			return nil, fmt.Errorf("open %s inside archive: %w", file.Name, err)
		}
		defer rc.Close()

		data, err := io.ReadAll(io.LimitReader(rc, maxAssetBytes))
		if err != nil {
			return nil, fmt.Errorf("read %s from archive: %w", file.Name, err)
		}
		return data, nil
	}
	return nil, fmt.Errorf("archive does not contain %q", want)
}

func (f *ReleaseFetcher) timeout() time.Duration {
	if f.Timeout <= 0 {
		return 5 * time.Minute
	}
	return f.Timeout
}

func (f *ReleaseFetcher) client() *http.Client {
	if f.Client != nil {
		return f.Client
	}
	return &http.Client{Timeout: f.timeout()}
}

func (f *ReleaseFetcher) apiBase() string {
	if f.APIBase != "" {
		return f.APIBase
	}
	return githubAPI
}

func (f *ReleaseFetcher) downloadBase() string {
	if f.DownloadBase != "" {
		return f.DownloadBase
	}
	return githubDownload
}
