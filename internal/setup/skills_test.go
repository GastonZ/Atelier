package setup

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"
)

const payloadBody = "---\nname: demo\n---\n\n# Demo skill\n"

func payloadSum() string {
	sum := sha256.Sum256([]byte(payloadBody))
	return hex.EncodeToString(sum[:])
}

func demoSkill() Skill {
	return Skill{
		ID:     "demo",
		Label:  "Demo",
		Path:   "skills/demo/SKILL.md",
		SHA256: payloadSum(),
	}
}

func newTestInstaller(t *testing.T) (*SkillInstaller, string, string) {
	t.Helper()
	root := t.TempDir()
	skillsDir := filepath.Join(root, "skills")
	backupDir := filepath.Join(root, "backups")

	payloads := fstest.MapFS{
		"skills/demo/SKILL.md": &fstest.MapFile{Data: []byte(payloadBody)},
	}
	return NewSkillInstaller(payloads, skillsDir, backupDir), skillsDir, backupDir
}

func TestSkillInstaller_Install(t *testing.T) {
	si, skillsDir, _ := newTestInstaller(t)

	if err := si.Install(demoSkill()); err != nil {
		t.Fatalf("Install() error = %v", err)
	}

	target := filepath.Join(skillsDir, "demo", "SKILL.md")
	got, err := os.ReadFile(target)
	if err != nil {
		t.Fatalf("skill was not written to %s: %v", target, err)
	}
	if string(got) != payloadBody {
		t.Errorf("written content = %q, want the payload verbatim", got)
	}
}

// TestSkillInstaller_RefusesChecksumMismatch is the content-integrity guard: a
// payload that is not what the manifest promised is never written to disk.
func TestSkillInstaller_RefusesChecksumMismatch(t *testing.T) {
	si, skillsDir, _ := newTestInstaller(t)

	bad := demoSkill()
	bad.SHA256 = "0000000000000000000000000000000000000000000000000000000000000000"

	err := si.Install(bad)
	if err == nil {
		t.Fatal("Install() error = nil for a checksum mismatch, want an error")
	}

	if _, statErr := os.Stat(filepath.Join(skillsDir, "demo", "SKILL.md")); statErr == nil {
		t.Error("a payload failing checksum verification was written to disk anyway")
	}
}

func TestSkillInstaller_MissingPayload(t *testing.T) {
	si, _, _ := newTestInstaller(t)

	missing := demoSkill()
	missing.Path = "skills/ghost/SKILL.md"

	if err := si.Install(missing); err == nil {
		t.Fatal("Install() error = nil for a missing payload, want an error")
	}
}

// TestSkillInstaller_BacksUpBeforeReplacing pins design §7 rule 4.
func TestSkillInstaller_BacksUpBeforeReplacing(t *testing.T) {
	si, skillsDir, backupDir := newTestInstaller(t)

	target := filepath.Join(skillsDir, "demo", "SKILL.md")
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		t.Fatal(err)
	}
	const existing = "the user's own version\n"
	if err := os.WriteFile(target, []byte(existing), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := si.Install(demoSkill()); err != nil {
		t.Fatalf("Install() error = %v", err)
	}

	backed, err := os.ReadFile(filepath.Join(backupDir, "SKILL.md"))
	if err != nil {
		t.Fatalf("no backup was written before replacing an existing file: %v", err)
	}
	if string(backed) != existing {
		t.Errorf("backup content = %q, want the previous file verbatim", backed)
	}
}

func TestSkillInstaller_RefusesToReplaceWithoutBackupDir(t *testing.T) {
	si, skillsDir, _ := newTestInstaller(t)
	si.BackupDir = ""

	target := filepath.Join(skillsDir, "demo", "SKILL.md")
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(target, []byte("mine"), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := si.Install(demoSkill()); err == nil {
		t.Fatal("Install() error = nil with no backup directory, want a refusal")
	}

	got, _ := os.ReadFile(target)
	if string(got) != "mine" {
		t.Error("the existing file was replaced even though no backup could be taken")
	}
}

func TestSkillInstaller_Exists(t *testing.T) {
	si, _, _ := newTestInstaller(t)

	if si.Exists("demo") {
		t.Error("Exists() = true before installing, want false")
	}
	if err := si.Install(demoSkill()); err != nil {
		t.Fatal(err)
	}
	if !si.Exists("demo") {
		t.Error("Exists() = false after installing, want true")
	}
}

func TestSkillInstaller_Remove(t *testing.T) {
	si, _, _ := newTestInstaller(t)
	if err := si.Install(demoSkill()); err != nil {
		t.Fatal(err)
	}

	if err := si.Remove("demo"); err != nil {
		t.Fatalf("Remove() error = %v", err)
	}
	if si.Exists("demo") {
		t.Error("Exists() = true after Remove, want false")
	}
}

// TestSkillInstaller_RemoveRefusesTheSkillsRoot guards against an empty id
// wiping the user's entire skills directory.
func TestSkillInstaller_RemoveRefusesTheSkillsRoot(t *testing.T) {
	si, skillsDir, _ := newTestInstaller(t)
	if err := os.MkdirAll(skillsDir, 0o755); err != nil {
		t.Fatal(err)
	}

	if err := si.Remove(""); err == nil {
		t.Fatal("Remove(\"\") error = nil, want a refusal")
	}
	if _, err := os.Stat(skillsDir); err != nil {
		t.Error("the skills root was removed")
	}
}

func TestUserPath(t *testing.T) {
	got := userPath(func() (string, error) { return `C:\Users\Test`, nil }, ".claude", "skills")
	want := filepath.Join(`C:\Users\Test`, ".claude", "skills")
	if got != want {
		t.Errorf("userPath() = %q, want %q", got, want)
	}
}
