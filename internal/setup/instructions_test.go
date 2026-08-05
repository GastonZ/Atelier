package setup

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
)

const guidanceBody = "# Cómo trabajás conmigo\n\nGuardá en memoria cuando importe.\n"

func guidanceConfig() Config {
	return Config{
		ID:     "orquestador",
		Label:  "Memoria y delegación",
		Path:   "configs/orquestador.md",
		SHA256: sha256Of([]byte(guidanceBody)),
	}
}

func claudeToolWithInstructions() Tool {
	t := claudeTool()
	t.Instructions = ".claude/CLAUDE.md"
	return t
}

func newTestWriter(t *testing.T) (InstructionsWriter, string, string) {
	t.Helper()
	root := t.TempDir()
	home := filepath.Join(root, "home")
	backups := filepath.Join(root, "backups")

	w := InstructionsWriter{
		Payloads: ReaderFor(fstest.MapFS{
			"configs/orquestador.md": &fstest.MapFile{Data: []byte(guidanceBody)},
		}),
		HomeDir:   home,
		BackupDir: backups,
	}
	return w, home, backups
}

func readTarget(t *testing.T, home string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(home, ".claude", "CLAUDE.md"))
	if err != nil {
		t.Fatalf("instructions file not written: %v", err)
	}
	return string(data)
}

func TestInstructionsWriter_CreatesFile(t *testing.T) {
	w, home, _ := newTestWriter(t)

	if err := w.Install(claudeToolWithInstructions(), guidanceConfig()); err != nil {
		t.Fatalf("Install() error = %v", err)
	}

	got := readTarget(t, home)
	if !strings.Contains(got, blockBegin) || !strings.Contains(got, blockEnd) {
		t.Error("written file has no managed block markers")
	}
	if !strings.Contains(got, "Guardá en memoria cuando importe.") {
		t.Error("written file does not contain the guidance body")
	}
}

// TestInstructionsWriter_PreservesExistingContent is the rule that protects the
// maintainer's own machine: his CLAUDE.md is a large personal configuration and
// this installer runs against it.
func TestInstructionsWriter_PreservesExistingContent(t *testing.T) {
	w, home, _ := newTestWriter(t)

	target := filepath.Join(home, ".claude", "CLAUDE.md")
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		t.Fatal(err)
	}
	const mine = "# Mis reglas\n\nNunca uses cat, usá bat.\nCommits convencionales.\n"
	if err := os.WriteFile(target, []byte(mine), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := w.Install(claudeToolWithInstructions(), guidanceConfig()); err != nil {
		t.Fatalf("Install() error = %v", err)
	}

	got := readTarget(t, home)
	if !strings.Contains(got, "Nunca uses cat, usá bat.") {
		t.Fatal("the user's own instructions were destroyed")
	}
	if !strings.Contains(got, "Commits convencionales.") {
		t.Fatal("part of the user's instructions was lost")
	}
	if !strings.Contains(got, "Guardá en memoria cuando importe.") {
		t.Error("the guidance was not added")
	}
	if strings.Index(got, "Mis reglas") > strings.Index(got, blockBegin) {
		t.Error("the managed block was inserted above the user's content")
	}
}

func TestInstructionsWriter_IsIdempotent(t *testing.T) {
	w, home, _ := newTestWriter(t)
	tool, cfg := claudeToolWithInstructions(), guidanceConfig()

	for i := 0; i < 3; i++ {
		if err := w.Install(tool, cfg); err != nil {
			t.Fatalf("Install() error = %v", err)
		}
	}

	got := readTarget(t, home)
	if n := strings.Count(got, blockBegin); n != 1 {
		t.Errorf("managed block appears %d times after three installs, want 1", n)
	}
}

// TestInstructionsWriter_ReplacesOnlyItsOwnBlock covers an update: new guidance
// must not disturb a single line the user wrote around it.
func TestInstructionsWriter_ReplacesOnlyItsOwnBlock(t *testing.T) {
	w, home, _ := newTestWriter(t)
	tool := claudeToolWithInstructions()

	if err := w.Install(tool, guidanceConfig()); err != nil {
		t.Fatal(err)
	}

	target := filepath.Join(home, ".claude", "CLAUDE.md")
	current := readTarget(t, home)
	if err := os.WriteFile(target, []byte("# Arriba\n\n"+current+"\n# Abajo\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	const updated = "# Nueva guía\n\nDelegá lo pesado.\n"
	w.Payloads = ReaderFor(fstest.MapFS{
		"configs/orquestador.md": &fstest.MapFile{Data: []byte(updated)},
	})
	newCfg := guidanceConfig()
	newCfg.SHA256 = sha256Of([]byte(updated))

	if err := w.Install(tool, newCfg); err != nil {
		t.Fatalf("Install() error = %v", err)
	}

	got := readTarget(t, home)
	if !strings.Contains(got, "# Arriba") || !strings.Contains(got, "# Abajo") {
		t.Error("content surrounding the managed block was lost on update")
	}
	if strings.Contains(got, "Guardá en memoria cuando importe.") {
		t.Error("the old block body survived the update")
	}
	if !strings.Contains(got, "Delegá lo pesado.") {
		t.Error("the new body was not written")
	}
}

func TestInstructionsWriter_BacksUpBeforeModifying(t *testing.T) {
	w, home, backups := newTestWriter(t)

	target := filepath.Join(home, ".claude", "CLAUDE.md")
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		t.Fatal(err)
	}
	const mine = "# Lo mío\n"
	if err := os.WriteFile(target, []byte(mine), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := w.Install(claudeToolWithInstructions(), guidanceConfig()); err != nil {
		t.Fatal(err)
	}

	got, err := os.ReadFile(filepath.Join(backups, "CLAUDE.md"))
	if err != nil {
		t.Fatalf("no backup taken before modifying an existing file: %v", err)
	}
	if string(got) != mine {
		t.Errorf("backup = %q, want the original verbatim", got)
	}
}

func TestInstructionsWriter_RefusesChecksumMismatch(t *testing.T) {
	w, home, _ := newTestWriter(t)

	bad := guidanceConfig()
	bad.SHA256 = "0000000000000000000000000000000000000000000000000000000000000000"

	if err := w.Install(claudeToolWithInstructions(), bad); err == nil {
		t.Fatal("Install() error = nil for a checksum mismatch, want an error")
	}
	if _, err := os.Stat(filepath.Join(home, ".claude", "CLAUDE.md")); err == nil {
		t.Error("guidance failing checksum verification was written anyway")
	}
}

func TestInstructionsWriter_Remove(t *testing.T) {
	w, home, _ := newTestWriter(t)
	tool := claudeToolWithInstructions()

	target := filepath.Join(home, ".claude", "CLAUDE.md")
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		t.Fatal(err)
	}
	const mine = "# Lo mío\n\nAlgo importante.\n"
	if err := os.WriteFile(target, []byte(mine), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := w.Install(tool, guidanceConfig()); err != nil {
		t.Fatal(err)
	}

	if err := w.Remove(tool); err != nil {
		t.Fatalf("Remove() error = %v", err)
	}

	got := readTarget(t, home)
	if strings.Contains(got, blockBegin) {
		t.Error("the managed block survived Remove")
	}
	if !strings.Contains(got, "Algo importante.") {
		t.Error("Remove destroyed the user's content")
	}
}

func TestInstructionsWriter_RemoveOnMissingFile(t *testing.T) {
	w, _, _ := newTestWriter(t)
	if err := w.Remove(claudeToolWithInstructions()); err != nil {
		t.Errorf("Remove() error = %v for a missing file, want nil", err)
	}
}

func TestInstructionsWriter_ToolWithoutInstructions(t *testing.T) {
	w, _, _ := newTestWriter(t)
	tool := claudeTool() // no Instructions field

	if err := w.Install(tool, guidanceConfig()); err == nil {
		t.Fatal("Install() error = nil for a tool with no instructions file, want an error")
	}
	if err := w.Remove(tool); err != nil {
		t.Errorf("Remove() error = %v, want nil", err)
	}
}

func TestInstructionsWriter_UserOwned(t *testing.T) {
	w, home, _ := newTestWriter(t)
	tool := claudeToolWithInstructions()
	target := filepath.Join(home, ".claude", "CLAUDE.md")

	write := func(body string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(target, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	t.Run("absent file is not user owned", func(t *testing.T) {
		if w.UserOwned(tool) {
			t.Error("UserOwned() = true for a missing file, want false")
		}
	})

	t.Run("empty file is not user owned", func(t *testing.T) {
		write("\n  \n")
		if w.UserOwned(tool) {
			t.Error("UserOwned() = true for a blank file, want false")
		}
	})

	t.Run("their content is user owned", func(t *testing.T) {
		write("# Mis reglas\n\nNunca uses cat, usá bat.\n")
		if !w.UserOwned(tool) {
			t.Error("UserOwned() = false for a file the user wrote, want true")
		}
	})

	t.Run("our own block is not user owned", func(t *testing.T) {
		write("")
		if err := w.Install(tool, guidanceConfig()); err != nil {
			t.Fatal(err)
		}
		if w.UserOwned(tool) {
			t.Error("UserOwned() = true for a file holding only our block, want false")
		}
	})

	t.Run("tool without instructions", func(t *testing.T) {
		if w.UserOwned(claudeTool()) {
			t.Error("UserOwned() = true for a tool with no instructions file, want false")
		}
	})
}

// TestReplaceBlock_UnterminatedMarker covers a write interrupted halfway: the
// file has an opening marker and no close. Treating the rest as ours is the
// safe reading — the alternative is appending a second block forever.
func TestReplaceBlock_UnterminatedMarker(t *testing.T) {
	broken := "# Mío\n\n" + blockBegin + "\nhalf written"

	got := replaceBlock(broken, "nuevo cuerpo")

	if n := strings.Count(got, blockBegin); n != 1 {
		t.Errorf("block markers = %d, want 1", n)
	}
	if !strings.Contains(got, "# Mío") {
		t.Error("user content before the broken marker was lost")
	}
	if strings.Contains(got, "half written") {
		t.Error("the half-written block body survived")
	}
}
