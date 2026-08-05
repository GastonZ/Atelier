package setup

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// sha256Of returns the lowercase hex digest of data. Every content check in
// this package goes through it so they cannot drift apart.
func sha256Of(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// Block markers delimiting Atelier-managed guidance inside a file the user also
// owns. Everything between them is ours to rewrite; everything outside is
// theirs and is never touched.
const (
	blockBegin = "<!-- BEGIN dragon-atelier -->"
	blockEnd   = "<!-- END dragon-atelier -->"
)

// InstructionsWriter installs guidance into a tool's always-on instructions
// file (~/.claude/CLAUDE.md, ~/.codex/AGENTS.md).
//
// These files usually already exist and usually matter enormously to whoever
// wrote them — on the maintainer's own machine, that file is a large personal
// configuration. So writing is additive and reversible:
//
//   - existing content is preserved verbatim, above and below our block;
//   - re-running replaces only the block, so setup is idempotent;
//   - the file is backed up before the first modification;
//   - removal takes the block out and leaves the rest exactly as it was.
type InstructionsWriter struct {
	// Payloads holds the config content, rooted at manifest paths.
	Payloads FSReader
	// HomeDir is the base for a tool's home-relative instructions path.
	HomeDir string
	// BackupDir receives a copy of any file before it is first modified.
	BackupDir string
}

// FSReader is the subset of fs.FS this writer needs.
type FSReader interface {
	ReadFile(name string) ([]byte, error)
}

// fsReaderFunc adapts a function to FSReader.
type fsReaderFunc func(string) ([]byte, error)

// ReadFile implements FSReader.
func (f fsReaderFunc) ReadFile(name string) ([]byte, error) { return f(name) }

// ReaderFor adapts any fs.FS to FSReader.
func ReaderFor(fsys fs.FS) FSReader {
	return fsReaderFunc(func(name string) ([]byte, error) { return fs.ReadFile(fsys, name) })
}

// UserOwned reports whether a tool's instructions file already holds content
// Atelier did not write.
//
// An instructions file is not a blank slate. Someone who has been using an
// assistant seriously has a personal configuration in there — sometimes a large
// one, with rules that took a long time to get right. Dropping a second,
// simpler set of instructions beside it does not destroy anything, but it does
// hand the assistant two manuals that disagree, which is its own kind of
// damage.
//
// So the ownership rule that governs skills governs this too: if it is there
// and we did not put it there, we leave it alone and say so.
func (w InstructionsWriter) UserOwned(tool Tool) bool {
	if tool.Instructions == "" || w.HomeDir == "" {
		return false
	}
	target := filepath.Join(w.HomeDir, filepath.FromSlash(tool.Instructions))

	data, err := os.ReadFile(target)
	if err != nil {
		return false // absent: nothing of theirs to protect
	}
	if strings.Contains(string(data), blockBegin) {
		return false // ours already: updating it is safe
	}
	return strings.TrimSpace(string(data)) != ""
}

// Install writes cfg into the instructions file of tool.
func (w InstructionsWriter) Install(tool Tool, cfg Config) error {
	if tool.Instructions == "" {
		return fmt.Errorf("tool %q declares no instructions file", tool.ID)
	}
	if w.HomeDir == "" {
		return fmt.Errorf("no home directory configured")
	}

	data, err := w.Payloads.ReadFile(cfg.Path)
	if err != nil {
		return fmt.Errorf("read config %q: %w", cfg.ID, err)
	}
	if err := verifyChecksum(data, cfg.SHA256, cfg.ID); err != nil {
		return err
	}

	target := filepath.Join(w.HomeDir, filepath.FromSlash(tool.Instructions))

	existing, err := os.ReadFile(target)
	if err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("read %s: %w", target, err)
	}
	if err == nil {
		if err := backupFile(target, w.BackupDir); err != nil {
			return err
		}
	}

	updated := replaceBlock(string(existing), string(data))

	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return fmt.Errorf("create %s: %w", filepath.Dir(target), err)
	}
	return writeFileAtomic(target, []byte(updated))
}

// Remove takes Atelier's block out of a tool's instructions file, leaving
// everything the user wrote untouched.
func (w InstructionsWriter) Remove(tool Tool) error {
	if tool.Instructions == "" || w.HomeDir == "" {
		return nil
	}
	target := filepath.Join(w.HomeDir, filepath.FromSlash(tool.Instructions))

	existing, err := os.ReadFile(target)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return fmt.Errorf("read %s: %w", target, err)
	}

	before, after, found := splitBlock(string(existing))
	if !found {
		return nil
	}
	return writeFileAtomic(target, []byte(strings.TrimRight(before+after, "\n")+"\n"))
}

// replaceBlock swaps the managed block for body, appending it when absent.
func replaceBlock(existing, body string) string {
	block := blockBegin + "\n" + strings.TrimRight(body, "\n") + "\n" + blockEnd + "\n"

	before, after, found := splitBlock(existing)
	if found {
		return before + block + strings.TrimLeft(after, "\n")
	}

	if strings.TrimSpace(existing) == "" {
		return block
	}
	return strings.TrimRight(existing, "\n") + "\n\n" + block
}

// splitBlock returns the text before and after the managed block.
func splitBlock(s string) (before, after string, found bool) {
	start := strings.Index(s, blockBegin)
	if start == -1 {
		return s, "", false
	}
	end := strings.Index(s[start:], blockEnd)
	if end == -1 {
		// An opening marker with no close means a previous write was
		// interrupted. Treat everything from the marker on as ours.
		return s[:start], "", true
	}
	return s[:start], s[start+end+len(blockEnd):], true
}

// verifyChecksum refuses content that is not what the manifest promised.
func verifyChecksum(data []byte, want, id string) error {
	got := sha256Of(data)
	if got != want {
		return fmt.Errorf("checksum mismatch for %q: manifest says %s, payload is %s", id, want, got)
	}
	return nil
}

// backupFile copies path into dir before it is modified.
func backupFile(path, dir string) error {
	if dir == "" {
		return fmt.Errorf("refusing to modify %s with no backup directory configured", path)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return fmt.Errorf("read %s for backup: %w", path, err)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("create backup directory: %w", err)
	}
	dest := filepath.Join(dir, filepath.Base(path))
	if err := os.WriteFile(dest, data, 0o644); err != nil {
		return fmt.Errorf("write backup: %w", err)
	}
	return nil
}
