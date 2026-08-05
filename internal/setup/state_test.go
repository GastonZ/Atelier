package setup

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestLoadState_MissingFileIsNotAnError(t *testing.T) {
	path := filepath.Join(t.TempDir(), "installed.json")

	s, err := LoadState(path)
	if err != nil {
		t.Fatalf("LoadState() error = %v, want nil for a missing file", err)
	}
	if s.Installed() {
		t.Error("Installed() = true for a machine that never ran setup, want false")
	}
	if s.SchemaVersion != currentStateSchema {
		t.Errorf("SchemaVersion = %d, want %d", s.SchemaVersion, currentStateSchema)
	}
}

// TestLoadState_CorruptFileIsAnError pins a deliberate choice: a damaged state
// file must not be silently treated as empty. Forgetting what Atelier owns is
// how it would start overwriting the user's own files.
func TestLoadState_CorruptFileIsAnError(t *testing.T) {
	path := filepath.Join(t.TempDir(), "installed.json")
	if err := os.WriteFile(path, []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}

	if _, err := LoadState(path); err == nil {
		t.Fatal("LoadState() error = nil for a corrupt file, want an error")
	}
}

func TestLoadState_UnknownSchemaIsAnError(t *testing.T) {
	path := filepath.Join(t.TempDir(), "installed.json")
	if err := os.WriteFile(path, []byte(`{"schema_version": 99}`), 0o644); err != nil {
		t.Fatal(err)
	}

	if _, err := LoadState(path); err == nil {
		t.Fatal("LoadState() error = nil for an unknown schema, want an error")
	}
}

func TestSaveLoadState_RoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "installed.json")
	at := time.Date(2026, 8, 5, 12, 0, 0, 0, time.UTC)

	want := NewState()
	want.ManifestVersion = "v0.5.0"
	want.Pack = "creator"
	want.RecordTool("claude-code", "2.1.222", at)
	want.RecordSkill("listings", "1111111111111111111111111111111111111111111111111111111111111111", at)

	if err := SaveState(path, want); err != nil {
		t.Fatalf("SaveState() error = %v", err)
	}

	got, err := LoadState(path)
	if err != nil {
		t.Fatalf("LoadState() error = %v", err)
	}

	if got.Pack != "creator" || got.ManifestVersion != "v0.5.0" {
		t.Errorf("round trip lost envelope fields: %+v", got)
	}
	if !got.Installed() {
		t.Error("Installed() = false after a save with entries, want true")
	}

	tool, ok := got.OwnsTool("claude-code")
	if !ok {
		t.Fatal("OwnsTool(claude-code) = false, want true")
	}
	if tool.Version != "2.1.222" {
		t.Errorf("tool version = %q, want 2.1.222", tool.Version)
	}
	if !tool.InstalledAt.Equal(at) {
		t.Errorf("InstalledAt = %v, want %v", tool.InstalledAt, at)
	}

	if _, ok := got.OwnsSkill("listings"); !ok {
		t.Error("OwnsSkill(listings) = false, want true")
	}
	if _, ok := got.OwnsSkill("ghost"); ok {
		t.Error("OwnsSkill(ghost) = true, want false")
	}
}

func TestSaveState_IsAtomic(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "installed.json")

	s := NewState()
	s.RecordTool("node", "v24", time.Now())
	if err := SaveState(path, s); err != nil {
		t.Fatalf("SaveState() error = %v", err)
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if e.Name() != "installed.json" {
			t.Errorf("leftover file %q — the temp file was not cleaned up", e.Name())
		}
	}
}

func TestSaveState_EmptyPath(t *testing.T) {
	if err := SaveState("", NewState()); err == nil {
		t.Fatal("SaveState(\"\") error = nil, want an error")
	}
}

func TestState_RecordUpdatesInPlace(t *testing.T) {
	s := NewState()
	t0 := time.Date(2026, 8, 1, 0, 0, 0, 0, time.UTC)
	t1 := time.Date(2026, 8, 5, 0, 0, 0, 0, time.UTC)

	s.RecordTool("node", "v22", t0)
	s.RecordTool("node", "v24", t1)

	if len(s.Tools) != 1 {
		t.Fatalf("len(Tools) = %d, want 1 — recording twice must update, not append", len(s.Tools))
	}
	if s.Tools[0].Version != "v24" {
		t.Errorf("version = %q, want v24", s.Tools[0].Version)
	}

	s.RecordSkill("listings", "aaa", t0)
	s.RecordSkill("listings", "bbb", t1)
	if len(s.Skills) != 1 {
		t.Fatalf("len(Skills) = %d, want 1", len(s.Skills))
	}
	if s.Skills[0].SHA256 != "bbb" {
		t.Errorf("sha = %q, want bbb", s.Skills[0].SHA256)
	}
}

func TestState_ForgetSkill(t *testing.T) {
	s := NewState()
	s.RecordSkill("a", "1", time.Now())
	s.RecordSkill("b", "2", time.Now())

	s.ForgetSkill("a")

	if _, ok := s.OwnsSkill("a"); ok {
		t.Error("OwnsSkill(a) = true after ForgetSkill, want false")
	}
	if _, ok := s.OwnsSkill("b"); !ok {
		t.Error("ForgetSkill removed the wrong entry")
	}
}

func TestStatePath(t *testing.T) {
	t.Run("resolves under home", func(t *testing.T) {
		got := statePath(func() (string, error) { return `C:\Users\Test`, nil })
		want := filepath.Join(`C:\Users\Test`, ".atelier", "installed.json")
		if got != want {
			t.Errorf("statePath() = %q, want %q", got, want)
		}
	})

	t.Run("empty when home is unavailable", func(t *testing.T) {
		got := statePath(func() (string, error) { return "", errors.New("no home") })
		if got != "" {
			t.Errorf("statePath() = %q, want empty string", got)
		}
	})
}
