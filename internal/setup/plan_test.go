package setup

import (
	"testing"
	"time"
)

// planManifest is the fixture for planner tests: one dependency-free tool, one
// tool that depends on it and needs authentication, and two skills.
const planManifest = `
schema_version: 1

tools:
  - id: node
    label: Node.js
    detect: { command: node, args: ["--version"] }
    install: { winget: OpenJS.NodeJS.LTS }

  - id: claude-code
    label: Claude Code
    detect: { command: claude, args: ["--version"] }
    install: { winget: Anthropic.ClaudeCode }
    requires: [node]
    auth:
      login:  { command: claude, args: ["auth", "login"] }
      verify: { command: claude, args: ["auth", "status"] }
    launcher: { label: "Claude Code", command: claude }

skills:
  - id: listings
    label: Product listings
    path: packs/skills/listings
    sha256: 1111111111111111111111111111111111111111111111111111111111111111
  - id: notes
    label: Daily notes
    path: packs/skills/notes
    sha256: 2222222222222222222222222222222222222222222222222222222222222222

packs:
  - id: creator
    label: Creator
    tools: [node, claude-code]
    skills: [listings, notes]
`

func planFixture(t *testing.T) (Manifest, Pack) {
	t.Helper()
	m, err := ParseManifest([]byte(planManifest))
	if err != nil {
		t.Fatalf("ParseManifest() error = %v", err)
	}
	pack, ok := m.Pack("creator")
	if !ok {
		t.Fatal("Pack(creator) not found")
	}
	return m, pack
}

// findStep returns the step matching kind and id.
func findStep(t *testing.T, p Plan, kind StepKind, id string) Step {
	t.Helper()
	for _, s := range p.Steps {
		if s.Kind == kind && s.ID == id {
			return s
		}
	}
	t.Fatalf("no %s step for %q in plan; steps = %v", kind, id, stepSummary(p))
	return Step{}
}

func stepSummary(p Plan) []string {
	out := make([]string, 0, len(p.Steps))
	for _, s := range p.Steps {
		out = append(out, s.Kind.String()+":"+s.ID+"="+s.Status.String())
	}
	return out
}

func TestBuildPlan_FreshMachine(t *testing.T) {
	m, pack := planFixture(t)

	plan, err := BuildPlan(PlanInput{
		Manifest: m,
		Pack:     pack,
		Detected: map[string]Detection{},
		State:    NewState(),
	})
	if err != nil {
		t.Fatalf("BuildPlan() error = %v", err)
	}

	if !plan.HasWork() {
		t.Fatal("HasWork() = false on a fresh machine, want true")
	}
	for _, id := range []string{"node", "claude-code"} {
		if got := findStep(t, plan, StepInstallTool, id).Status; got != StepPending {
			t.Errorf("install %s status = %v, want pending", id, got)
		}
	}
	for _, id := range []string{"listings", "notes"} {
		if got := findStep(t, plan, StepInstallSkill, id).Status; got != StepPending {
			t.Errorf("install skill %s status = %v, want pending", id, got)
		}
	}
	if got := findStep(t, plan, StepAuth, "claude-code").Status; got != StepPending {
		t.Errorf("auth status = %v, want pending", got)
	}
}

// TestBuildPlan_Ordering pins the execution contract: dependencies before
// dependents, and authentication last.
func TestBuildPlan_Ordering(t *testing.T) {
	m, pack := planFixture(t)

	plan, err := BuildPlan(PlanInput{Manifest: m, Pack: pack, State: NewState()})
	if err != nil {
		t.Fatalf("BuildPlan() error = %v", err)
	}

	var nodeIdx, claudeIdx, authIdx, skillIdx = -1, -1, -1, -1
	for i, s := range plan.Steps {
		switch {
		case s.Kind == StepInstallTool && s.ID == "node":
			nodeIdx = i
		case s.Kind == StepInstallTool && s.ID == "claude-code":
			claudeIdx = i
		case s.Kind == StepInstallSkill && s.ID == "listings":
			skillIdx = i
		case s.Kind == StepAuth:
			authIdx = i
		}
	}

	if nodeIdx > claudeIdx {
		t.Errorf("node at %d must come before claude-code at %d", nodeIdx, claudeIdx)
	}
	if authIdx < claudeIdx {
		t.Errorf("auth at %d must come after its tool at %d", authIdx, claudeIdx)
	}
	if authIdx < skillIdx {
		t.Errorf("auth at %d must come last, after skills at %d", authIdx, skillIdx)
	}
}

func TestBuildPlan_AlreadyInstalledToolIsSkipped(t *testing.T) {
	m, pack := planFixture(t)

	plan, err := BuildPlan(PlanInput{
		Manifest: m,
		Pack:     pack,
		Detected: map[string]Detection{
			"node": {ToolID: "node", Present: true, Version: "v24.19.0"},
		},
		State: NewState(),
	})
	if err != nil {
		t.Fatalf("BuildPlan() error = %v", err)
	}

	step := findStep(t, plan, StepInstallTool, "node")
	if step.Status != StepAlreadyPresent {
		t.Errorf("node status = %v, want already-present", step.Status)
	}
	if step.Detail != "v24.19.0" {
		t.Errorf("node detail = %q, want the detected version", step.Detail)
	}
}

// TestBuildPlan_NeverOverwritesUserOwnedSkill is the §7 safety regression test.
// A skill directory that exists but is absent from install state belongs to the
// user, and must be left alone.
func TestBuildPlan_NeverOverwritesUserOwnedSkill(t *testing.T) {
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

	step := findStep(t, plan, StepInstallSkill, "listings")
	if step.Status != StepSkippedUserOwned {
		t.Fatalf("listings status = %v, want skipped-user-owned — Atelier must never "+
			"overwrite a skill it did not install", step.Status)
	}
	if step.Detail == "" {
		t.Error("skipped step must explain itself to the user")
	}

	// The skill we did not put there must not be in the executable set.
	for _, s := range plan.Pending() {
		if s.Kind == StepInstallSkill && s.ID == "listings" {
			t.Error("user-owned skill appears in Pending(), want it excluded")
		}
	}
}

func TestBuildPlan_OwnedSkillWithMatchingChecksumIsSkipped(t *testing.T) {
	m, pack := planFixture(t)

	state := NewState()
	state.RecordSkill("listings", "1111111111111111111111111111111111111111111111111111111111111111", time.Now())

	plan, err := BuildPlan(PlanInput{
		Manifest:       m,
		Pack:           pack,
		State:          state,
		SkillDirExists: func(string) bool { return true },
	})
	if err != nil {
		t.Fatalf("BuildPlan() error = %v", err)
	}

	if got := findStep(t, plan, StepInstallSkill, "listings").Status; got != StepAlreadyPresent {
		t.Errorf("listings status = %v, want already-present", got)
	}
}

func TestBuildPlan_OwnedSkillWithChangedChecksumIsUpdated(t *testing.T) {
	m, pack := planFixture(t)

	state := NewState()
	state.RecordSkill("listings", "9999999999999999999999999999999999999999999999999999999999999999", time.Now())

	plan, err := BuildPlan(PlanInput{
		Manifest:       m,
		Pack:           pack,
		State:          state,
		SkillDirExists: func(string) bool { return true },
	})
	if err != nil {
		t.Fatalf("BuildPlan() error = %v", err)
	}

	step := findStep(t, plan, StepInstallSkill, "listings")
	if step.Status != StepPending {
		t.Errorf("listings status = %v, want pending — Atelier may update its own file", step.Status)
	}
	if step.Detail != "update available" {
		t.Errorf("detail = %q, want %q", step.Detail, "update available")
	}
}

func TestBuildPlan_UnavailableProviderMarksStepsUnsupported(t *testing.T) {
	m, pack := planFixture(t)

	plan, err := BuildPlan(PlanInput{
		Manifest:          m,
		Pack:              pack,
		State:             NewState(),
		ProviderAvailable: func(ProviderKind) bool { return false },
	})
	if err != nil {
		t.Fatalf("BuildPlan() error = %v", err)
	}

	if got := findStep(t, plan, StepInstallTool, "node").Status; got != StepUnsupported {
		t.Errorf("node status = %v, want unsupported", got)
	}
	if len(plan.MissingProviders) != 1 || plan.MissingProviders[0] != ProviderWinget {
		t.Errorf("MissingProviders = %v, want [winget]", plan.MissingProviders)
	}
	// Nothing that depends on an uninstallable tool should be offered.
	for _, s := range plan.Pending() {
		if s.Kind == StepRegisterLauncher {
			t.Error("launcher registered for a tool that cannot be installed")
		}
	}
}

func TestBuildPlan_LauncherRegisteredForInstalledTool(t *testing.T) {
	m, pack := planFixture(t)

	plan, err := BuildPlan(PlanInput{
		Manifest: m,
		Pack:     pack,
		Detected: map[string]Detection{
			"claude-code": {ToolID: "claude-code", Present: true, Version: "2.1.222"},
		},
		State: NewState(),
	})
	if err != nil {
		t.Fatalf("BuildPlan() error = %v", err)
	}

	step := findStep(t, plan, StepRegisterLauncher, "claude-code")
	if step.Status != StepPending {
		t.Errorf("launcher status = %v, want pending", step.Status)
	}
	if step.Label != "Claude Code" {
		t.Errorf("launcher label = %q, want Claude Code", step.Label)
	}
}

func TestBuildPlan_FullyInstalledMachineHasNoWork(t *testing.T) {
	m, pack := planFixture(t)

	state := NewState()
	state.RecordSkill("listings", "1111111111111111111111111111111111111111111111111111111111111111", time.Now())
	state.RecordSkill("notes", "2222222222222222222222222222222222222222222222222222222222222222", time.Now())

	plan, err := BuildPlan(PlanInput{
		Manifest: m,
		Pack:     pack,
		Detected: map[string]Detection{
			"node":        {ToolID: "node", Present: true, Version: "v24"},
			"claude-code": {ToolID: "claude-code", Present: true, Version: "2.1"},
		},
		State:          state,
		SkillDirExists: func(string) bool { return true },
	})
	if err != nil {
		t.Fatalf("BuildPlan() error = %v", err)
	}

	// Launcher registration and auth remain pending — both are idempotent and
	// cheap, and auth still has to be confirmed.
	for _, s := range plan.Pending() {
		if s.Kind == StepInstallTool || s.Kind == StepInstallSkill {
			t.Errorf("step %s:%s is pending on a fully installed machine", s.Kind, s.ID)
		}
	}
}

func TestBuildPlan_UnknownPackReference(t *testing.T) {
	m, _ := planFixture(t)

	_, err := BuildPlan(PlanInput{
		Manifest: m,
		Pack:     Pack{ID: "ghost", Label: "Ghost", Tools: []string{"nope"}},
		State:    NewState(),
	})
	if err == nil {
		t.Fatal("BuildPlan() error = nil, want an error for an unknown tool reference")
	}
}

func TestStepKindAndStatus_String(t *testing.T) {
	kinds := map[StepKind]string{
		StepInstallTool:      "install-tool",
		StepRegisterLauncher: "register-launcher",
		StepInstallSkill:     "install-skill",
		StepAuth:             "auth",
	}
	for k, want := range kinds {
		if got := k.String(); got != want {
			t.Errorf("StepKind(%d).String() = %q, want %q", k, got, want)
		}
	}

	statuses := map[StepStatus]string{
		StepPending:          "pending",
		StepAlreadyPresent:   "already-present",
		StepSkippedUserOwned: "skipped-user-owned",
		StepUnsupported:      "unsupported",
	}
	for s, want := range statuses {
		if got := s.String(); got != want {
			t.Errorf("StepStatus(%d).String() = %q, want %q", s, got, want)
		}
	}
}
