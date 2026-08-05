// Package setup implements Atelier's guided environment setup: the manifest that
// describes every installable thing, detection of what is already present, and
// the engine that turns the two into an ordered, reviewable plan.
//
// See docs/specs/2026-08-05-guided-setup-design.md for the full design.
package setup

import "fmt"

// currentManifestSchema is the only manifest schema version this build reads.
// A document declaring anything else is refused rather than guessed at.
const currentManifestSchema = 1

// ProviderKind identifies which install backend performs an action.
type ProviderKind int

const (
	// ProviderNone means the action declares no installer.
	ProviderNone ProviderKind = iota
	// ProviderWinget installs via the Windows Package Manager.
	ProviderWinget
	// ProviderNPM installs a global npm package.
	ProviderNPM
	// ProviderGitHubRelease downloads a published release asset and verifies it
	// against the release's checksums file.
	ProviderGitHubRelease
)

// String renders the provider kind for messages and logs.
func (k ProviderKind) String() string {
	switch k {
	case ProviderWinget:
		return "winget"
	case ProviderNPM:
		return "npm"
	case ProviderGitHubRelease:
		return "github-release"
	default:
		return "none"
	}
}

// Probe is a command invocation used to detect a tool, start a login, or verify
// authentication. It is a command plus arguments — never a shell string — so
// nothing in a manifest can be interpreted by a shell.
type Probe struct {
	Command string   `yaml:"command"`
	Args    []string `yaml:"args,omitempty"`
}

// IsZero reports whether the probe declares no command.
func (p Probe) IsZero() bool { return p.Command == "" }

// InstallAction is a typed install instruction. Exactly one field may be set,
// and each names a package for a known provider.
//
// This type is the enforcement point for design §5.1: a manifest cannot express
// a free-form command, so a compromised manifest can at worst cause a *named
// package* to be installed. It can never execute arbitrary code.
type InstallAction struct {
	Winget  string         `yaml:"winget,omitempty"`
	NPM     string         `yaml:"npm,omitempty"`
	Release *GitHubRelease `yaml:"github_release,omitempty"`
}

// GitHubRelease names a published release asset to download.
//
// Nothing here is a URL the manifest controls freely: the code builds
// api.github.com and the download URL from Repo, so a manifest can only point
// at a GitHub repository, never at an arbitrary host. The asset is always
// verified against the release's own checksums file before anything is
// extracted.
type GitHubRelease struct {
	// Repo is "owner/name".
	Repo string `yaml:"repo"`
	// Asset is the asset file name, with {version} substituted from the
	// resolved release tag (without a leading "v").
	Asset string `yaml:"asset"`
	// Checksums is the asset holding the checksum list.
	Checksums string `yaml:"checksums"`
	// Binary is the file to extract from the archive.
	Binary string `yaml:"binary"`
}

// Kind returns the provider this action targets and the package it names.
// An action with no field set returns (ProviderNone, "").
func (a InstallAction) Kind() (ProviderKind, string) {
	switch {
	case a.Winget != "":
		return ProviderWinget, a.Winget
	case a.NPM != "":
		return ProviderNPM, a.NPM
	case a.Release != nil:
		return ProviderGitHubRelease, a.Release.Repo
	default:
		return ProviderNone, ""
	}
}

// count reports how many install fields are set. Validation requires exactly one.
func (a InstallAction) count() int {
	n := 0
	if a.Winget != "" {
		n++
	}
	if a.NPM != "" {
		n++
	}
	if a.Release != nil {
		n++
	}
	return n
}

// PluginRef names a plugin to install into a tool that supports them.
//
// Like install actions, this is typed: the code builds the command from a fixed
// template, so a manifest names a marketplace and a plugin id and nothing else.
type PluginRef struct {
	Marketplace string `yaml:"marketplace"`
	ID          string `yaml:"id"`
}

// AuthSpec describes how a tool is authenticated and how that is confirmed.
// Login starts the (usually browser-based) flow; Verify is polled until it
// exits successfully. Setup does not report success until Verify passes.
type AuthSpec struct {
	Login  Probe `yaml:"login"`
	Verify Probe `yaml:"verify"`
}

// LauncherSpec mirrors config.Launcher. Installing a tool registers this entry
// in the user's ~/.atelier/config.yaml so it appears in the project actions menu.
type LauncherSpec struct {
	Label   string   `yaml:"label"`
	Command string   `yaml:"command"`
	Args    []string `yaml:"args,omitempty"`
}

// Tool is one installable program.
type Tool struct {
	ID       string        `yaml:"id"`
	Label    string        `yaml:"label"`
	Detect   Probe         `yaml:"detect"`
	Install  InstallAction `yaml:"install"`
	Requires []string      `yaml:"requires,omitempty"`
	Auth     *AuthSpec     `yaml:"auth,omitempty"`
	Launcher *LauncherSpec `yaml:"launcher,omitempty"`

	// Plugins are installed into this tool once it is present.
	Plugins []PluginRef `yaml:"plugins,omitempty"`

	// Instructions is where this tool reads its always-on guidance, relative to
	// the user's home directory (".claude/CLAUDE.md", ".codex/AGENTS.md").
	// Configs in a pack are installed into it as a delimited block.
	Instructions string `yaml:"instructions,omitempty"`

	// NeedsPath marks a tool that must be reachable by name rather than by
	// absolute path, because something else invokes it that way.
	NeedsPath bool `yaml:"needs_path,omitempty"`
}

// Config is a block of always-on guidance installed into a tool's instructions
// file. This is what carries the memory protocol and the delegation rules that
// keep a long conversation from compacting.
type Config struct {
	ID          string `yaml:"id"`
	Label       string `yaml:"label"`
	Description string `yaml:"description,omitempty"`
	Path        string `yaml:"path"`
	SHA256      string `yaml:"sha256"`
}

// Skill is one installable skill directory, content-addressed by SHA256 so a
// payload that does not match what the manifest promised is never written.
type Skill struct {
	ID          string `yaml:"id"`
	Label       string `yaml:"label"`
	Description string `yaml:"description,omitempty"`
	Category    string `yaml:"category,omitempty"`
	Path        string `yaml:"path"`
	SHA256      string `yaml:"sha256"`
}

// Pack is a named bundle of tools and skills — the answer to "what are you
// going to use this for?" asked once at the start of setup.
type Pack struct {
	ID      string   `yaml:"id"`
	Label   string   `yaml:"label"`
	Tools   []string `yaml:"tools,omitempty"`
	Skills  []string `yaml:"skills,omitempty"`
	Configs []string `yaml:"configs,omitempty"`
}

// Manifest is the single source of truth for setup, the extras catalog, updates,
// and the generated bootstrap prompt.
type Manifest struct {
	SchemaVersion int      `yaml:"schema_version"`
	Tools         []Tool   `yaml:"tools,omitempty"`
	Skills        []Skill  `yaml:"skills,omitempty"`
	Configs       []Config `yaml:"configs,omitempty"`
	Packs         []Pack   `yaml:"packs,omitempty"`
}

// Config returns the config with the given ID.
func (m Manifest) Config(id string) (Config, bool) {
	for _, c := range m.Configs {
		if c.ID == id {
			return c, true
		}
	}
	return Config{}, false
}

// ResolveConfigs returns the configs a pack names, in manifest order.
func (m Manifest) ResolveConfigs(pack Pack) ([]Config, error) {
	configs := make([]Config, 0, len(pack.Configs))
	for _, id := range pack.Configs {
		c, ok := m.Config(id)
		if !ok {
			return nil, fmt.Errorf("pack %q: references unknown config %q", pack.ID, id)
		}
		configs = append(configs, c)
	}
	return configs, nil
}

// Tool returns the tool with the given ID.
func (m Manifest) Tool(id string) (Tool, bool) {
	for _, t := range m.Tools {
		if t.ID == id {
			return t, true
		}
	}
	return Tool{}, false
}

// Skill returns the skill with the given ID.
func (m Manifest) Skill(id string) (Skill, bool) {
	for _, s := range m.Skills {
		if s.ID == id {
			return s, true
		}
	}
	return Skill{}, false
}

// Pack returns the pack with the given ID.
func (m Manifest) Pack(id string) (Pack, bool) {
	for _, p := range m.Packs {
		if p.ID == id {
			return p, true
		}
	}
	return Pack{}, false
}
