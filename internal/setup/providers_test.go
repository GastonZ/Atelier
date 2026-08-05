package setup

import (
	"context"
	"strings"
	"testing"
)

func TestInstallCommand(t *testing.T) {
	tests := []struct {
		name     string
		action   InstallAction
		wantName string
		wantArgs []string
		wantErr  bool
	}{
		{
			name:     "winget",
			action:   InstallAction{Winget: "Anthropic.ClaudeCode"},
			wantName: "winget",
			wantArgs: []string{
				"install", "--id", "Anthropic.ClaudeCode", "--exact", "--silent",
				"--accept-package-agreements", "--accept-source-agreements",
				"--disable-interactivity",
			},
		},
		{
			name:     "npm",
			action:   InstallAction{NPM: "@anthropic-ai/claude-code"},
			wantName: "npm",
			wantArgs: []string{"install", "-g", "@anthropic-ai/claude-code"},
		},
		{
			name:    "no provider",
			action:  InstallAction{},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			name, args, err := InstallCommand(tt.action)

			if tt.wantErr {
				if err == nil {
					t.Fatal("InstallCommand() error = nil, want error")
				}
				return
			}
			if err != nil {
				t.Fatalf("InstallCommand() error = %v, want nil", err)
			}
			if name != tt.wantName {
				t.Errorf("InstallCommand() name = %q, want %q", name, tt.wantName)
			}
			if strings.Join(args, " ") != strings.Join(tt.wantArgs, " ") {
				t.Errorf("InstallCommand() args = %v, want %v", args, tt.wantArgs)
			}
		})
	}
}

// TestInstallCommand_PackageNameIsAnArgument is the security regression test for
// design §5.1. A hostile package name must land in argv as a single argument —
// never spliced into a command line — so it cannot introduce a second command.
func TestInstallCommand_PackageNameIsAnArgument(t *testing.T) {
	hostile := `X & calc.exe`
	name, args, err := InstallCommand(InstallAction{Winget: hostile})
	if err != nil {
		t.Fatalf("InstallCommand() error = %v", err)
	}
	if name != "winget" {
		t.Errorf("name = %q, want winget — the executable must never come from the manifest", name)
	}

	var found bool
	for _, a := range args {
		if a == hostile {
			found = true
		}
	}
	if !found {
		t.Errorf("args = %v, want the package name preserved as one argument", args)
	}
}

func TestProviderAvailable(t *testing.T) {
	t.Run("winget present", func(t *testing.T) {
		runner := newFakeRunner().present("winget", "v1.29")
		if !ProviderAvailable(runner, ProviderWinget) {
			t.Error("ProviderAvailable(winget) = false, want true")
		}
	})

	t.Run("winget absent", func(t *testing.T) {
		if ProviderAvailable(newFakeRunner(), ProviderWinget) {
			t.Error("ProviderAvailable(winget) = true, want false")
		}
	})

	t.Run("unknown provider", func(t *testing.T) {
		if ProviderAvailable(newFakeRunner(), ProviderNone) {
			t.Error("ProviderAvailable(none) = true, want false")
		}
	})

	// A release download needs no local package manager. Reporting it as
	// unavailable would drop engram from every plan — and engram is the reason
	// the creator pack exists at all.
	t.Run("github release needs no local command", func(t *testing.T) {
		if !ProviderAvailable(newFakeRunner(), ProviderGitHubRelease) {
			t.Error("ProviderAvailable(github-release) = false on a bare machine, want true")
		}
	})
}

func TestRequiredProviders(t *testing.T) {
	tools := []Tool{
		{ID: "a", Install: InstallAction{Winget: "A"}},
		{ID: "b", Install: InstallAction{Winget: "B"}},
		{ID: "c", Install: InstallAction{NPM: "c"}},
		{ID: "d", Install: InstallAction{}},
	}

	got := RequiredProviders(tools)

	if len(got) != 2 {
		t.Fatalf("RequiredProviders() = %v, want 2 distinct kinds", got)
	}
	if got[0] != ProviderWinget || got[1] != ProviderNPM {
		t.Errorf("RequiredProviders() = %v, want [winget npm] in first-seen order", got)
	}
}

func TestMissingProviders(t *testing.T) {
	tools := []Tool{
		{ID: "a", Install: InstallAction{Winget: "A"}},
		{ID: "c", Install: InstallAction{NPM: "c"}},
	}
	runner := newFakeRunner().present("winget", "v1.29")

	got := MissingProviders(context.Background(), runner, tools)

	if len(got) != 1 || got[0] != ProviderNPM {
		t.Errorf("MissingProviders() = %v, want [npm]", got)
	}
}

func TestProviderKind_String(t *testing.T) {
	tests := []struct {
		kind ProviderKind
		want string
	}{
		{ProviderWinget, "winget"},
		{ProviderNPM, "npm"},
		{ProviderNone, "none"},
	}
	for _, tt := range tests {
		if got := tt.kind.String(); got != tt.want {
			t.Errorf("ProviderKind(%d).String() = %q, want %q", tt.kind, got, tt.want)
		}
	}
}
