package setup

import (
	"context"
	"errors"
	"testing"
	"time"
)

// fakeExecutor records what was executed and can be told to fail specific steps.
type fakeExecutor struct {
	calls []string

	toolErrs   map[string]error
	skillErrs  map[string]error
	authErrs   map[string]error
	pluginErrs map[string]error
	configErrs map[string]error
	versions   map[string]string
}

func newFakeExecutor() *fakeExecutor {
	return &fakeExecutor{
		toolErrs:   map[string]error{},
		skillErrs:  map[string]error{},
		authErrs:   map[string]error{},
		pluginErrs: map[string]error{},
		configErrs: map[string]error{},
		versions:   map[string]string{},
	}
}

func (f *fakeExecutor) InstallTool(_ context.Context, t Tool) (string, error) {
	f.calls = append(f.calls, "install-tool:"+t.ID)
	if err, ok := f.toolErrs[t.ID]; ok {
		return "", err
	}
	if v, ok := f.versions[t.ID]; ok {
		return v, nil
	}
	return "1.0.0", nil
}

func (f *fakeExecutor) RegisterLauncher(_ context.Context, t Tool) error {
	f.calls = append(f.calls, "register-launcher:"+t.ID)
	return nil
}

func (f *fakeExecutor) InstallPlugin(_ context.Context, t Tool, p PluginRef) error {
	f.calls = append(f.calls, "install-plugin:"+t.ID+"/"+p.ID)
	return f.pluginErrs[p.ID]
}

func (f *fakeExecutor) InstallConfig(_ context.Context, t Tool, c Config) error {
	f.calls = append(f.calls, "install-config:"+c.ID+"@"+t.ID)
	return f.configErrs[c.ID]
}

func (f *fakeExecutor) InstallSkill(_ context.Context, s Skill) error {
	f.calls = append(f.calls, "install-skill:"+s.ID)
	return f.skillErrs[s.ID]
}

func (f *fakeExecutor) Authenticate(_ context.Context, t Tool) error {
	f.calls = append(f.calls, "auth:"+t.ID)
	return f.authErrs[t.ID]
}

// freshPlan builds the standard fixture plan against an empty machine.
func freshPlan(t *testing.T) Plan {
	t.Helper()
	m, pack := planFixture(t)
	plan, err := BuildPlan(PlanInput{Manifest: m, Pack: pack, State: NewState()})
	if err != nil {
		t.Fatalf("BuildPlan() error = %v", err)
	}
	return plan
}

func fixedRunner(exec Executor) Runner {
	r := NewRunner(exec)
	r.now = func() time.Time { return time.Date(2026, 8, 5, 0, 0, 0, 0, time.UTC) }
	return r
}

func TestRunner_RunsEveryPendingStepInOrder(t *testing.T) {
	exec := newFakeExecutor()
	plan := freshPlan(t)

	report, state := fixedRunner(exec).Run(context.Background(), plan, NewState(), nil)

	if !report.OK() {
		t.Fatalf("Report.OK() = false, failures = %v", report.Failed)
	}
	if len(report.Succeeded) != len(plan.Pending()) {
		t.Errorf("succeeded = %d, want %d", len(report.Succeeded), len(plan.Pending()))
	}

	// Dependencies before dependents, auth last.
	wantFirst := "install-tool:node"
	if exec.calls[0] != wantFirst {
		t.Errorf("first call = %q, want %q", exec.calls[0], wantFirst)
	}
	if last := exec.calls[len(exec.calls)-1]; last != "auth:claude-code" {
		t.Errorf("last call = %q, want auth:claude-code", last)
	}

	// State must record what was installed.
	if _, ok := state.OwnsTool("node"); !ok {
		t.Error("state.OwnsTool(node) = false after a successful install")
	}
	if _, ok := state.OwnsSkill("listings"); !ok {
		t.Error("state.OwnsSkill(listings) = false after a successful install")
	}
}

func TestRunner_RecordsInstalledVersion(t *testing.T) {
	exec := newFakeExecutor()
	exec.versions["claude-code"] = "2.1.222"

	_, state := fixedRunner(exec).Run(context.Background(), freshPlan(t), NewState(), nil)

	tool, ok := state.OwnsTool("claude-code")
	if !ok {
		t.Fatal("OwnsTool(claude-code) = false")
	}
	if tool.Version != "2.1.222" {
		t.Errorf("version = %q, want 2.1.222", tool.Version)
	}
}

// TestRunner_ContinuesAfterFailure pins design §8.3: one broken step must not
// abandon the rest of the install.
func TestRunner_ContinuesAfterFailure(t *testing.T) {
	exec := newFakeExecutor()
	exec.skillErrs["listings"] = errors.New("checksum mismatch")

	report, state := fixedRunner(exec).Run(context.Background(), freshPlan(t), NewState(), nil)

	if report.OK() {
		t.Fatal("Report.OK() = true, want false")
	}
	if len(report.Failed) != 1 {
		t.Fatalf("failed = %d, want 1", len(report.Failed))
	}
	if report.Failed[0].Step.ID != "listings" {
		t.Errorf("failed step = %q, want listings", report.Failed[0].Step.ID)
	}
	if report.Failed[0].Err == nil {
		t.Error("failed step carries no error — the summary could not explain itself")
	}

	// The unrelated skill and the auth step must still have run.
	if _, ok := state.OwnsSkill("notes"); !ok {
		t.Error("notes was not installed — an unrelated failure aborted the run")
	}
	if !containsCall(exec.calls, "auth:claude-code") {
		t.Error("auth did not run after an unrelated failure")
	}

	// A failed skill must not be recorded as owned.
	if _, ok := state.OwnsSkill("listings"); ok {
		t.Error("state records a skill that failed to install")
	}
}

// TestRunner_SkipsStepsDependingOnAFailedTool covers the one case where
// continuing is pointless: logging into a tool that never installed.
func TestRunner_SkipsStepsDependingOnAFailedTool(t *testing.T) {
	exec := newFakeExecutor()
	exec.toolErrs["claude-code"] = errors.New("winget exit 1")

	report, _ := fixedRunner(exec).Run(context.Background(), freshPlan(t), NewState(), nil)

	if containsCall(exec.calls, "auth:claude-code") {
		t.Error("auth ran for a tool that failed to install")
	}
	if containsCall(exec.calls, "register-launcher:claude-code") {
		t.Error("launcher registered for a tool that failed to install")
	}
	if !containsCall(exec.calls, "install-skill:listings") {
		t.Error("an unrelated skill was skipped because a tool failed")
	}

	var skippedAuth bool
	for _, s := range report.Skipped {
		if s.Kind == StepAuth {
			skippedAuth = true
		}
	}
	if !skippedAuth {
		t.Error("auth step is not reported as skipped")
	}
}

func TestRunner_EmitsEventsForEveryStep(t *testing.T) {
	exec := newFakeExecutor()
	exec.skillErrs["notes"] = errors.New("boom")
	plan := freshPlan(t)

	var events []Event
	fixedRunner(exec).Run(context.Background(), plan, NewState(), func(e Event) {
		events = append(events, e)
	})

	if len(events) == 0 {
		t.Fatal("no events emitted")
	}

	var started, succeeded, failed int
	for _, e := range events {
		switch e.Phase {
		case PhaseStarted:
			started++
		case PhaseSucceeded:
			succeeded++
		case PhaseFailed:
			failed++
		}
	}
	if started != len(plan.Pending()) {
		t.Errorf("started events = %d, want %d", started, len(plan.Pending()))
	}
	if failed != 1 {
		t.Errorf("failed events = %d, want 1", failed)
	}
	if succeeded != started-failed {
		t.Errorf("succeeded = %d, want %d", succeeded, started-failed)
	}
}

func TestRunner_NilEmitIsSafe(t *testing.T) {
	// Must not panic.
	fixedRunner(newFakeExecutor()).Run(context.Background(), freshPlan(t), NewState(), nil)
}

func TestRunner_CancelledContextStopsWork(t *testing.T) {
	exec := newFakeExecutor()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	report, _ := fixedRunner(exec).Run(ctx, freshPlan(t), NewState(), nil)

	if len(exec.calls) != 0 {
		t.Errorf("calls = %v, want none after cancellation", exec.calls)
	}
	if len(report.Succeeded) != 0 {
		t.Errorf("succeeded = %d, want 0", len(report.Succeeded))
	}
}

func TestRunner_SkippedPlanStepsAreReported(t *testing.T) {
	m, pack := planFixture(t)
	plan, err := BuildPlan(PlanInput{
		Manifest:       m,
		Pack:           pack,
		State:          NewState(),
		SkillDirExists: func(id string) bool { return id == "listings" },
	})
	if err != nil {
		t.Fatalf("BuildPlan() error = %v", err)
	}

	exec := newFakeExecutor()
	report, state := fixedRunner(exec).Run(context.Background(), plan, NewState(), nil)

	if containsCall(exec.calls, "install-skill:listings") {
		t.Error("a user-owned skill was installed — the ownership rule was not honoured")
	}
	if _, ok := state.OwnsSkill("listings"); ok {
		t.Error("state claims ownership of a skill Atelier never wrote")
	}

	var found bool
	for _, s := range report.Skipped {
		if s.ID == "listings" {
			found = true
		}
	}
	if !found {
		t.Error("user-owned skill missing from the skipped report")
	}
}

func TestPhase_String(t *testing.T) {
	tests := map[Phase]string{
		PhaseStarted:   "started",
		PhaseSucceeded: "succeeded",
		PhaseFailed:    "failed",
		PhaseSkipped:   "skipped",
	}
	for p, want := range tests {
		if got := p.String(); got != want {
			t.Errorf("Phase(%d).String() = %q, want %q", p, got, want)
		}
	}
}

func containsCall(calls []string, want string) bool {
	for _, c := range calls {
		if c == want {
			return true
		}
	}
	return false
}
