package packs

import (
	"crypto/sha256"
	"encoding/hex"
	"io/fs"
	"testing"

	"github.com/gastonz/atelier/internal/setup"
)

func parse(t *testing.T) setup.Manifest {
	t.Helper()
	m, err := setup.ParseManifest(Manifest())
	if err != nil {
		t.Fatalf("the manifest shipped in this binary does not parse: %v", err)
	}
	return m
}

func TestEmbeddedManifestParses(t *testing.T) {
	m := parse(t)
	for _, id := range []string{"creator", "developer"} {
		if _, ok := m.Pack(id); !ok {
			t.Errorf("manifest is missing the %q pack", id)
		}
	}
}

// TestCreatorPackDeliversTheSoul pins the product decision: a non-technical
// user gets an assistant plus memory plus the rules that keep a conversation
// from compacting — and is not handed developer tooling.
func TestCreatorPackDeliversTheSoul(t *testing.T) {
	m := parse(t)
	pack, ok := m.Pack("creator")
	if !ok {
		t.Fatal("no creator pack")
	}

	tools, err := m.ResolveTools(pack)
	if err != nil {
		t.Fatalf("ResolveTools() error = %v", err)
	}

	has := map[string]bool{}
	for _, tool := range tools {
		has[tool.ID] = true
	}

	if !has["engram"] {
		t.Error("the creator pack does not install engram — without memory there is no point")
	}
	for _, devTool := range []string{"git", "node", "go"} {
		if has[devTool] {
			t.Errorf("the creator pack installs %q, which a non-developer has no use for", devTool)
		}
	}
	if len(pack.Configs) == 0 {
		t.Error("the creator pack installs no orchestrator config — memory would exist but go unused")
	}
	if len(pack.Skills) != 0 {
		t.Errorf("the creator pack declares skills %v; skills were scoped to the developer pack", pack.Skills)
	}
}

func TestEveryToolWithAuthDeclaresBothProbes(t *testing.T) {
	for _, tool := range parse(t).Tools {
		if tool.Auth == nil {
			continue
		}
		if tool.Auth.Login.IsZero() || tool.Auth.Verify.IsZero() {
			t.Errorf("tool %q declares auth without both probes", tool.ID)
		}
	}
}

// TestEmbeddedPayloadChecksumsMatch is the drift guard: editing a payload
// without updating its sha256 would make every install fail verification on the
// user's machine. This fails at build time instead.
func TestEmbeddedPayloadChecksumsMatch(t *testing.T) {
	m := parse(t)

	type payload struct{ id, path, sha string }
	var payloads []payload
	for _, c := range m.Configs {
		payloads = append(payloads, payload{c.ID, c.Path, c.SHA256})
	}
	for _, s := range m.Skills {
		payloads = append(payloads, payload{s.ID, s.Path, s.SHA256})
	}

	if len(payloads) == 0 {
		t.Fatal("the manifest declares no payloads at all")
	}

	for _, p := range payloads {
		t.Run(p.id, func(t *testing.T) {
			data, err := fs.ReadFile(Payloads(), p.path)
			if err != nil {
				t.Fatalf("payload %q is declared in the manifest but not embedded: %v", p.path, err)
			}
			sum := sha256.Sum256(data)
			if got := hex.EncodeToString(sum[:]); got != p.sha {
				t.Errorf("checksum drift for %q:\n  manifest: %s\n  actual:   %s\n"+
					"update the sha256 in internal/packs/manifest.yaml", p.id, p.sha, got)
			}
		})
	}
}

// TestEveryEmbeddedPayloadIsDeclared catches the opposite drift: content added
// to the tree but never wired into the manifest, shipping dead weight.
func TestEveryEmbeddedPayloadIsDeclared(t *testing.T) {
	m := parse(t)

	declared := map[string]bool{}
	for _, c := range m.Configs {
		declared[c.Path] = true
	}
	for _, s := range m.Skills {
		declared[s.Path] = true
	}

	err := fs.WalkDir(Payloads(), ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || path == "." {
			return nil
		}
		if !declared[path] {
			t.Errorf("embedded payload %q is not declared in the manifest", path)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("WalkDir() error = %v", err)
	}
}

func TestManifestIsACopy(t *testing.T) {
	first := Manifest()
	if len(first) == 0 {
		t.Fatal("Manifest() returned no bytes")
	}
	first[0] = 'X'

	if second := Manifest(); second[0] == 'X' {
		t.Error("Manifest() hands out the underlying array — callers can corrupt the embedded document")
	}
}
