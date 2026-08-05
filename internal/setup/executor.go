package setup

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/gastonz/atelier/internal/config"
)

// InteractiveFunc runs a command that needs the terminal — a browser login flow
// prints a URL and waits. Inside a Bubble Tea program this is supplied by the
// TUI so it can hand over the terminal; tests supply a fake.
type InteractiveFunc func(ctx context.Context, name string, args ...string) error

// ProdExecutor performs the real side effects of a plan.
type ProdExecutor struct {
	Runner   CommandRunner
	Detector Detector
	Skills   *SkillInstaller

	// Fetcher downloads verified release binaries.
	Fetcher *ReleaseFetcher
	// BinDir is where release binaries are installed (~/.atelier/bin).
	BinDir string
	// EnsurePath makes a directory reachable by bare command name. Platform
	// specific; nil disables PATH management.
	EnsurePath func(dir string) error
	// Instructions writes always-on guidance into a tool's instructions file.
	Instructions *InstructionsWriter

	// ConfigPath is the atelier config to register launchers in.
	ConfigPath string

	// Interactive runs the login flow. When nil, login runs through Runner,
	// which is correct for tests and for non-interactive logins.
	Interactive InteractiveFunc

	// AuthTimeout bounds how long Authenticate polls the verify probe.
	AuthTimeout time.Duration
	// AuthPoll is the interval between verify attempts.
	AuthPoll time.Duration

	sleep func(context.Context, time.Duration) error
}

// NewProdExecutor wires a production executor.
func NewProdExecutor(runner CommandRunner, skills *SkillInstaller, configPath string) *ProdExecutor {
	return &ProdExecutor{
		Runner:      runner,
		Detector:    NewDetector(runner),
		Skills:      skills,
		ConfigPath:  configPath,
		AuthTimeout: 5 * time.Minute,
		AuthPoll:    2 * time.Second,
		sleep:       sleepCtx,
	}
}

// InstallTool runs the tool's typed install action and reports the version that
// ended up on the machine.
func (e *ProdExecutor) InstallTool(ctx context.Context, t Tool) (string, error) {
	if kind, _ := t.Install.Kind(); kind == ProviderGitHubRelease {
		return e.installFromRelease(ctx, t)
	}

	name, args, err := InstallCommand(t.Install)
	if err != nil {
		return "", fmt.Errorf("%s: %w", t.Label, err)
	}

	res, err := e.Runner.Run(ctx, name, args...)
	if err != nil {
		return "", fmt.Errorf("%s: could not run %s: %w", t.Label, name, err)
	}
	if !res.OK() {
		return "", fmt.Errorf("%s: %s exited with code %d: %s",
			t.Label, name, res.ExitCode, firstNonEmpty(res.Stderr, res.Stdout))
	}

	// Confirm by detection rather than trusting the installer's exit code: a
	// package manager can report success while the command is not yet usable.
	det := e.Detector.Detect(ctx, t)
	if !det.Present {
		return "", fmt.Errorf("%s: installer reported success but %q is still not available",
			t.Label, t.Detect.Command)
	}
	return det.Version, nil
}

// installFromRelease downloads a verified release binary into Atelier's own bin
// directory.
//
// Verification is by running the binary at its absolute path, not by looking it
// up on PATH: the process environment was captured before the install, so a
// freshly extended PATH would not be visible here and the check would fail on a
// perfectly good install.
func (e *ProdExecutor) installFromRelease(ctx context.Context, t Tool) (string, error) {
	if e.Fetcher == nil {
		return "", fmt.Errorf("%s: no release fetcher configured", t.Label)
	}
	if e.BinDir == "" {
		return "", fmt.Errorf("%s: no bin directory configured", t.Label)
	}

	dest := filepath.Join(e.BinDir, filepath.Base(t.Install.Release.Binary))
	version, err := e.Fetcher.Fetch(ctx, *t.Install.Release, dest)
	if err != nil {
		return "", fmt.Errorf("%s: %w", t.Label, err)
	}

	// Something else invokes this tool by bare name — the engram plugin's MCP
	// entry runs "engram", not an absolute path — so the directory has to be
	// reachable. This is a user-scope PATH change: no elevation, reversible.
	if t.NeedsPath && e.EnsurePath != nil {
		if err := e.EnsurePath(e.BinDir); err != nil {
			return "", fmt.Errorf("%s: installed to %s but could not add it to PATH: %w",
				t.Label, e.BinDir, err)
		}
	}

	if res, err := e.Runner.Run(ctx, dest, t.Detect.Args...); err != nil || !res.OK() {
		return "", fmt.Errorf("%s: downloaded to %s but it does not run", t.Label, dest)
	} else if line := res.FirstLine(); line != "" {
		return line, nil
	}
	return version, nil
}

// InstallPlugin installs a plugin into a tool that supports them.
//
// The command is built from a fixed template: the executable is the tool's own
// detect command, and the manifest supplies only the marketplace and plugin id.
func (e *ProdExecutor) InstallPlugin(ctx context.Context, t Tool, p PluginRef) error {
	cmd := t.Detect.Command
	if cmd == "" {
		return fmt.Errorf("%s: no command to install plugins with", t.Label)
	}

	if res, err := e.Runner.Run(ctx, cmd, "plugin", "marketplace", "add", p.Marketplace); err != nil {
		return fmt.Errorf("%s: add marketplace %s: %w", t.Label, p.Marketplace, err)
	} else if !res.OK() && !alreadyPresent(res) {
		return fmt.Errorf("%s: add marketplace %s: %s", t.Label, p.Marketplace,
			firstNonEmpty(res.Stderr, res.Stdout))
	}

	res, err := e.Runner.Run(ctx, cmd, "plugin", "install", p.ID)
	if err != nil {
		return fmt.Errorf("%s: install plugin %s: %w", t.Label, p.ID, err)
	}
	if !res.OK() && !alreadyPresent(res) {
		return fmt.Errorf("%s: install plugin %s: %s", t.Label, p.ID,
			firstNonEmpty(res.Stderr, res.Stdout))
	}
	return nil
}

// InstallConfig writes guidance into a tool's instructions file.
func (e *ProdExecutor) InstallConfig(_ context.Context, t Tool, c Config) error {
	if e.Instructions == nil {
		return fmt.Errorf("%s: no instructions writer configured", c.Label)
	}
	return e.Instructions.Install(t, c)
}

// alreadyPresent reports whether a failure just means the thing was there
// already, which makes re-running setup safe rather than noisy.
func alreadyPresent(res Result) bool {
	out := strings.ToLower(res.Stdout + " " + res.Stderr)
	for _, phrase := range []string{"already", "exists", "up to date", "up-to-date"} {
		if strings.Contains(out, phrase) {
			return true
		}
	}
	return false
}

// RegisterLauncher adds the tool's launcher to the atelier config.
//
// The config is read, modified, and written back — never replaced — so launchers
// the user added by hand survive. A launcher for the same command is treated as
// already registered and left exactly as the user configured it.
func (e *ProdExecutor) RegisterLauncher(_ context.Context, t Tool) error {
	if t.Launcher == nil {
		return nil
	}
	if e.ConfigPath == "" {
		return fmt.Errorf("%s: no atelier config path configured", t.Label)
	}

	cfg, err := config.LoadAtelierConfig(e.ConfigPath)
	if err != nil {
		return fmt.Errorf("read atelier config: %w", err)
	}

	for _, l := range cfg.Launchers {
		if strings.EqualFold(l.Command, t.Launcher.Command) {
			return nil // already there — the user's label and args win
		}
	}

	cfg.Launchers = append(cfg.Launchers, config.Launcher{
		Label:   t.Launcher.Label,
		Command: t.Launcher.Command,
		Args:    t.Launcher.Args,
	})

	if err := config.SaveAtelierConfig(e.ConfigPath, cfg); err != nil {
		return fmt.Errorf("write atelier config: %w", err)
	}
	return nil
}

// InstallSkill writes one skill payload after verifying its checksum.
func (e *ProdExecutor) InstallSkill(_ context.Context, s Skill) error {
	if e.Skills == nil {
		return fmt.Errorf("%s: no skill installer configured", s.Label)
	}
	return e.Skills.Install(s)
}

// ErrLoginRequired reports that a tool needs an interactive login the executor
// cannot perform itself.
//
// A browser login flow needs the terminal. Running it with its output captured,
// underneath a full-screen TUI, produces a process waiting forever on input
// nobody can see. So when no interactive hook is wired, the executor refuses
// rather than hanging, and the caller — which owns the terminal — drives it.
type ErrLoginRequired struct {
	Tool Tool
}

// Error implements error.
func (e *ErrLoginRequired) Error() string {
	return e.Tool.Label + ": falta conectar tu cuenta"
}

// LoginRequired extracts the tool needing login from an error, if that is what
// it is.
func LoginRequired(err error) (Tool, bool) {
	var target *ErrLoginRequired
	if errors.As(err, &target) {
		return target.Tool, true
	}
	return Tool{}, false
}

// Authenticate brings a tool to a confirmed logged-in state.
//
// It checks first: a user who is already signed in is never sent through a
// login flow. Otherwise it runs the login, then polls the verify probe until it
// succeeds or the timeout expires — setup does not claim success on the basis
// of having *started* a login.
func (e *ProdExecutor) Authenticate(ctx context.Context, t Tool) error {
	if t.Auth == nil {
		return nil
	}
	if e.Detector.Authenticated(ctx, t) {
		return nil
	}

	if err := e.runLogin(ctx, t); err != nil {
		// A "needs the terminal" signal must reach the caller intact so it can
		// take over, not be buried under a generic failure message.
		if _, ok := LoginRequired(err); ok {
			return err
		}
		return fmt.Errorf("%s: login failed: %w", t.Label, err)
	}

	deadline := time.Now().Add(e.authTimeout())
	for {
		if e.Detector.Authenticated(ctx, t) {
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("%s: still not signed in after %s", t.Label, e.authTimeout())
		}
		if err := e.sleepFor(ctx, e.authPoll()); err != nil {
			return err
		}
	}
}

// runLogin starts the login flow through the interactive hook.
func (e *ProdExecutor) runLogin(ctx context.Context, t Tool) error {
	if e.Interactive == nil {
		return &ErrLoginRequired{Tool: t}
	}
	probe := t.Auth.Login
	return e.Interactive(ctx, probe.Command, probe.Args...)
}

func (e *ProdExecutor) authTimeout() time.Duration {
	if e.AuthTimeout <= 0 {
		return 5 * time.Minute
	}
	return e.AuthTimeout
}

func (e *ProdExecutor) authPoll() time.Duration {
	if e.AuthPoll <= 0 {
		return 2 * time.Second
	}
	return e.AuthPoll
}

func (e *ProdExecutor) sleepFor(ctx context.Context, d time.Duration) error {
	if e.sleep == nil {
		return sleepCtx(ctx, d)
	}
	return e.sleep(ctx, d)
}

// sleepCtx waits for d, returning early if the context is cancelled.
func sleepCtx(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

// firstNonEmpty returns the first non-blank string, trimmed.
func firstNonEmpty(candidates ...string) string {
	for _, c := range candidates {
		if s := strings.TrimSpace(c); s != "" {
			return s
		}
	}
	return ""
}
