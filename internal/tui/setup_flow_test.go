package tui_test

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/gastonz/atelier/internal/packs"
	"github.com/gastonz/atelier/internal/setup"
	"github.com/gastonz/atelier/internal/tui"
)

// --- test doubles ---

// stubRunner reports every command as present and successful, which stands in
// for a machine that already has everything.
type stubRunner struct {
	missing map[string]bool
}

func (s stubRunner) Run(_ context.Context, name string, _ ...string) (setup.Result, error) {
	if s.missing[name] {
		return setup.Result{ExitCode: 1}, nil
	}
	return setup.Result{ExitCode: 0, Stdout: name + " 1.0.0\n"}, nil
}

func (s stubRunner) LookPath(name string) (string, error) {
	if s.missing[name] {
		return "", errors.New("not found")
	}
	return `C:\fake\` + name, nil
}

// recordingExecutor records the steps it was asked to perform.
type recordingExecutor struct {
	calls  []string
	failOn string
}

func (e *recordingExecutor) InstallTool(_ context.Context, t setup.Tool) (string, error) {
	e.calls = append(e.calls, "tool:"+t.ID)
	if e.failOn == t.ID {
		return "", errors.New("winget exploded")
	}
	return "1.0.0", nil
}

func (e *recordingExecutor) RegisterLauncher(_ context.Context, t setup.Tool) error {
	e.calls = append(e.calls, "launcher:"+t.ID)
	return nil
}

func (e *recordingExecutor) InstallPlugin(_ context.Context, t setup.Tool, p setup.PluginRef) error {
	e.calls = append(e.calls, "plugin:"+p.ID)
	return nil
}

func (e *recordingExecutor) InstallConfig(_ context.Context, t setup.Tool, c setup.Config) error {
	e.calls = append(e.calls, "config:"+c.ID+"@"+t.ID)
	return nil
}

func (e *recordingExecutor) InstallSkill(_ context.Context, s setup.Skill) error {
	e.calls = append(e.calls, "skill:"+s.ID)
	return nil
}

func (e *recordingExecutor) Authenticate(_ context.Context, t setup.Tool) error {
	e.calls = append(e.calls, "auth:"+t.ID)
	return nil
}

// --- helpers ---

// setupModel returns a welcome-screen model wired for setup against the
// embedded manifest, with no network and no real commands.
func setupModel(t *testing.T, exec setup.Executor, runner setup.CommandRunner) tui.Model {
	t.Helper()
	m := newTestModel(t)
	return m.WithSetup(tui.SetupDeps{
		Source:    setup.Source{Embedded: packs.Manifest()},
		Executor:  exec,
		Runner:    runner,
		StatePath: filepath.Join(t.TempDir(), "installed.json"),
	})
}

// enterWizard walks the real flow up to the first-project wizard, so the text
// inputs are focused exactly as they are in production.
func enterWizard(t *testing.T, m tui.Model) tui.Model {
	t.Helper()

	m, cmd := dispatchKey(t, m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("s")})
	m = drain(t, m, cmd)
	m, cmd = dispatchKey(t, m, tea.KeyMsg{Type: tea.KeyEnter}) // pack
	m = drain(t, m, cmd)
	m, cmd = dispatchKey(t, m, tea.KeyMsg{Type: tea.KeyEnter}) // preflight
	m = drain(t, m, cmd)
	m, _ = dispatchKey(t, m, tea.KeyMsg{Type: tea.KeyEnter}) // done -> wizard

	if m.Screen != tui.ScreenSetupWizard {
		t.Fatalf("could not reach the wizard; Screen = %v", m.Screen)
	}
	return m
}

// drain runs cmd and feeds its message back into the model, repeating until
// there is nothing left. This is how an external test advances an async flow.
func drain(t *testing.T, m tui.Model, cmd tea.Cmd) tui.Model {
	t.Helper()
	for i := 0; cmd != nil && i < 50; i++ {
		msg := cmd()
		if msg == nil {
			return m
		}
		m, cmd = dispatchKey(t, m, msg)
	}
	return m
}

// --- tests ---

// TestWelcome_ShowsSetupCallToActionOnFirstRun pins the entry point: on a fresh
// machine the setup action must be visible without hunting for it.
func TestWelcome_ShowsSetupCallToActionOnFirstRun(t *testing.T) {
	m := setupModel(t, &recordingExecutor{}, stubRunner{})
	m, _ = dispatchKey(t, m, tea.WindowSizeMsg{Width: 120, Height: 40})

	view := m.View()
	if !strings.Contains(view, "Empez") {
		t.Errorf("welcome screen has no setup call to action:\n%s", view)
	}
}

func TestWelcome_SKeyEntersSetup(t *testing.T) {
	m := setupModel(t, &recordingExecutor{}, stubRunner{})

	m, cmd := dispatchKey(t, m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("s")})
	if m.Screen != tui.ScreenSetupPack {
		t.Fatalf("Screen = %v, want ScreenSetupPack", m.Screen)
	}

	m = drain(t, m, cmd)
	view := m.View()
	if !strings.Contains(view, "Trabajo y organiz") {
		t.Errorf("pack choice does not offer the creator pack:\n%s", view)
	}
	if !strings.Contains(view, "Programar") {
		t.Errorf("pack choice does not offer the developer pack:\n%s", view)
	}
}

// TestSetup_PreflightShowsPlanBeforeTouchingAnything is the safety property the
// preflight screen exists for: the user sees the whole plan first.
func TestSetup_PreflightShowsPlanBeforeTouchingAnything(t *testing.T) {
	exec := &recordingExecutor{}
	m := setupModel(t, exec, stubRunner{missing: map[string]bool{"claude": true, "engram": true}})

	m, cmd := dispatchKey(t, m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("s")})
	m = drain(t, m, cmd)

	m, cmd = dispatchKey(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	m = drain(t, m, cmd)

	if m.Screen != tui.ScreenSetupPreflight {
		t.Fatalf("Screen = %v, want ScreenSetupPreflight", m.Screen)
	}
	if len(exec.calls) != 0 {
		t.Errorf("executor ran %v before the user confirmed anything", exec.calls)
	}

	view := m.View()
	for _, want := range []string{"Instalar Claude Code", "Instalar Memoria"} {
		if !strings.Contains(view, want) {
			t.Errorf("preflight does not mention %q:\n%s", want, view)
		}
	}
}

// TestSetup_RunInstallsMemoryAndGuidance is the end-to-end check that the pack
// delivers what the product is actually for.
func TestSetup_RunInstallsMemoryAndGuidance(t *testing.T) {
	exec := &recordingExecutor{}
	m := setupModel(t, exec, stubRunner{missing: map[string]bool{"claude": true, "engram": true}})

	m, cmd := dispatchKey(t, m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("s")})
	m = drain(t, m, cmd)
	m, cmd = dispatchKey(t, m, tea.KeyMsg{Type: tea.KeyEnter}) // choose creator
	m = drain(t, m, cmd)
	m, cmd = dispatchKey(t, m, tea.KeyMsg{Type: tea.KeyEnter}) // confirm preflight
	m = drain(t, m, cmd)

	if m.Screen != tui.ScreenSetupDone {
		t.Fatalf("Screen = %v, want ScreenSetupDone after the run", m.Screen)
	}

	joined := strings.Join(exec.calls, " ")
	for _, want := range []string{"tool:engram", "tool:claude-code", "config:orquestador@claude-code"} {
		if !strings.Contains(joined, want) {
			t.Errorf("run did not perform %q; calls = %v", want, exec.calls)
		}
	}
}

// TestSetup_FailureIsReportedNotHidden keeps a broken install legible.
func TestSetup_FailureIsReportedNotHidden(t *testing.T) {
	exec := &recordingExecutor{failOn: "engram"}
	m := setupModel(t, exec, stubRunner{missing: map[string]bool{"claude": true, "engram": true}})

	m, cmd := dispatchKey(t, m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("s")})
	m = drain(t, m, cmd)
	m, cmd = dispatchKey(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	m = drain(t, m, cmd)
	m, cmd = dispatchKey(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	m = drain(t, m, cmd)

	view := m.View()
	if !strings.Contains(view, "problemas") {
		t.Errorf("summary does not report the failure:\n%s", view)
	}
	if !strings.Contains(view, "winget exploded") {
		t.Errorf("summary hides the real error message:\n%s", view)
	}
	if !strings.Contains(view, "reintentar") {
		t.Errorf("summary offers no retry:\n%s", view)
	}
}

// TestSetup_DoneLeadsToFirstProjectWizard pins that setup ends somewhere
// useful rather than on an empty list.
func TestSetup_DoneLeadsToFirstProjectWizard(t *testing.T) {
	m := setupModel(t, &recordingExecutor{}, stubRunner{})

	m, cmd := dispatchKey(t, m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("s")})
	m = drain(t, m, cmd)
	m, cmd = dispatchKey(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	m = drain(t, m, cmd)
	m, cmd = dispatchKey(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	m = drain(t, m, cmd)

	if m.Screen != tui.ScreenSetupDone {
		t.Fatalf("Screen = %v, want ScreenSetupDone", m.Screen)
	}

	m, _ = dispatchKey(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	if m.Screen != tui.ScreenSetupWizard {
		t.Fatalf("Screen = %v, want ScreenSetupWizard", m.Screen)
	}
	if !strings.Contains(m.View(), "primer mundo") {
		t.Errorf("wizard does not ask for the first project:\n%s", m.View())
	}
}

// TestSetupWizard_CreatesTheProject closes the loop: a name and a location
// become a registered tomo the user lands in.
func TestSetupWizard_CreatesTheProject(t *testing.T) {
	m := setupModel(t, &recordingExecutor{}, stubRunner{})
	// The project list only initialises once the terminal size is known, which
	// in production always arrives before any of this.
	m, _ = dispatchKey(t, m, tea.WindowSizeMsg{Width: 100, Height: 30})
	m = enterWizard(t, m)

	for _, r := range "Mi tienda" {
		m, _ = dispatchKey(t, m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
	}
	m, _ = dispatchKey(t, m, tea.KeyMsg{Type: tea.KeyTab})

	target := filepath.Join(t.TempDir(), "Mi tienda")
	for _, r := range target {
		m, _ = dispatchKey(t, m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
	}

	m, cmd := dispatchKey(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	if m.Screen != tui.ScreenProjects {
		t.Fatalf("Screen = %v, want ScreenProjects after creating the first tomo", m.Screen)
	}
	m = drain(t, m, cmd)

	if !strings.Contains(m.View(), "Mi tienda") {
		t.Errorf("the created tomo does not appear in the list:\n%s", m.View())
	}
}

// TestSetupWizard_RejectsEmptyName keeps a nameless tomo out of the registry.
func TestSetupWizard_RejectsEmptyName(t *testing.T) {
	m := enterWizard(t, setupModel(t, &recordingExecutor{}, stubRunner{}))
	m, _ = dispatchKey(t, m, tea.KeyMsg{Type: tea.KeyTab}) // move to the path field

	m, _ = dispatchKey(t, m, tea.KeyMsg{Type: tea.KeyEnter})

	if m.Screen != tui.ScreenSetupWizard {
		t.Fatalf("Screen = %v, want to stay on the wizard", m.Screen)
	}
	if !strings.Contains(m.View(), "nombre") {
		t.Errorf("wizard does not explain what is missing:\n%s", m.View())
	}
}

// loginNeedingExecutor stands in for the production executor on a fresh
// machine: everything installs, but the login needs the terminal.
type loginNeedingExecutor struct{ recordingExecutor }

func (e *loginNeedingExecutor) Authenticate(_ context.Context, t setup.Tool) error {
	e.calls = append(e.calls, "auth:"+t.ID)
	return &setup.ErrLoginRequired{Tool: t}
}

// TestSetup_LoginRequiredGoesToTheAuthScreen pins the fix for the worst
// fresh-machine failure: the login is handed to a screen that can give it the
// terminal, instead of being reported as an error nobody can act on.
func TestSetup_LoginRequiredGoesToTheAuthScreen(t *testing.T) {
	exec := &loginNeedingExecutor{}
	m := setupModel(t, exec, stubRunner{missing: map[string]bool{"claude": true, "engram": true}})

	m, cmd := dispatchKey(t, m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("s")})
	m = drain(t, m, cmd)
	m, cmd = dispatchKey(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	m = drain(t, m, cmd)
	m, cmd = dispatchKey(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	m = drain(t, m, cmd)

	if m.Screen != tui.ScreenSetupAuth {
		t.Fatalf("Screen = %v, want ScreenSetupAuth when a login is pending", m.Screen)
	}

	view := m.View()
	if !strings.Contains(view, "Claude Code") {
		t.Errorf("auth screen does not name the account to connect:\n%s", view)
	}
	if !strings.Contains(view, "navegador") {
		t.Errorf("auth screen does not warn about the browser:\n%s", view)
	}
}

// TestSetup_SkippingLoginSaysSo keeps the summary honest: a skipped login means
// the assistant does not work yet, and a green screen would be a lie.
func TestSetup_SkippingLoginSaysSo(t *testing.T) {
	exec := &loginNeedingExecutor{}
	m := setupModel(t, exec, stubRunner{missing: map[string]bool{"claude": true, "engram": true}})

	m, cmd := dispatchKey(t, m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("s")})
	m = drain(t, m, cmd)
	m, cmd = dispatchKey(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	m = drain(t, m, cmd)
	m, cmd = dispatchKey(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	m = drain(t, m, cmd)

	m, _ = dispatchKey(t, m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("s")}) // skip

	if m.Screen != tui.ScreenSetupDone {
		t.Fatalf("Screen = %v, want ScreenSetupDone after skipping", m.Screen)
	}
	view := m.View()
	if !strings.Contains(view, "sin conectar") {
		t.Errorf("summary does not say the account is unconnected:\n%s", view)
	}
	if strings.Contains(view, "con problemas\n\n  x") {
		t.Errorf("a pending login is shown as an error:\n%s", view)
	}
}

// TestSetup_WithoutDepsIsInert guards every model built without setup wiring:
// the key must do nothing rather than panic.
func TestSetup_WithoutDepsIsInert(t *testing.T) {
	m := newTestModel(t)

	m, _ = dispatchKey(t, m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("s")})
	if m.Screen != tui.ScreenWelcome {
		t.Errorf("Screen = %v, want to stay on ScreenWelcome when setup is not wired", m.Screen)
	}
}
