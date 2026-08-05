package setup

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gastonz/atelier/internal/config"
)

func claudeTool() Tool {
	return Tool{
		ID:      "claude-code",
		Label:   "Claude Code",
		Detect:  Probe{Command: "claude", Args: []string{"--version"}},
		Install: InstallAction{Winget: "Anthropic.ClaudeCode"},
		Auth: &AuthSpec{
			Login:  Probe{Command: "claude", Args: []string{"auth", "login"}},
			Verify: Probe{Command: "claude", Args: []string{"auth", "status"}},
		},
		Launcher: &LauncherSpec{Label: "Claude Code", Command: "claude"},
	}
}

func newTestExecutor(runner CommandRunner) *ProdExecutor {
	e := NewProdExecutor(runner, nil, "")
	e.AuthPoll = time.Millisecond
	e.AuthTimeout = 20 * time.Millisecond
	e.sleep = func(context.Context, time.Duration) error { return nil }
	return e
}

func TestProdExecutor_InstallTool(t *testing.T) {
	runner := newFakeRunner()
	runner.present("winget", "")
	runner.present("claude", "2.1.222 (Claude Code)")

	version, err := newTestExecutor(runner).InstallTool(context.Background(), claudeTool())
	if err != nil {
		t.Fatalf("InstallTool() error = %v", err)
	}
	if version != "2.1.222 (Claude Code)" {
		t.Errorf("version = %q, want the detected version", version)
	}

	var sawInstall bool
	for _, c := range runner.calls {
		if strings.HasPrefix(c, "winget install --id Anthropic.ClaudeCode") {
			sawInstall = true
		}
	}
	if !sawInstall {
		t.Errorf("calls = %v, want a winget install for the manifest package id", runner.calls)
	}
}

func TestProdExecutor_InstallTool_NonZeroExit(t *testing.T) {
	runner := newFakeRunner()
	runner.onPathButBroken("winget")

	_, err := newTestExecutor(runner).InstallTool(context.Background(), claudeTool())
	if err == nil {
		t.Fatal("InstallTool() error = nil for a failing installer, want an error")
	}
	if !strings.Contains(err.Error(), "exited with code") {
		t.Errorf("error = %q, want it to report the exit code", err)
	}
}

// TestProdExecutor_InstallTool_TrustsDetectionNotExitCode pins a deliberate
// choice: a package manager reporting success is not proof the command works.
func TestProdExecutor_InstallTool_TrustsDetectionNotExitCode(t *testing.T) {
	runner := newFakeRunner()
	runner.present("winget", "") // installer says all good
	// ...but claude never shows up on PATH.

	_, err := newTestExecutor(runner).InstallTool(context.Background(), claudeTool())
	if err == nil {
		t.Fatal("InstallTool() error = nil, want an error when the tool is still undetectable")
	}
	if !strings.Contains(err.Error(), "still not available") {
		t.Errorf("error = %q, want it to say the tool is still unavailable", err)
	}
}

func TestProdExecutor_RegisterLauncher(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	e := newTestExecutor(newFakeRunner())
	e.ConfigPath = path

	if err := e.RegisterLauncher(context.Background(), claudeTool()); err != nil {
		t.Fatalf("RegisterLauncher() error = %v", err)
	}

	cfg, err := config.LoadAtelierConfig(path)
	if err != nil {
		t.Fatalf("LoadAtelierConfig() error = %v", err)
	}

	var found bool
	for _, l := range cfg.Launchers {
		if l.Command == "claude" {
			found = true
		}
	}
	if !found {
		t.Errorf("launchers = %+v, want one for claude", cfg.Launchers)
	}
}

// TestProdExecutor_RegisterLauncher_PreservesUserLaunchers is the §7 merge rule:
// the config is modified, never replaced.
func TestProdExecutor_RegisterLauncher_PreservesUserLaunchers(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")

	existing := config.DefaultAtelierConfig()
	existing.Launchers = []config.Launcher{
		{Label: "Mi editor", Command: "micro-editor", Args: []string{"--fast"}},
	}
	existing.ActiveWindowMinutes = 42
	if err := config.SaveAtelierConfig(path, existing); err != nil {
		t.Fatal(err)
	}

	e := newTestExecutor(newFakeRunner())
	e.ConfigPath = path
	if err := e.RegisterLauncher(context.Background(), claudeTool()); err != nil {
		t.Fatalf("RegisterLauncher() error = %v", err)
	}

	cfg, err := config.LoadAtelierConfig(path)
	if err != nil {
		t.Fatal(err)
	}

	if len(cfg.Launchers) != 2 {
		t.Fatalf("launchers = %+v, want the user's entry kept alongside the new one", cfg.Launchers)
	}
	if cfg.Launchers[0].Command != "micro-editor" || len(cfg.Launchers[0].Args) != 1 {
		t.Errorf("the user's launcher was altered: %+v", cfg.Launchers[0])
	}
	if cfg.ActiveWindowMinutes != 42 {
		t.Errorf("ActiveWindowMinutes = %d, want the user's 42 preserved", cfg.ActiveWindowMinutes)
	}
}

func TestProdExecutor_RegisterLauncher_IsIdempotent(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	e := newTestExecutor(newFakeRunner())
	e.ConfigPath = path

	for i := 0; i < 3; i++ {
		if err := e.RegisterLauncher(context.Background(), claudeTool()); err != nil {
			t.Fatalf("RegisterLauncher() error = %v", err)
		}
	}

	cfg, _ := config.LoadAtelierConfig(path)
	var count int
	for _, l := range cfg.Launchers {
		if l.Command == "claude" {
			count++
		}
	}
	if count != 1 {
		t.Errorf("claude launcher registered %d times, want exactly 1", count)
	}
}

func TestProdExecutor_RegisterLauncher_NoConfigPath(t *testing.T) {
	e := newTestExecutor(newFakeRunner())
	e.ConfigPath = ""

	if err := e.RegisterLauncher(context.Background(), claudeTool()); err == nil {
		t.Fatal("RegisterLauncher() error = nil with no config path, want an error")
	}
}

func TestProdExecutor_Authenticate_AlreadySignedIn(t *testing.T) {
	runner := newFakeRunner().present("claude", "Logged in as test@example.com")
	e := newTestExecutor(runner)

	if err := e.Authenticate(context.Background(), claudeTool()); err != nil {
		t.Fatalf("Authenticate() error = %v", err)
	}

	for _, c := range runner.calls {
		if strings.Contains(c, "auth login") {
			t.Error("a login flow was started for a user who was already signed in")
		}
	}
}

func TestProdExecutor_Authenticate_RunsLoginThenVerifies(t *testing.T) {
	runner := newFakeRunner()
	runner.onPath["claude"] = `C:\fake\claude.exe`
	// Verify fails until the login hook flips it.
	runner.results["claude"] = Result{ExitCode: 1}

	e := newTestExecutor(runner)
	var loginRan bool
	e.Interactive = func(context.Context, string, ...string) error {
		loginRan = true
		runner.results["claude"] = Result{ExitCode: 0, Stdout: "Logged in"}
		return nil
	}

	if err := e.Authenticate(context.Background(), claudeTool()); err != nil {
		t.Fatalf("Authenticate() error = %v", err)
	}
	if !loginRan {
		t.Error("the login flow never ran")
	}
}

// TestProdExecutor_Authenticate_TimesOut pins that setup never claims success
// merely because a login was started.
func TestProdExecutor_Authenticate_TimesOut(t *testing.T) {
	runner := newFakeRunner().onPathButBroken("claude")

	e := newTestExecutor(runner)
	e.Interactive = func(context.Context, string, ...string) error { return nil }

	err := e.Authenticate(context.Background(), claudeTool())
	if err == nil {
		t.Fatal("Authenticate() error = nil when verification never succeeds, want a timeout error")
	}
	if !strings.Contains(err.Error(), "still not signed in") {
		t.Errorf("error = %q, want it to say verification never succeeded", err)
	}
}

func TestProdExecutor_Authenticate_LoginFails(t *testing.T) {
	runner := newFakeRunner().onPathButBroken("claude")

	e := newTestExecutor(runner)
	e.Interactive = func(context.Context, string, ...string) error {
		return errors.New("browser could not be opened")
	}

	err := e.Authenticate(context.Background(), claudeTool())
	if err == nil || !strings.Contains(err.Error(), "login failed") {
		t.Fatalf("Authenticate() error = %v, want a login failure", err)
	}
}

// TestProdExecutor_Authenticate_RefusesToLoginWithoutATerminal is the fix for
// the worst failure mode on a fresh machine: a browser login run with captured
// output, underneath a full-screen TUI, waits forever on input nobody can see.
// The executor refuses and tells the caller — which owns the terminal — to
// drive it instead.
func TestProdExecutor_Authenticate_RefusesToLoginWithoutATerminal(t *testing.T) {
	runner := newFakeRunner().onPathButBroken("claude") // not signed in
	e := newTestExecutor(runner)
	e.Interactive = nil

	err := e.Authenticate(context.Background(), claudeTool())
	if err == nil {
		t.Fatal("Authenticate() error = nil with no interactive hook, want a login-required signal")
	}

	tool, ok := LoginRequired(err)
	if !ok {
		t.Fatalf("error = %v, want it to be recognisable as ErrLoginRequired", err)
	}
	if tool.ID != "claude-code" {
		t.Errorf("login required for %q, want claude-code", tool.ID)
	}

	for _, call := range runner.calls {
		if strings.Contains(call, "auth login") {
			t.Error("a login was started with no terminal to run it in")
		}
	}
}

// TestProdExecutor_Authenticate_AlreadySignedInNeedsNoTerminal keeps the
// refusal from firing for someone who is already authenticated.
func TestProdExecutor_Authenticate_AlreadySignedInNeedsNoTerminal(t *testing.T) {
	e := newTestExecutor(newFakeRunner().present("claude", "Logged in"))
	e.Interactive = nil

	if err := e.Authenticate(context.Background(), claudeTool()); err != nil {
		t.Errorf("Authenticate() error = %v for a signed-in user, want nil", err)
	}
}

func TestProdExecutor_Authenticate_NoAuthBlock(t *testing.T) {
	tool := Tool{ID: "git", Label: "Git", Detect: Probe{Command: "git"}}
	if err := newTestExecutor(newFakeRunner()).Authenticate(context.Background(), tool); err != nil {
		t.Errorf("Authenticate() error = %v for a tool with no auth block, want nil", err)
	}
}

func TestProdExecutor_InstallSkill_NoInstaller(t *testing.T) {
	e := newTestExecutor(newFakeRunner())
	if err := e.InstallSkill(context.Background(), demoSkill()); err == nil {
		t.Fatal("InstallSkill() error = nil with no installer configured, want an error")
	}
}

func TestProdExecutor_InstallSkill(t *testing.T) {
	si, skillsDir, _ := newTestInstaller(t)
	e := NewProdExecutor(newFakeRunner(), si, "")

	if err := e.InstallSkill(context.Background(), demoSkill()); err != nil {
		t.Fatalf("InstallSkill() error = %v", err)
	}
	if _, err := os.Stat(filepath.Join(skillsDir, "demo", "SKILL.md")); err != nil {
		t.Errorf("skill was not installed: %v", err)
	}
}

func TestFirstNonEmpty(t *testing.T) {
	if got := firstNonEmpty("", "  ", "real", "later"); got != "real" {
		t.Errorf("firstNonEmpty() = %q, want %q", got, "real")
	}
	if got := firstNonEmpty("", "   "); got != "" {
		t.Errorf("firstNonEmpty() = %q, want empty", got)
	}
}

func TestSleepCtx_Cancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	if err := sleepCtx(ctx, time.Hour); err == nil {
		t.Fatal("sleepCtx() error = nil for a cancelled context, want an error")
	}
}
