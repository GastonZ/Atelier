package config_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/gastonz/atelier/internal/config"
)

// --- helpers ---

func writeFile(t *testing.T, dir, name, content string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("writeFile: %v", err)
	}
	return path
}

// --- DefaultAtelierConfig ---

func TestDefaultAtelierConfig(t *testing.T) {
	cfg := config.DefaultAtelierConfig()

	if cfg.ActiveWindowMinutes != 15 {
		t.Errorf("ActiveWindowMinutes = %d, want 15", cfg.ActiveWindowMinutes)
	}
	if cfg.PollingIntervalMs != 500 {
		t.Errorf("PollingIntervalMs = %d, want 500", cfg.PollingIntervalMs)
	}
}

// --- Launchers ---

func TestDefaultAtelierConfig_HasDefaultLaunchers(t *testing.T) {
	cfg := config.DefaultAtelierConfig()
	if len(cfg.Launchers) == 0 {
		t.Fatal("DefaultAtelierConfig().Launchers is empty, want default launchers")
	}
	first := cfg.Launchers[0]
	if first.Command != "gentle-shell" || first.Label != "Cruzar el portal · Personal" || len(first.Args) != 0 {
		t.Errorf("first default launcher = %+v, want {Cruzar el portal · Personal gentle-shell []}", first)
	}
}

// S1+S2+S3: defaults are exactly the two Gentle Shell portals, Personal first;
// Claude Code is gone. Personal uses the default home (the user's current,
// personal login); work uses its own --home so the work subscription is only
// used from that profile.
func TestDefaultLaunchers_GentleShellWorkAndPersonal(t *testing.T) {
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatalf("UserHomeDir: %v", err)
	}
	got := config.DefaultLaunchers()
	if len(got) != 2 {
		t.Fatalf("DefaultLaunchers() = %+v, want 2 Gentle Shell profiles", got)
	}
	personal, work := got[0], got[1]
	wantHome := filepath.Join(home, ".gentle-shell", "agent-work")
	if personal.Label != "Cruzar el portal · Personal" || personal.Command != "gentle-shell" || len(personal.Args) != 0 {
		t.Errorf("launcher[0] = %+v, want {Cruzar el portal · Personal gentle-shell []}", personal)
	}
	if work.Label != "Cruzar el portal · Trabajo" || work.Command != "gentle-shell" ||
		len(work.Args) != 2 || work.Args[0] != "--home" || work.Args[1] != wantHome {
		t.Errorf("launcher[1] = %+v, want {Cruzar el portal · Trabajo gentle-shell [--home %s]}", work, wantHome)
	}
	for _, l := range got {
		if l.Command == "claude" {
			t.Errorf("DefaultLaunchers() still contains Claude Code: %+v", l)
		}
	}
}

func TestLoadAtelierConfig_LaunchersAbsent_UsesDefaults(t *testing.T) {
	dir := t.TempDir()
	// File present but with no launchers key → defaults preserved.
	path := writeFile(t, dir, "config.yaml", "active_window_minutes: 30\n")

	cfg, err := config.LoadAtelierConfig(path)
	if err != nil {
		t.Fatalf("LoadAtelierConfig error = %v", err)
	}
	if len(cfg.Launchers) != len(config.DefaultLaunchers()) {
		t.Errorf("Launchers count = %d, want %d (defaults)", len(cfg.Launchers), len(config.DefaultLaunchers()))
	}
}

func TestLoadAtelierConfig_LaunchersOverride(t *testing.T) {
	dir := t.TempDir()
	path := writeFile(t, dir, "config.yaml", `
launchers:
  - { label: "Aider", command: "aider", args: ["--no-auto-commits"] }
`)

	cfg, err := config.LoadAtelierConfig(path)
	if err != nil {
		t.Fatalf("LoadAtelierConfig error = %v", err)
	}
	if len(cfg.Launchers) != 1 {
		t.Fatalf("Launchers count = %d, want 1", len(cfg.Launchers))
	}
	l := cfg.Launchers[0]
	if l.Label != "Aider" || l.Command != "aider" {
		t.Errorf("launcher = %+v, want Aider/aider", l)
	}
	if len(l.Args) != 1 || l.Args[0] != "--no-auto-commits" {
		t.Errorf("launcher args = %v, want [--no-auto-commits]", l.Args)
	}
}

func TestLoadAtelierConfig_EmptyLaunchersList_Respected(t *testing.T) {
	dir := t.TempDir()
	// Explicit empty list → no launchers (user opted out), not defaults.
	path := writeFile(t, dir, "config.yaml", "launchers: []\n")

	cfg, err := config.LoadAtelierConfig(path)
	if err != nil {
		t.Fatalf("LoadAtelierConfig error = %v", err)
	}
	if len(cfg.Launchers) != 0 {
		t.Errorf("Launchers count = %d, want 0 (explicit empty)", len(cfg.Launchers))
	}
}

func TestSaveAtelierConfig_RoundTrip(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "sub", "config.yaml") // sub dir must be created

	want := config.AtelierConfig{
		ActiveWindowMinutes: 42,
		PollingIntervalMs:   750,
		Launchers: []config.Launcher{
			{Label: "Claude Code", Command: "claude"},
			{Label: "Aider", Command: "aider", Args: []string{"--no-auto-commits"}},
		},
	}

	if err := config.SaveAtelierConfig(path, want); err != nil {
		t.Fatalf("SaveAtelierConfig error = %v", err)
	}

	got, err := config.LoadAtelierConfig(path)
	if err != nil {
		t.Fatalf("LoadAtelierConfig error = %v", err)
	}
	if got.ActiveWindowMinutes != 42 || got.PollingIntervalMs != 750 {
		t.Errorf("scalars round-trip = %d/%d, want 42/750", got.ActiveWindowMinutes, got.PollingIntervalMs)
	}
	if len(got.Launchers) != 2 {
		t.Fatalf("Launchers count = %d, want 2", len(got.Launchers))
	}
	if got.Launchers[1].Command != "aider" || len(got.Launchers[1].Args) != 1 {
		t.Errorf("second launcher = %+v, want aider with 1 arg", got.Launchers[1])
	}
}

// --- LoadAtelierConfig ---

func TestLoadAtelierConfig_MissingFile_UsesDefaults(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml") // file does not exist

	cfg, err := config.LoadAtelierConfig(path)

	if err != nil {
		t.Errorf("LoadAtelierConfig(missing) error = %v, want nil", err)
	}
	if cfg.ActiveWindowMinutes != 15 {
		t.Errorf("ActiveWindowMinutes = %d, want 15", cfg.ActiveWindowMinutes)
	}
	if cfg.PollingIntervalMs != 500 {
		t.Errorf("PollingIntervalMs = %d, want 500", cfg.PollingIntervalMs)
	}
}

func TestLoadAtelierConfig_ValidFile_ParsedCorrectly(t *testing.T) {
	dir := t.TempDir()
	path := writeFile(t, dir, "config.yaml", `
active_window_minutes: 30
polling_interval_ms: 1000
`)

	cfg, err := config.LoadAtelierConfig(path)

	if err != nil {
		t.Errorf("LoadAtelierConfig(valid) error = %v, want nil", err)
	}
	if cfg.ActiveWindowMinutes != 30 {
		t.Errorf("ActiveWindowMinutes = %d, want 30", cfg.ActiveWindowMinutes)
	}
	if cfg.PollingIntervalMs != 1000 {
		t.Errorf("PollingIntervalMs = %d, want 1000", cfg.PollingIntervalMs)
	}
}

func TestLoadAtelierConfig_MalformedFile_ReturnsError(t *testing.T) {
	dir := t.TempDir()
	path := writeFile(t, dir, "config.yaml", `
active_window_minutes: [this is: not: valid: yaml
`)

	cfg, err := config.LoadAtelierConfig(path)

	if err == nil {
		t.Error("LoadAtelierConfig(malformed) error = nil, want non-nil error")
	}
	// Even on error, returned struct must carry defaults (caller may choose to use them)
	if cfg.ActiveWindowMinutes != 15 {
		t.Errorf("ActiveWindowMinutes on error = %d, want default 15", cfg.ActiveWindowMinutes)
	}
	if cfg.PollingIntervalMs != 500 {
		t.Errorf("PollingIntervalMs on error = %d, want default 500", cfg.PollingIntervalMs)
	}
}

// --- Table-driven triangulation ---

func TestLoadAtelierConfig_PartialFile_MissingFieldsUseDefaults(t *testing.T) {
	cases := []struct {
		name           string
		yaml           string
		wantWindowMins int
		wantPollingMs  int
	}{
		{
			name:           "only active_window_minutes set",
			yaml:           "active_window_minutes: 45\n",
			wantWindowMins: 45,
			wantPollingMs:  500, // default
		},
		{
			name:           "only polling_interval_ms set",
			yaml:           "polling_interval_ms: 250\n",
			wantWindowMins: 15,  // default
			wantPollingMs:  250,
		},
		{
			name:           "empty file uses all defaults",
			yaml:           "",
			wantWindowMins: 15,
			wantPollingMs:  500,
		},
		{
			name:           "zero values treated as explicit zeros (not defaults)",
			yaml:           "active_window_minutes: 0\npolling_interval_ms: 0\n",
			wantWindowMins: 0,
			wantPollingMs:  0,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			path := writeFile(t, dir, "config.yaml", tc.yaml)

			cfg, err := config.LoadAtelierConfig(path)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if cfg.ActiveWindowMinutes != tc.wantWindowMins {
				t.Errorf("ActiveWindowMinutes = %d, want %d", cfg.ActiveWindowMinutes, tc.wantWindowMins)
			}
			if cfg.PollingIntervalMs != tc.wantPollingMs {
				t.Errorf("PollingIntervalMs = %d, want %d", cfg.PollingIntervalMs, tc.wantPollingMs)
			}
		})
	}
}

// --- ActiveWindow and PollingInterval helpers ---

func TestAtelierConfig_ActiveWindow(t *testing.T) {
	cfg := config.AtelierConfig{ActiveWindowMinutes: 30}
	got := cfg.ActiveWindow()
	const wantNs = int64(30) * 60 * 1_000_000_000 // 30 minutes in nanoseconds
	if int64(got) != wantNs {
		t.Errorf("ActiveWindow() = %v, want %v ns", got, wantNs)
	}
}

func TestAtelierConfig_PollingInterval(t *testing.T) {
	cfg := config.AtelierConfig{PollingIntervalMs: 500}
	got := cfg.PollingInterval()
	const wantNs = int64(500) * 1_000_000 // 500ms in nanoseconds
	if int64(got) != wantNs {
		t.Errorf("PollingInterval() = %v, want %v ns", got, wantNs)
	}
}

// --- LoadAtelierConfig OS error (path is a directory, not a file) ---

func TestLoadAtelierConfig_PathIsDirectory_ReturnsError(t *testing.T) {
	dir := t.TempDir() // pass the directory itself — ReadFile on a dir returns an error

	cfg, err := config.LoadAtelierConfig(dir)

	if err == nil {
		t.Error("LoadAtelierConfig(dir) error = nil, want non-nil error")
	}
	if errors.Is(err, os.ErrNotExist) {
		t.Error("error should NOT be ErrNotExist for a directory path")
	}
	// Defaults must still be returned
	if cfg.ActiveWindowMinutes != 15 {
		t.Errorf("ActiveWindowMinutes = %d, want default 15", cfg.ActiveWindowMinutes)
	}
	if cfg.PollingIntervalMs != 500 {
		t.Errorf("PollingIntervalMs = %d, want default 500", cfg.PollingIntervalMs)
	}
}

// --- DefaultAtelierConfigPath ---

func TestDefaultAtelierConfigPath_ContainsAtelier(t *testing.T) {
	path := config.DefaultAtelierConfigPath()
	if path == "" {
		t.Error("DefaultAtelierConfigPath() = \"\", want non-empty path")
	}
	// Must contain .atelier in the path
	base := filepath.Base(filepath.Dir(path))
	if base != ".atelier" {
		t.Errorf("parent dir = %q, want .atelier", base)
	}
	if filepath.Base(path) != "config.yaml" {
		t.Errorf("filename = %q, want config.yaml", filepath.Base(path))
	}
}

// S2: when the home dir cannot be resolved the work profile is omitted, never
// degraded to a launcher without --home (which would open the personal login).
func TestDefaultLaunchers_HomeUnresolvable_OmitsWork(t *testing.T) {
	t.Setenv("USERPROFILE", "")
	t.Setenv("HOME", "")
	if _, err := os.UserHomeDir(); err == nil {
		t.Skip("home dir still resolvable on this platform")
	}
	got := config.DefaultLaunchers()
	if len(got) != 1 || got[0].Label != "Cruzar el portal · Personal" || len(got[0].Args) != 0 {
		t.Fatalf("DefaultLaunchers() = %+v, want only {Cruzar el portal · Personal gentle-shell []}", got)
	}
}
