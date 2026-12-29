package tui

import (
	"context"
	"errors"
	"os"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/gastonz/atelier/internal/config"
	"github.com/gastonz/atelier/internal/packs"
	"github.com/gastonz/atelier/internal/setup"
)

// errEmptyName is surfaced when the first-project wizard is submitted blank.
var errEmptyName = errors.New("poné un nombre para tu primer mundo")

// SetupDeps bundles everything the setup screens need. It is injected as a
// unit so the model constructors do not grow another six parameters, and so
// tests can supply fakes for every seam.
type SetupDeps struct {
	Source       setup.Source
	Executor     setup.Executor
	Runner       setup.CommandRunner
	Skills       *setup.SkillInstaller
	Instructions *setup.InstructionsWriter
	StatePath    string
}

// setupState holds everything the setup flow needs while it runs.
type setupState struct {
	deps SetupDeps

	manifest setup.Manifest
	origin   setup.Origin
	packs    []setup.Pack
	state    setup.State

	plan   setup.Plan
	events []setup.Event
	report setup.Report

	// eventCh streams runner progress into the Bubble Tea loop.
	eventCh chan setup.Event
	// doneCh carries the final report once the runner returns.
	doneCh chan setupFinished

	// pendingLogins are the tools whose browser login still has to run with the
	// terminal handed over.
	pendingLogins []setup.Tool
	authErr       string
	authSkipped   bool

	loading bool
	err     error

	// createdProjectID is set once the wizard registers the first project, so
	// the flow can jump straight into it.
	createdProjectID string
}

// setupFinished is what the runner goroutine reports when it is done.
type setupFinished struct {
	report setup.Report
	state  setup.State
}

// --- messages ---

// setupManifestMsg carries the resolved manifest.
type setupManifestMsg struct {
	manifest setup.Manifest
	origin   setup.Origin
	state    setup.State
	err      error
}

// setupPlanMsg carries a built plan.
type setupPlanMsg struct {
	plan setup.Plan
	err  error
}

// setupEventMsg carries one progress event.
type setupEventMsg struct{ event setup.Event }

// setupDoneMsg carries the final report.
type setupDoneMsg setupFinished

// --- commands ---

// loadManifestCmd resolves the manifest and the install state.
func loadManifestCmd(deps SetupDeps) tea.Cmd {
	return func() tea.Msg {
		manifest, origin, err := deps.Source.Load(context.Background())
		if err != nil {
			return setupManifestMsg{err: err}
		}
		state, err := setup.LoadState(deps.StatePath)
		if err != nil {
			// A damaged state file must not be treated as "nothing installed":
			// that is how Atelier would start overwriting the user's own files.
			return setupManifestMsg{err: err}
		}
		return setupManifestMsg{manifest: manifest, origin: origin, state: state}
	}
}

// buildPlanCmd detects what is present and produces the plan for a pack.
func buildPlanCmd(s setupState, pack setup.Pack) tea.Cmd {
	return func() tea.Msg {
		ctx := context.Background()

		tools, err := s.manifest.ResolveTools(pack)
		if err != nil {
			return setupPlanMsg{err: err}
		}

		detector := setup.NewDetector(s.deps.Runner)
		detected := detector.DetectAll(ctx, tools)

		plan, err := setup.BuildPlan(setup.PlanInput{
			Manifest: s.manifest,
			Pack:     pack,
			Detected: detected,
			State:    s.state,
			SkillDirExists: func(id string) bool {
				return s.deps.Skills != nil && s.deps.Skills.Exists(id)
			},
			ProviderAvailable: func(k setup.ProviderKind) bool {
				return setup.ProviderAvailable(s.deps.Runner, k)
			},
			InstructionsUserOwned: func(toolID string) bool {
				if s.deps.Instructions == nil {
					return false
				}
				tool, ok := s.manifest.Tool(toolID)
				return ok && s.deps.Instructions.UserOwned(tool)
			},
		})
		return setupPlanMsg{plan: plan, err: err}
	}
}

// startRunCmd executes the plan on a goroutine, streaming events into channels
// the Bubble Tea loop drains. The runner stays completely UI-agnostic.
func startRunCmd(s setupState) tea.Cmd {
	events, done := s.eventCh, s.doneCh
	plan, state, exec := s.plan, s.state, s.deps.Executor

	return func() tea.Msg {
		go func() {
			report, updated := setup.NewRunner(exec).Run(
				context.Background(), plan, state,
				func(e setup.Event) { events <- e },
			)
			close(events)
			done <- setupFinished{report: report, state: updated}
		}()
		return waitForSetupMsg(events, done)()
	}
}

// waitForSetupMsg blocks until the next progress event or the final report.
func waitForSetupMsg(events chan setup.Event, done chan setupFinished) tea.Cmd {
	return func() tea.Msg {
		select {
		case e, ok := <-events:
			if ok {
				return setupEventMsg{event: e}
			}
			// Channel closed: the run finished, the report is next.
			return setupDoneMsg(<-done)
		case f := <-done:
			return setupDoneMsg(f)
		}
	}
}

// persistStateCmd writes the install state once a run completes.
func persistStateCmd(path string, state setup.State) tea.Cmd {
	return func() tea.Msg {
		_ = setup.SaveState(path, state)
		return nil
	}
}

// --- helpers ---

// ProductionSetupDeps wires the real setup dependencies against the user's
// home directory. The manifest URL points at the published release asset, with
// the embedded document as the offline fallback.
func ProductionSetupDeps() SetupDeps {
	runner := setup.NewCommandRunner()
	backupDir := setup.DefaultBackupDir(time.Now())

	skills := setup.NewSkillInstaller(packs.Payloads(), setup.DefaultSkillsDir(), backupDir)

	instructions := &setup.InstructionsWriter{
		Payloads:  setup.ReaderFor(packs.Payloads()),
		HomeDir:   homeDirOrEmpty(),
		BackupDir: backupDir,
	}

	exec := setup.NewProdExecutor(runner, skills, config.DefaultAtelierConfigPath())
	exec.Fetcher = setup.NewReleaseFetcher()
	exec.BinDir = setup.DefaultBinDir()
	exec.EnsurePath = setup.EnsureUserPath
	exec.Instructions = instructions

	return SetupDeps{
		Source: setup.Source{
			URL:       manifestURL,
			Embedded:  packs.Manifest(),
			CachePath: setup.DefaultCachePath(),
		},
		Executor:     exec,
		Runner:       runner,
		Skills:       skills,
		Instructions: instructions,
		StatePath:    setup.DefaultStatePath(),
	}
}

// manifestURL is the published manifest. A wrong package id can be corrected
// here without shipping a new binary; the embedded copy covers offline runs.
const manifestURL = "https://github.com/GastonZ/Atelier/releases/latest/download/manifest.yaml"

// homeDirOrEmpty resolves the user's home directory, or "" when it cannot be
// determined — in which case the instructions writer refuses to write.
func homeDirOrEmpty() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return home
}

// LoadSetupState reads the install state so the welcome screen knows whether
// this machine has ever been set up. A read failure is not fatal: the call to
// action simply does not appear.
func (m Model) LoadSetupState() Model {
	state, err := setup.LoadState(m.setup.deps.StatePath)
	if err == nil {
		m.setup.state = state
	}
	return m
}

// setupConfigured reports whether the setup flow can run at all.
func (m Model) setupConfigured() bool {
	return m.setup.deps.Executor != nil && m.setup.deps.Runner != nil
}

// firstRun reports whether setup has never completed on this machine. The
// welcome screen uses it to decide whether to promote the setup call to action.
func (m Model) firstRun() bool {
	return !m.setup.state.Installed()
}

// selectedPack returns the pack under the cursor.
func (m Model) selectedPack() (setup.Pack, bool) {
	if m.SetupCursor < 0 || m.SetupCursor >= len(m.setup.packs) {
		return setup.Pack{}, false
	}
	return m.setup.packs[m.SetupCursor], true
}
