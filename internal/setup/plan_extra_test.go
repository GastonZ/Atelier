package setup

import "testing"

// soulManifest mirrors the shipped creator pack: an assistant, memory, and the
// guidance that keeps a conversation from compacting.
const soulManifest = `
schema_version: 1

tools:
  - id: claude-code
    label: Claude Code
    detect: { command: claude, args: ["--version"] }
    install: { winget: Anthropic.ClaudeCode }
    instructions: ".claude/CLAUDE.md"
    auth:
      login:  { command: claude, args: ["auth", "login"] }
      verify: { command: claude, args: ["auth", "status"] }
    launcher: { label: "Claude Code", command: claude }
    plugins:
      - marketplace: Gentleman-Programming/engram
        id: engram@engram

  - id: codex
    label: Codex
    detect: { command: codex, args: ["--version"] }
    install: { winget: OpenAI.Codex }
    instructions: ".codex/AGENTS.md"

  - id: engram
    label: Memoria
    detect: { command: engram, args: ["--version"] }
    needs_path: true
    install:
      github_release:
        repo: Gentleman-Programming/engram
        asset: "engram_{version}_windows_amd64.zip"
        checksums: checksums.txt
        binary: engram.exe

configs:
  - id: orquestador
    label: Memoria y delegación
    path: configs/orquestador.md
    sha256: 3333333333333333333333333333333333333333333333333333333333333333

packs:
  - id: creator
    label: Creator
    tools: [claude-code, engram]
    configs: [orquestador]

  - id: both
    label: Ambos asistentes
    tools: [claude-code, codex, engram]
    configs: [orquestador]
`

func soulFixture(t *testing.T, packID string) (Manifest, Pack) {
	t.Helper()
	m, err := ParseManifest([]byte(soulManifest))
	if err != nil {
		t.Fatalf("ParseManifest() error = %v", err)
	}
	pack, ok := m.Pack(packID)
	if !ok {
		t.Fatalf("pack %q not found", packID)
	}
	return m, pack
}

func TestBuildPlan_InstallsPluginsAndConfig(t *testing.T) {
	m, pack := soulFixture(t, "creator")

	plan, err := BuildPlan(PlanInput{Manifest: m, Pack: pack, State: NewState()})
	if err != nil {
		t.Fatalf("BuildPlan() error = %v", err)
	}

	if got := findStep(t, plan, StepInstallPlugin, "engram@engram").Status; got != StepPending {
		t.Errorf("engram plugin status = %v, want pending", got)
	}
	if got := findStep(t, plan, StepInstallConfig, "orquestador@claude-code").Status; got != StepPending {
		t.Errorf("config status = %v, want pending", got)
	}
}

// TestBuildPlan_PluginComesAfterItsBinary pins the ordering that makes engram
// actually work: the plugin's MCP entry invokes the engram binary, so the
// binary has to be installed first.
func TestBuildPlan_PluginComesAfterItsBinary(t *testing.T) {
	m, pack := soulFixture(t, "creator")

	plan, err := BuildPlan(PlanInput{Manifest: m, Pack: pack, State: NewState()})
	if err != nil {
		t.Fatalf("BuildPlan() error = %v", err)
	}

	engramIdx, pluginIdx := -1, -1
	for i, s := range plan.Steps {
		switch {
		case s.Kind == StepInstallTool && s.ID == "engram":
			engramIdx = i
		case s.Kind == StepInstallPlugin:
			pluginIdx = i
		}
	}

	if engramIdx == -1 || pluginIdx == -1 {
		t.Fatalf("missing steps; plan = %v", stepSummary(plan))
	}
	if engramIdx > pluginIdx {
		t.Errorf("engram binary at %d installs after its plugin at %d — the plugin would "+
			"register an MCP server that cannot start", engramIdx, pluginIdx)
	}
}

// TestBuildPlan_ConfigGoesToEveryAssistant covers a pack with two assistants:
// each one reads a different instructions file and both must be configured.
func TestBuildPlan_ConfigGoesToEveryAssistant(t *testing.T) {
	m, pack := soulFixture(t, "both")

	plan, err := BuildPlan(PlanInput{Manifest: m, Pack: pack, State: NewState()})
	if err != nil {
		t.Fatalf("BuildPlan() error = %v", err)
	}

	for _, id := range []string{"orquestador@claude-code", "orquestador@codex"} {
		if got := findStep(t, plan, StepInstallConfig, id).Status; got != StepPending {
			t.Errorf("config step %q status = %v, want pending", id, got)
		}
	}
}

// TestBuildPlan_NoConfigForToolWithoutInstructions keeps the planner from
// emitting a step with nowhere to write.
func TestBuildPlan_NoConfigForToolWithoutInstructions(t *testing.T) {
	m, pack := soulFixture(t, "creator")

	plan, err := BuildPlan(PlanInput{Manifest: m, Pack: pack, State: NewState()})
	if err != nil {
		t.Fatalf("BuildPlan() error = %v", err)
	}

	for _, s := range plan.Steps {
		if s.Kind == StepInstallConfig && s.Tool != nil && s.Tool.ID == "engram" {
			t.Error("a config step targets engram, which reads no instructions file")
		}
	}
}

func TestBuildPlan_NoPluginsWhenToolCannotBeInstalled(t *testing.T) {
	m, pack := soulFixture(t, "creator")

	plan, err := BuildPlan(PlanInput{
		Manifest:          m,
		Pack:              pack,
		State:             NewState(),
		ProviderAvailable: func(ProviderKind) bool { return false },
	})
	if err != nil {
		t.Fatalf("BuildPlan() error = %v", err)
	}

	for _, s := range plan.Steps {
		if s.Kind == StepInstallPlugin {
			t.Error("a plugin step was planned for a tool that cannot be installed")
		}
		if s.Kind == StepInstallConfig {
			t.Error("a config step was planned for a tool that cannot be installed")
		}
	}
}

// TestBuildPlan_NeverOverwritesUserInstructions is the regression test for the
// maintainer's own machine. His ~/.claude/CLAUDE.md is 25 KB of personal rules;
// adding a second, simpler orchestrator block beside them would hand Claude two
// manuals that disagree. If the file is theirs, we do not touch it.
func TestBuildPlan_NeverOverwritesUserInstructions(t *testing.T) {
	m, pack := soulFixture(t, "creator")

	plan, err := BuildPlan(PlanInput{
		Manifest:              m,
		Pack:                  pack,
		State:                 NewState(),
		InstructionsUserOwned: func(toolID string) bool { return toolID == "claude-code" },
	})
	if err != nil {
		t.Fatalf("BuildPlan() error = %v", err)
	}

	step := findStep(t, plan, StepInstallConfig, "orquestador@claude-code")
	if step.Status != StepSkippedUserOwned {
		t.Fatalf("config status = %v, want skipped-user-owned", step.Status)
	}
	if step.Detail == "" {
		t.Error("a skipped step must explain itself to the user")
	}

	for _, s := range plan.Pending() {
		if s.Kind == StepInstallConfig {
			t.Error("a user-owned instructions file appears in the executable set")
		}
	}
}

func TestBuildPlan_UnknownConfigReference(t *testing.T) {
	m, _ := soulFixture(t, "creator")

	_, err := BuildPlan(PlanInput{
		Manifest: m,
		Pack:     Pack{ID: "x", Label: "X", Configs: []string{"ghost"}},
		State:    NewState(),
	})
	if err == nil {
		t.Fatal("BuildPlan() error = nil for an unknown config reference, want an error")
	}
}

func TestRunner_ExecutesPluginAndConfigSteps(t *testing.T) {
	m, pack := soulFixture(t, "creator")
	plan, err := BuildPlan(PlanInput{Manifest: m, Pack: pack, State: NewState()})
	if err != nil {
		t.Fatalf("BuildPlan() error = %v", err)
	}

	exec := newFakeExecutor()
	report, _ := fixedRunner(exec).Run(t.Context(), plan, NewState(), nil)

	if !report.OK() {
		t.Fatalf("Report.OK() = false, failures = %v", report.Failed)
	}
	if !containsCall(exec.calls, "install-plugin:claude-code/engram@engram") {
		t.Errorf("calls = %v, want the engram plugin installed", exec.calls)
	}
	if !containsCall(exec.calls, "install-config:orquestador@claude-code") {
		t.Errorf("calls = %v, want the orchestrator config installed", exec.calls)
	}
}

func TestStepKind_StringForNewKinds(t *testing.T) {
	tests := map[StepKind]string{
		StepInstallPlugin: "install-plugin",
		StepInstallConfig: "install-config",
	}
	for k, want := range tests {
		if got := k.String(); got != want {
			t.Errorf("StepKind(%d).String() = %q, want %q", k, got, want)
		}
	}
}
