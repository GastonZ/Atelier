package setup

import (
	"context"
	"time"
)

// Phase is where a step is in its lifecycle.
type Phase int

const (
	// PhaseStarted is emitted just before a step executes.
	PhaseStarted Phase = iota
	// PhaseSucceeded is emitted after a step completes.
	PhaseSucceeded
	// PhaseFailed is emitted when a step returns an error.
	PhaseFailed
	// PhaseSkipped is emitted for steps the plan decided not to execute.
	PhaseSkipped
)

// String renders the phase for messages and golden tests.
func (p Phase) String() string {
	switch p {
	case PhaseStarted:
		return "started"
	case PhaseSucceeded:
		return "succeeded"
	case PhaseFailed:
		return "failed"
	case PhaseSkipped:
		return "skipped"
	default:
		return "unknown"
	}
}

// Event is one progress notification. The TUI renders these; it holds no setup
// logic of its own.
type Event struct {
	Step   Step
	Phase  Phase
	Detail string
	Err    error
}

// EventFunc receives progress events as they happen.
type EventFunc func(Event)

// Executor performs the side effects a plan describes. Splitting it from Runner
// keeps Runner pure orchestration — ordering, error policy, and state recording
// — which is what the tests here exercise.
type Executor interface {
	InstallTool(ctx context.Context, t Tool) (version string, err error)
	RegisterLauncher(ctx context.Context, t Tool) error
	InstallPlugin(ctx context.Context, t Tool, p PluginRef) error
	InstallConfig(ctx context.Context, t Tool, c Config) error
	InstallSkill(ctx context.Context, s Skill) error
	Authenticate(ctx context.Context, t Tool) error
}

// Report summarises a run.
type Report struct {
	Succeeded []Step
	Failed    []FailedStep
	Skipped   []Step
}

// FailedStep pairs a step with why it failed, so the summary screen can show
// the real error instead of a generic message.
type FailedStep struct {
	Step Step
	Err  error
}

// OK reports whether every executed step succeeded.
func (r Report) OK() bool { return len(r.Failed) == 0 }

// Runner executes a plan.
type Runner struct {
	exec Executor
	now  func() time.Time
}

// NewRunner returns a Runner bound to exec.
func NewRunner(exec Executor) Runner {
	return Runner{exec: exec, now: time.Now}
}

// Run executes every pending step in plan order, updating and returning the
// install state as it goes.
//
// A failing step does not abort the run. Everything that does not depend on the
// failure still executes, and the caller gets a report listing exactly what
// broke — because a half-finished install the user cannot see into is worse
// than one that finished with three clear errors. Re-running is safe: the plan
// is derived from detected state, so successful work is skipped next time.
//
// The one exception is a tool install failure, which marks that tool's
// dependent steps as skipped rather than running them into a predictable error.
func (r Runner) Run(ctx context.Context, plan Plan, state State, emit EventFunc) (Report, State) {
	if emit == nil {
		emit = func(Event) {}
	}

	report := Report{}
	failedTools := map[string]bool{}

	for _, step := range plan.Steps {
		if step.Status != StepPending {
			emit(Event{Step: step, Phase: PhaseSkipped, Detail: step.Detail})
			report.Skipped = append(report.Skipped, step)
			continue
		}

		if ctx.Err() != nil {
			emit(Event{Step: step, Phase: PhaseSkipped, Detail: "cancelled"})
			report.Skipped = append(report.Skipped, step)
			continue
		}

		// A step whose tool failed to install cannot succeed.
		if step.Tool != nil && failedTools[step.Tool.ID] && step.Kind != StepInstallTool {
			emit(Event{Step: step, Phase: PhaseSkipped, Detail: "its tool did not install"})
			report.Skipped = append(report.Skipped, step)
			continue
		}

		emit(Event{Step: step, Phase: PhaseStarted})

		detail, err := r.execute(ctx, step, &state)
		if err != nil {
			if step.Kind == StepInstallTool && step.Tool != nil {
				failedTools[step.Tool.ID] = true
			}
			emit(Event{Step: step, Phase: PhaseFailed, Err: err})
			report.Failed = append(report.Failed, FailedStep{Step: step, Err: err})
			continue
		}

		emit(Event{Step: step, Phase: PhaseSucceeded, Detail: detail})
		report.Succeeded = append(report.Succeeded, step)
	}

	return report, state
}

// execute performs one step and records it in state on success.
func (r Runner) execute(ctx context.Context, step Step, state *State) (string, error) {
	switch step.Kind {
	case StepInstallTool:
		version, err := r.exec.InstallTool(ctx, *step.Tool)
		if err != nil {
			return "", err
		}
		state.RecordTool(step.Tool.ID, version, r.now())
		return version, nil

	case StepRegisterLauncher:
		return "", r.exec.RegisterLauncher(ctx, *step.Tool)

	case StepInstallPlugin:
		return "", r.exec.InstallPlugin(ctx, *step.Tool, *step.Plugin)

	case StepInstallConfig:
		return "", r.exec.InstallConfig(ctx, *step.Tool, *step.Config)

	case StepInstallSkill:
		if err := r.exec.InstallSkill(ctx, *step.Skill); err != nil {
			return "", err
		}
		state.RecordSkill(step.Skill.ID, step.Skill.SHA256, r.now())
		return "", nil

	case StepAuth:
		return "", r.exec.Authenticate(ctx, *step.Tool)

	default:
		return "", nil
	}
}
