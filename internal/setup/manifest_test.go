package setup

import (
	"strings"
	"testing"
)

// validManifest is the reference document every "happy path" test parses.
// It intentionally exercises every optional field at least once.
const validManifest = `
schema_version: 1

tools:
  - id: node
    label: Node.js
    detect: { command: node, args: ["--version"] }
    install: { winget: OpenJS.NodeJS.LTS }

  - id: claude-code
    label: Claude Code
    detect: { command: claude, args: ["--version"] }
    install: { npm: "@anthropic-ai/claude-code" }
    requires: [node]
    auth:
      login:  { command: claude, args: ["login"] }
      verify: { command: claude, args: ["auth", "status"] }
    launcher: { label: "Claude Code", command: claude }

skills:
  - id: ecommerce-listings
    label: Product listings
    description: Writes product copy for an online shop.
    category: business
    path: packs/skills/ecommerce-listings
    sha256: 0000000000000000000000000000000000000000000000000000000000000000

packs:
  - id: creator
    label: Work and personal organisation
    tools: [node, claude-code]
    skills: [ecommerce-listings]
`

func TestParseManifest_Valid(t *testing.T) {
	m, err := ParseManifest([]byte(validManifest))
	if err != nil {
		t.Fatalf("ParseManifest() error = %v, want nil", err)
	}

	if m.SchemaVersion != currentManifestSchema {
		t.Errorf("SchemaVersion = %d, want %d", m.SchemaVersion, currentManifestSchema)
	}
	if got, want := len(m.Tools), 2; got != want {
		t.Fatalf("len(Tools) = %d, want %d", got, want)
	}

	node := m.Tools[0]
	if node.ID != "node" || node.Label != "Node.js" {
		t.Errorf("Tools[0] id/label = %q/%q, want node/Node.js", node.ID, node.Label)
	}
	if node.Detect.Command != "node" || len(node.Detect.Args) != 1 || node.Detect.Args[0] != "--version" {
		t.Errorf("Tools[0].Detect = %+v, want {node [--version]}", node.Detect)
	}
	if node.Install.Winget != "OpenJS.NodeJS.LTS" {
		t.Errorf("Tools[0].Install.Winget = %q, want OpenJS.NodeJS.LTS", node.Install.Winget)
	}

	claude := m.Tools[1]
	if len(claude.Requires) != 1 || claude.Requires[0] != "node" {
		t.Errorf("Tools[1].Requires = %v, want [node]", claude.Requires)
	}
	if claude.Auth == nil {
		t.Fatal("Tools[1].Auth = nil, want non-nil")
	}
	if claude.Auth.Login.Command != "claude" || claude.Auth.Verify.Command != "claude" {
		t.Errorf("Tools[1].Auth = %+v, want claude login/verify", claude.Auth)
	}
	if claude.Launcher == nil || claude.Launcher.Label != "Claude Code" {
		t.Errorf("Tools[1].Launcher = %+v, want label Claude Code", claude.Launcher)
	}

	if got, want := len(m.Skills), 1; got != want {
		t.Fatalf("len(Skills) = %d, want %d", got, want)
	}
	if m.Skills[0].Category != "business" {
		t.Errorf("Skills[0].Category = %q, want business", m.Skills[0].Category)
	}

	if got, want := len(m.Packs), 1; got != want {
		t.Fatalf("len(Packs) = %d, want %d", got, want)
	}
	if got, want := len(m.Packs[0].Tools), 2; got != want {
		t.Errorf("len(Packs[0].Tools) = %d, want %d", got, want)
	}
}

// TestParseManifest_Rejects is the security-critical table: every one of these
// documents must be refused, because each represents a way a malformed or
// hostile manifest could make the engine do something unintended.
func TestParseManifest_Rejects(t *testing.T) {
	tests := []struct {
		name    string
		yaml    string
		wantErr string
	}{
		{
			name:    "malformed yaml",
			yaml:    "schema_version: 1\ntools: [{{{",
			wantErr: "parse",
		},
		{
			name:    "unknown schema version",
			yaml:    "schema_version: 99\n",
			wantErr: "schema version",
		},
		{
			name:    "missing schema version",
			yaml:    "tools: []\n",
			wantErr: "schema version",
		},
		{
			name: "tool with no install action",
			yaml: `
schema_version: 1
tools:
  - id: node
    label: Node.js
    detect: { command: node }
`,
			wantErr: "exactly one install action",
		},
		{
			name: "tool with two install actions",
			yaml: `
schema_version: 1
tools:
  - id: node
    label: Node.js
    detect: { command: node }
    install: { winget: A, npm: B }
`,
			wantErr: "exactly one install action",
		},
		{
			name: "tool with no detect probe",
			yaml: `
schema_version: 1
tools:
  - id: node
    label: Node.js
    install: { winget: A }
`,
			wantErr: "detect",
		},
		{
			name: "tool with empty id",
			yaml: `
schema_version: 1
tools:
  - id: ""
    label: Node.js
    detect: { command: node }
    install: { winget: A }
`,
			wantErr: "id",
		},
		{
			name: "duplicate tool id",
			yaml: `
schema_version: 1
tools:
  - id: node
    label: A
    detect: { command: node }
    install: { winget: A }
  - id: node
    label: B
    detect: { command: node }
    install: { winget: B }
`,
			wantErr: "duplicate",
		},
		{
			name: "requires unknown tool",
			yaml: `
schema_version: 1
tools:
  - id: claude
    label: Claude
    detect: { command: claude }
    install: { npm: x }
    requires: [ghost]
`,
			wantErr: "unknown tool",
		},
		{
			name: "dependency cycle",
			yaml: `
schema_version: 1
tools:
  - id: a
    label: A
    detect: { command: a }
    install: { winget: A }
    requires: [b]
  - id: b
    label: B
    detect: { command: b }
    install: { winget: B }
    requires: [a]
`,
			wantErr: "cycle",
		},
		{
			name: "auth missing verify probe",
			yaml: `
schema_version: 1
tools:
  - id: claude
    label: Claude
    detect: { command: claude }
    install: { npm: x }
    auth:
      login: { command: claude, args: ["login"] }
`,
			wantErr: "verify",
		},
		{
			name: "skill without checksum",
			yaml: `
schema_version: 1
skills:
  - id: s1
    label: S1
    path: packs/skills/s1
`,
			wantErr: "sha256",
		},
		{
			name: "skill with malformed checksum",
			yaml: `
schema_version: 1
skills:
  - id: s1
    label: S1
    path: packs/skills/s1
    sha256: "not-a-hash"
`,
			wantErr: "sha256",
		},
		{
			name: "skill path escaping the repository",
			yaml: `
schema_version: 1
skills:
  - id: s1
    label: S1
    path: ../../etc/passwd
    sha256: 0000000000000000000000000000000000000000000000000000000000000000
`,
			wantErr: "path",
		},
		{
			name: "skill with absolute path",
			yaml: `
schema_version: 1
skills:
  - id: s1
    label: S1
    path: /etc/passwd
    sha256: 0000000000000000000000000000000000000000000000000000000000000000
`,
			wantErr: "path",
		},
		{
			name: "pack referencing unknown tool",
			yaml: `
schema_version: 1
packs:
  - id: creator
    label: Creator
    tools: [ghost]
`,
			wantErr: "unknown tool",
		},
		{
			name: "pack referencing unknown skill",
			yaml: `
schema_version: 1
packs:
  - id: creator
    label: Creator
    skills: [ghost]
`,
			wantErr: "unknown skill",
		},
		{
			name: "duplicate pack id",
			yaml: `
schema_version: 1
packs:
  - id: creator
    label: A
  - id: creator
    label: B
`,
			wantErr: "duplicate",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := ParseManifest([]byte(tt.yaml))
			if err == nil {
				t.Fatalf("ParseManifest() error = nil, want error containing %q", tt.wantErr)
			}
			if !strings.Contains(strings.ToLower(err.Error()), strings.ToLower(tt.wantErr)) {
				t.Errorf("ParseManifest() error = %q, want it to contain %q", err, tt.wantErr)
			}
		})
	}
}

// TestInstallAction_Kind pins the typed-action contract from design §5.1:
// an action resolves to a known provider kind and a package name, and nothing
// in the manifest can express a free-form command.
func TestInstallAction_Kind(t *testing.T) {
	tests := []struct {
		name     string
		action   InstallAction
		wantKind ProviderKind
		wantPkg  string
	}{
		{"winget", InstallAction{Winget: "OpenJS.NodeJS.LTS"}, ProviderWinget, "OpenJS.NodeJS.LTS"},
		{"npm", InstallAction{NPM: "@anthropic-ai/claude-code"}, ProviderNPM, "@anthropic-ai/claude-code"},
		{"empty", InstallAction{}, ProviderNone, ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			kind, pkg := tt.action.Kind()
			if kind != tt.wantKind {
				t.Errorf("Kind() kind = %v, want %v", kind, tt.wantKind)
			}
			if pkg != tt.wantPkg {
				t.Errorf("Kind() pkg = %q, want %q", pkg, tt.wantPkg)
			}
		})
	}
}

func TestManifest_Lookups(t *testing.T) {
	m, err := ParseManifest([]byte(validManifest))
	if err != nil {
		t.Fatalf("ParseManifest() error = %v", err)
	}

	t.Run("tool found", func(t *testing.T) {
		tool, ok := m.Tool("claude-code")
		if !ok {
			t.Fatal("Tool(claude-code) ok = false, want true")
		}
		if tool.Label != "Claude Code" {
			t.Errorf("Tool(claude-code).Label = %q, want Claude Code", tool.Label)
		}
	})

	t.Run("tool missing", func(t *testing.T) {
		if _, ok := m.Tool("ghost"); ok {
			t.Error("Tool(ghost) ok = true, want false")
		}
	})

	t.Run("skill found", func(t *testing.T) {
		if _, ok := m.Skill("ecommerce-listings"); !ok {
			t.Error("Skill(ecommerce-listings) ok = false, want true")
		}
	})

	t.Run("pack found", func(t *testing.T) {
		pack, ok := m.Pack("creator")
		if !ok {
			t.Fatal("Pack(creator) ok = false, want true")
		}
		if len(pack.Tools) != 2 {
			t.Errorf("Pack(creator).Tools = %v, want 2 entries", pack.Tools)
		}
	})

	t.Run("pack missing", func(t *testing.T) {
		if _, ok := m.Pack("ghost"); ok {
			t.Error("Pack(ghost) ok = true, want false")
		}
	})
}

// TestManifest_ResolveToolsInOrder pins that a pack's tools come back in
// dependency order, so the runner can execute the plan top to bottom.
func TestManifest_ResolveToolsInOrder(t *testing.T) {
	m, err := ParseManifest([]byte(validManifest))
	if err != nil {
		t.Fatalf("ParseManifest() error = %v", err)
	}

	pack, _ := m.Pack("creator")
	ordered, err := m.ResolveTools(pack)
	if err != nil {
		t.Fatalf("ResolveTools() error = %v, want nil", err)
	}

	if len(ordered) != 2 {
		t.Fatalf("ResolveTools() len = %d, want 2", len(ordered))
	}
	if ordered[0].ID != "node" || ordered[1].ID != "claude-code" {
		t.Errorf("ResolveTools() order = [%s %s], want [node claude-code]", ordered[0].ID, ordered[1].ID)
	}
}

// TestManifest_ResolveTools_PullsInDependencies covers a pack that names a tool
// whose dependency it does not list: the dependency must still be installed.
func TestManifest_ResolveTools_PullsInDependencies(t *testing.T) {
	const y = `
schema_version: 1
tools:
  - id: node
    label: Node.js
    detect: { command: node }
    install: { winget: N }
  - id: claude
    label: Claude
    detect: { command: claude }
    install: { npm: c }
    requires: [node]
packs:
  - id: minimal
    label: Minimal
    tools: [claude]
`
	m, err := ParseManifest([]byte(y))
	if err != nil {
		t.Fatalf("ParseManifest() error = %v", err)
	}

	pack, _ := m.Pack("minimal")
	ordered, err := m.ResolveTools(pack)
	if err != nil {
		t.Fatalf("ResolveTools() error = %v", err)
	}

	if len(ordered) != 2 {
		t.Fatalf("ResolveTools() len = %d, want 2 (dependency pulled in)", len(ordered))
	}
	if ordered[0].ID != "node" {
		t.Errorf("ResolveTools()[0] = %s, want node to be installed first", ordered[0].ID)
	}
}
