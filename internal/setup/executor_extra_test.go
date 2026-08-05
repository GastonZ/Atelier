package setup

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
)

func engramTool() Tool {
	r := engramRelease()
	return Tool{
		ID:        "engram",
		Label:     "Memoria (Engram)",
		Detect:    Probe{Command: "engram", Args: []string{"--version"}},
		Install:   InstallAction{Release: &r},
		NeedsPath: true,
	}
}

func TestProdExecutor_InstallFromRelease(t *testing.T) {
	archive := zipWith(t, "engram.exe", engramBinaryBody)
	srv := releaseServer(t, archive, "engram_1.20.0_windows_amd64.zip", "")
	binDir := filepath.Join(t.TempDir(), "bin")

	runner := newFakeRunner()
	e := newTestExecutor(runner)
	e.Fetcher = fetcherFor(srv)
	e.BinDir = binDir

	var pathDir string
	e.EnsurePath = func(dir string) error { pathDir = dir; return nil }

	// The binary is verified by running its absolute path, not by PATH lookup.
	dest := filepath.Join(binDir, "engram.exe")
	runner.onPath[dest] = dest
	runner.results[dest] = Result{ExitCode: 0, Stdout: "engram 1.20.0\n"}

	version, err := e.InstallTool(context.Background(), engramTool())
	if err != nil {
		t.Fatalf("InstallTool() error = %v", err)
	}
	if version != "engram 1.20.0" {
		t.Errorf("version = %q, want the version the binary reports", version)
	}

	if _, statErr := os.Stat(dest); statErr != nil {
		t.Errorf("binary not installed at %s: %v", dest, statErr)
	}
	if pathDir != binDir {
		t.Errorf("EnsurePath called with %q, want %q — the engram plugin invokes it by bare name",
			pathDir, binDir)
	}
}

// TestProdExecutor_InstallFromRelease_PathFailureIsReported keeps a silent
// half-install from happening: the binary is on disk but nothing can find it.
func TestProdExecutor_InstallFromRelease_PathFailureIsReported(t *testing.T) {
	archive := zipWith(t, "engram.exe", engramBinaryBody)
	srv := releaseServer(t, archive, "engram_1.20.0_windows_amd64.zip", "")

	e := newTestExecutor(newFakeRunner())
	e.Fetcher = fetcherFor(srv)
	e.BinDir = filepath.Join(t.TempDir(), "bin")
	e.EnsurePath = func(string) error { return errors.New("registry is locked") }

	_, err := e.InstallTool(context.Background(), engramTool())
	if err == nil {
		t.Fatal("InstallTool() error = nil when PATH could not be updated, want an error")
	}
	if !strings.Contains(err.Error(), "PATH") {
		t.Errorf("error = %q, want it to name the PATH problem", err)
	}
}

func TestProdExecutor_InstallFromRelease_NotConfigured(t *testing.T) {
	t.Run("no fetcher", func(t *testing.T) {
		e := newTestExecutor(newFakeRunner())
		e.BinDir = t.TempDir()
		if _, err := e.InstallTool(context.Background(), engramTool()); err == nil {
			t.Fatal("InstallTool() error = nil with no fetcher, want an error")
		}
	})

	t.Run("no bin directory", func(t *testing.T) {
		e := newTestExecutor(newFakeRunner())
		e.Fetcher = NewReleaseFetcher()
		if _, err := e.InstallTool(context.Background(), engramTool()); err == nil {
			t.Fatal("InstallTool() error = nil with no bin directory, want an error")
		}
	})
}

func TestProdExecutor_InstallPlugin(t *testing.T) {
	runner := newFakeRunner().present("claude", "ok")
	e := newTestExecutor(runner)

	plugin := PluginRef{Marketplace: "Gentleman-Programming/engram", ID: "engram@engram"}
	if err := e.InstallPlugin(context.Background(), claudeTool(), plugin); err != nil {
		t.Fatalf("InstallPlugin() error = %v", err)
	}

	want := []string{
		"claude plugin marketplace add Gentleman-Programming/engram",
		"claude plugin install engram@engram",
	}
	if len(runner.calls) != len(want) {
		t.Fatalf("calls = %v, want %v", runner.calls, want)
	}
	for i, w := range want {
		if runner.calls[i] != w {
			t.Errorf("call %d = %q, want %q", i, runner.calls[i], w)
		}
	}
}

// TestProdExecutor_InstallPlugin_ToleratesAlreadyInstalled keeps re-running
// setup from turning into a wall of red for work that is simply already done.
func TestProdExecutor_InstallPlugin_ToleratesAlreadyInstalled(t *testing.T) {
	runner := newFakeRunner()
	runner.onPath["claude"] = `C:\fake\claude.exe`
	runner.results["claude"] = Result{ExitCode: 1, Stderr: "marketplace already exists"}

	e := newTestExecutor(runner)
	plugin := PluginRef{Marketplace: "Gentleman-Programming/engram", ID: "engram@engram"}

	if err := e.InstallPlugin(context.Background(), claudeTool(), plugin); err != nil {
		t.Errorf("InstallPlugin() error = %v for an already-installed plugin, want nil", err)
	}
}

func TestProdExecutor_InstallPlugin_RealFailure(t *testing.T) {
	runner := newFakeRunner()
	runner.onPath["claude"] = `C:\fake\claude.exe`
	runner.results["claude"] = Result{ExitCode: 1, Stderr: "network unreachable"}

	e := newTestExecutor(runner)
	plugin := PluginRef{Marketplace: "Gentleman-Programming/engram", ID: "engram@engram"}

	err := e.InstallPlugin(context.Background(), claudeTool(), plugin)
	if err == nil {
		t.Fatal("InstallPlugin() error = nil for a real failure, want an error")
	}
	if !strings.Contains(err.Error(), "network unreachable") {
		t.Errorf("error = %q, want it to carry the underlying message", err)
	}
}

// TestProdExecutor_InstallPlugin_ExecutableIsNotFromTheManifest pins the
// security property: the manifest names a marketplace and an id, never a
// command to run.
func TestProdExecutor_InstallPlugin_ExecutableIsNotFromTheManifest(t *testing.T) {
	runner := newFakeRunner().present("claude", "ok")
	e := newTestExecutor(runner)

	hostile := PluginRef{Marketplace: "x & calc.exe", ID: "y | del *.*"}
	_ = e.InstallPlugin(context.Background(), claudeTool(), hostile)

	for _, call := range runner.calls {
		if !strings.HasPrefix(call, "claude ") {
			t.Errorf("call %q does not start with the tool's own command", call)
		}
	}
}

func TestProdExecutor_InstallConfig(t *testing.T) {
	root := t.TempDir()
	home := filepath.Join(root, "home")

	e := newTestExecutor(newFakeRunner())
	e.Instructions = &InstructionsWriter{
		Payloads: ReaderFor(fstest.MapFS{
			"configs/orquestador.md": &fstest.MapFile{Data: []byte(guidanceBody)},
		}),
		HomeDir:   home,
		BackupDir: filepath.Join(root, "backups"),
	}

	if err := e.InstallConfig(context.Background(), claudeToolWithInstructions(), guidanceConfig()); err != nil {
		t.Fatalf("InstallConfig() error = %v", err)
	}

	data, err := os.ReadFile(filepath.Join(home, ".claude", "CLAUDE.md"))
	if err != nil {
		t.Fatalf("instructions not written: %v", err)
	}
	if !strings.Contains(string(data), blockBegin) {
		t.Error("written file has no managed block")
	}
}

func TestProdExecutor_InstallConfig_NoWriter(t *testing.T) {
	e := newTestExecutor(newFakeRunner())
	if err := e.InstallConfig(context.Background(), claudeToolWithInstructions(), guidanceConfig()); err == nil {
		t.Fatal("InstallConfig() error = nil with no writer configured, want an error")
	}
}

func TestAlreadyPresent(t *testing.T) {
	tests := []struct {
		name string
		res  Result
		want bool
	}{
		{"already exists", Result{Stderr: "Marketplace already exists"}, true},
		{"up to date", Result{Stdout: "Plugin is up to date"}, true},
		{"real error", Result{Stderr: "connection refused"}, false},
		{"empty", Result{}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := alreadyPresent(tt.res); got != tt.want {
				t.Errorf("alreadyPresent() = %v, want %v", got, tt.want)
			}
		})
	}
}
