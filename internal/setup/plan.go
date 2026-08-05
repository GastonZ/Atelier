package setup

import "fmt"

// StepKind identifies what a plan step does.
type StepKind int

const (
	// StepInstallTool installs one tool through its typed install action.
	StepInstallTool StepKind = iota
	// StepRegisterLauncher adds a tool's launcher to ~/.atelier/config.yaml.
	StepRegisterLauncher
	// StepInstallPlugin installs a plugin into a tool that supports them.
	StepInstallPlugin
	// StepInstallConfig writes always-on guidance into a tool's instructions
	// file, as a delimited block.
	StepInstallConfig
	// StepInstallSkill writes one skill directory under ~/.claude/skills.
	StepInstallSkill
	// StepAuth runs a tool's login flow and polls its verify probe.
	StepAuth
)

// String renders the step kind for messages and golden tests.
func (k StepKind) String() string {
	switch k {
	case StepInstallTool:
		return "install-tool"
	case StepRegisterLauncher:
		return "register-launcher"
	case StepInstallPlugin:
		return "install-plugin"
	case StepInstallConfig:
		return "install-config"
	case StepInstallSkill:
		return "install-skill"
	case StepAuth:
		return "auth"
	default:
		return "unknown"
	}
}

// StepStatus is what the planner decided about a step before anything runs.
type StepStatus int

const (
	// StepPending will be executed.
	StepPending StepStatus = iota
	// StepAlreadyPresent was detected on the machine; it will not be touched.
	StepAlreadyPresent
	// StepSkippedUserOwned exists on disk but Atelier did not install it.
	// This is the §7 safety rule: never overwrite what the user already had.
	StepSkippedUserOwned
	// StepUnsupported cannot run here, e.g. its provider is unavailable.
	StepUnsupported
)

// String renders the step status for messages and golden tests.
func (s StepStatus) String() string {
	switch s {
	case StepPending:
		return "pending"
	case StepAlreadyPresent:
		return "already-present"
	case StepSkippedUserOwned:
		return "skipped-user-owned"
	case StepUnsupported:
		return "unsupported"
	default:
		return "unknown"
	}
}

// Step is one reviewable unit of work. The preflight screen renders the whole
// list before anything is written, so the user always sees what will happen.
type Step struct {
	Kind   StepKind
	ID     string
	Label  string
	Status StepStatus
	Detail string

	Tool   *Tool
	Skill  *Skill
	Config *Config
	Plugin *PluginRef
}

// Plan is the complete, ordered set of steps for one pack.
type Plan struct {
	Pack             Pack
	Steps            []Step
	MissingProviders []ProviderKind
}

// Pending returns only the steps that will actually execute.
func (p Plan) Pending() []Step {
	var out []Step
	for _, s := range p.Steps {
		if s.Status == StepPending {
			out = append(out, s)
		}
	}
	return out
}

// HasWork reports whether anything would be executed.
func (p Plan) HasWork() bool { return len(p.Pending()) > 0 }

// PlanInput carries everything BuildPlan needs. Every external fact arrives as
// data or as an injected function, which keeps BuildPlan a pure function and
// makes it the densest, cheapest part of the engine to test.
type PlanInput struct {
	Manifest Manifest
	Pack     Pack
	Detected map[string]Detection

	// State is what Atelier installed previously.
	State State

	// SkillDirExists reports whether a skill's target directory is already on
	// disk. Combined with State, this distinguishes "we installed it" from
	// "the user already had it".
	SkillDirExists func(skillID string) bool

	// ProviderAvailable reports whether an install provider can run here.
	ProviderAvailable func(ProviderKind) bool

	// InstructionsUserOwned reports whether a tool's instructions file already
	// holds content Atelier did not write. Such a file is left untouched.
	InstructionsUserOwned func(toolID string) bool
}

// BuildPlan turns a pack plus detected machine state into an ordered plan.
//
// Ordering is deliberate: tools first in dependency order, then their launcher
// registrations, then skills, then authentication last — because logging in is
// only meaningful once the tool it authenticates exists.
func BuildPlan(in PlanInput) (Plan, error) {
	tools, err := in.Manifest.ResolveTools(in.Pack)
	if err != nil {
		return Plan{}, err
	}
	skills, err := in.Manifest.ResolveSkills(in.Pack)
	if err != nil {
		return Plan{}, err
	}
	configs, err := in.Manifest.ResolveConfigs(in.Pack)
	if err != nil {
		return Plan{}, err
	}

	plan := Plan{Pack: in.Pack}
	plan.MissingProviders = in.missingProviders(tools)

	for i := range tools {
		plan.Steps = append(plan.Steps, in.toolStep(tools[i]))
	}
	for i := range tools {
		if step, ok := in.launcherStep(tools[i]); ok {
			plan.Steps = append(plan.Steps, step)
		}
	}
	// Plugins come after every tool is installed: the engram plugin's MCP entry
	// invokes the engram binary, so the binary has to exist first.
	for i := range tools {
		plan.Steps = append(plan.Steps, in.pluginSteps(tools[i])...)
	}
	// Guidance is installed into each tool that reads an instructions file, so
	// a pack covering two assistants configures both.
	for i := range configs {
		plan.Steps = append(plan.Steps, in.configSteps(configs[i], tools)...)
	}
	for i := range skills {
		plan.Steps = append(plan.Steps, in.skillStep(skills[i]))
	}
	for i := range tools {
		if step, ok := in.authStep(tools[i]); ok {
			plan.Steps = append(plan.Steps, step)
		}
	}
	return plan, nil
}

// pluginSteps emits one step per plugin the tool declares.
func (in PlanInput) pluginSteps(t Tool) []Step {
	if !in.toolWillBePresent(t) {
		return nil
	}
	steps := make([]Step, 0, len(t.Plugins))
	for i := range t.Plugins {
		p := t.Plugins[i]
		steps = append(steps, Step{
			Kind:   StepInstallPlugin,
			ID:     p.ID,
			Label:  p.ID,
			Status: StepPending,
			Tool:   &t,
			Plugin: &p,
		})
	}
	return steps
}

// configSteps emits one step per (config, tool-with-instructions) pair.
func (in PlanInput) configSteps(c Config, tools []Tool) []Step {
	var steps []Step
	for i := range tools {
		t := tools[i]
		if t.Instructions == "" || !in.toolWillBePresent(t) {
			continue
		}
		step := Step{
			Kind:   StepInstallConfig,
			ID:     c.ID + "@" + t.ID,
			Label:  c.Label,
			Status: StepPending,
			Detail: t.Label,
			Tool:   &t,
			Config: &c,
		}
		if in.instructionsUserOwned(t.ID) {
			step.Status = StepSkippedUserOwned
			step.Detail = t.Label + " ya tiene instrucciones propias — se dejan intactas"
		}
		steps = append(steps, step)
	}
	return steps
}

// instructionsUserOwned defaults to false when no probe was injected.
func (in PlanInput) instructionsUserOwned(toolID string) bool {
	if in.InstructionsUserOwned == nil {
		return false
	}
	return in.InstructionsUserOwned(toolID)
}

// toolWillBePresent reports whether the tool is already installed or can be.
func (in PlanInput) toolWillBePresent(t Tool) bool {
	if det, ok := in.Detected[t.ID]; ok && det.Present {
		return true
	}
	kind, _ := t.Install.Kind()
	return in.providerAvailable(kind)
}

// toolStep decides what to do about one tool.
func (in PlanInput) toolStep(t Tool) Step {
	step := Step{
		Kind:  StepInstallTool,
		ID:    t.ID,
		Label: t.Label,
		Tool:  &t,
	}

	if det, ok := in.Detected[t.ID]; ok && det.Present {
		step.Status = StepAlreadyPresent
		step.Detail = det.Version
		return step
	}

	kind, _ := t.Install.Kind()
	if !in.providerAvailable(kind) {
		step.Status = StepUnsupported
		step.Detail = fmt.Sprintf("%s is not available on this machine", kind)
		return step
	}

	step.Status = StepPending
	return step
}

// launcherStep registers a tool's launcher, unless the tool cannot be installed
// at all — a launcher pointing at a missing command is worse than no launcher.
func (in PlanInput) launcherStep(t Tool) (Step, bool) {
	if t.Launcher == nil || !in.toolWillBePresent(t) {
		return Step{}, false
	}
	return Step{
		Kind:   StepRegisterLauncher,
		ID:     t.ID,
		Label:  t.Launcher.Label,
		Status: StepPending,
		Tool:   &t,
	}, true
}

// skillStep applies the §7 ownership rule.
func (in PlanInput) skillStep(s Skill) Step {
	step := Step{
		Kind:  StepInstallSkill,
		ID:    s.ID,
		Label: s.Label,
		Skill: &s,
	}

	if owned, ok := in.State.OwnsSkill(s.ID); ok {
		if owned.SHA256 == s.SHA256 {
			step.Status = StepAlreadyPresent
			return step
		}
		// We installed it and the manifest has moved on — updating our own
		// file is safe.
		step.Status = StepPending
		step.Detail = "update available"
		return step
	}

	if in.skillDirExists(s.ID) {
		step.Status = StepSkippedUserOwned
		step.Detail = "already on disk and not installed by Atelier — left untouched"
		return step
	}

	step.Status = StepPending
	return step
}

// authStep is emitted for any tool that declares authentication.
func (in PlanInput) authStep(t Tool) (Step, bool) {
	if t.Auth == nil {
		return Step{}, false
	}
	step := Step{
		Kind:   StepAuth,
		ID:     t.ID,
		Label:  t.Label,
		Status: StepPending,
		Tool:   &t,
	}
	// A tool that cannot be installed cannot be logged into either.
	if !in.toolWillBePresent(t) {
		step.Status = StepUnsupported
		step.Detail = "tool cannot be installed on this machine"
	}
	return step, true
}

// missingProviders reports the providers this plan needs but cannot use.
func (in PlanInput) missingProviders(tools []Tool) []ProviderKind {
	var missing []ProviderKind
	for _, k := range RequiredProviders(tools) {
		if !in.providerAvailable(k) {
			missing = append(missing, k)
		}
	}
	return missing
}

// providerAvailable defaults to "available" when no probe was injected, so
// tests that do not care about providers stay short.
func (in PlanInput) providerAvailable(k ProviderKind) bool {
	if k == ProviderNone {
		return false
	}
	if in.ProviderAvailable == nil {
		return true
	}
	return in.ProviderAvailable(k)
}

// skillDirExists defaults to "does not exist" when no probe was injected.
func (in PlanInput) skillDirExists(id string) bool {
	if in.SkillDirExists == nil {
		return false
	}
	return in.SkillDirExists(id)
}
