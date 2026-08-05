package setup

import (
	"context"
	"errors"
	"testing"
)

// fakeRunner is the CommandRunner every test in this package uses. Nothing here
// ever executes a real process.
type fakeRunner struct {
	// onPath is the set of command names that resolve.
	onPath map[string]string
	// results maps a command name to the result its invocation produces.
	results map[string]Result
	// runErrs maps a command name to a start-up failure.
	runErrs map[string]error
	// calls records every invocation, in order, as "name arg1 arg2".
	calls []string
}

func newFakeRunner() *fakeRunner {
	return &fakeRunner{
		onPath:  map[string]string{},
		results: map[string]Result{},
		runErrs: map[string]error{},
	}
}

func (f *fakeRunner) present(name string, out string) *fakeRunner {
	f.onPath[name] = `C:\fake\` + name + ".exe"
	f.results[name] = Result{ExitCode: 0, Stdout: out}
	return f
}

func (f *fakeRunner) onPathButBroken(name string) *fakeRunner {
	f.onPath[name] = `C:\fake\` + name + ".exe"
	f.results[name] = Result{ExitCode: 1, Stderr: "boom"}
	return f
}

func (f *fakeRunner) Run(_ context.Context, name string, args ...string) (Result, error) {
	call := name
	for _, a := range args {
		call += " " + a
	}
	f.calls = append(f.calls, call)

	if err, ok := f.runErrs[name]; ok {
		return Result{}, err
	}
	if res, ok := f.results[name]; ok {
		return res, nil
	}
	return Result{ExitCode: 127, Stderr: "not found"}, nil
}

func (f *fakeRunner) LookPath(name string) (string, error) {
	if p, ok := f.onPath[name]; ok {
		return p, nil
	}
	return "", errors.New("executable file not found in %PATH%")
}

func TestDetector_Detect(t *testing.T) {
	nodeTool := Tool{
		ID:      "node",
		Label:   "Node.js",
		Detect:  Probe{Command: "node", Args: []string{"--version"}},
		Install: InstallAction{Winget: "OpenJS.NodeJS.LTS"},
	}

	tests := []struct {
		name        string
		runner      *fakeRunner
		tool        Tool
		wantPresent bool
		wantVersion string
	}{
		{
			name:        "present with version",
			runner:      newFakeRunner().present("node", "v24.19.0\n"),
			tool:        nodeTool,
			wantPresent: true,
			wantVersion: "v24.19.0",
		},
		{
			name:        "not on path",
			runner:      newFakeRunner(),
			tool:        nodeTool,
			wantPresent: false,
		},
		{
			name:        "on path but probe fails",
			runner:      newFakeRunner().onPathButBroken("node"),
			tool:        nodeTool,
			wantPresent: false,
		},
		{
			name:   "tool declares no probe",
			runner: newFakeRunner().present("node", "v1"),
			tool: Tool{
				ID:      "node",
				Install: InstallAction{Winget: "X"},
			},
			wantPresent: false,
		},
		{
			name:        "probe output with leading blank lines",
			runner:      newFakeRunner().present("node", "\n\n  v24.19.0  \n"),
			tool:        nodeTool,
			wantPresent: true,
			wantVersion: "v24.19.0",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := NewDetector(tt.runner).Detect(context.Background(), tt.tool)

			if got.Present != tt.wantPresent {
				t.Errorf("Detect().Present = %v, want %v", got.Present, tt.wantPresent)
			}
			if got.Version != tt.wantVersion {
				t.Errorf("Detect().Version = %q, want %q", got.Version, tt.wantVersion)
			}
			if got.ToolID != tt.tool.ID {
				t.Errorf("Detect().ToolID = %q, want %q", got.ToolID, tt.tool.ID)
			}
		})
	}
}

func TestDetector_DetectAll(t *testing.T) {
	tools := []Tool{
		{ID: "node", Detect: Probe{Command: "node"}, Install: InstallAction{Winget: "N"}},
		{ID: "claude", Detect: Probe{Command: "claude"}, Install: InstallAction{Winget: "C"}},
	}
	runner := newFakeRunner().present("node", "v24")

	got := NewDetector(runner).DetectAll(context.Background(), tools)

	if len(got) != 2 {
		t.Fatalf("DetectAll() len = %d, want 2", len(got))
	}
	if !got["node"].Present {
		t.Error("DetectAll()[node].Present = false, want true")
	}
	if got["claude"].Present {
		t.Error("DetectAll()[claude].Present = true, want false")
	}
}

func TestDetector_Authenticated(t *testing.T) {
	withAuth := Tool{
		ID:      "claude",
		Detect:  Probe{Command: "claude"},
		Install: InstallAction{Winget: "Anthropic.ClaudeCode"},
		Auth: &AuthSpec{
			Login:  Probe{Command: "claude", Args: []string{"auth", "login"}},
			Verify: Probe{Command: "claude", Args: []string{"auth", "status"}},
		},
	}

	t.Run("verify succeeds", func(t *testing.T) {
		runner := newFakeRunner().present("claude", "Logged in")
		if !NewDetector(runner).Authenticated(context.Background(), withAuth) {
			t.Error("Authenticated() = false, want true")
		}
	})

	t.Run("verify fails", func(t *testing.T) {
		runner := newFakeRunner().onPathButBroken("claude")
		if NewDetector(runner).Authenticated(context.Background(), withAuth) {
			t.Error("Authenticated() = true, want false")
		}
	})

	t.Run("tool declares no auth", func(t *testing.T) {
		noAuth := Tool{ID: "node", Detect: Probe{Command: "node"}}
		if !NewDetector(newFakeRunner()).Authenticated(context.Background(), noAuth) {
			t.Error("Authenticated() = false for a tool with no auth block, want true")
		}
	})
}

// TestDetector_AuthenticatedCallsVerifyProbe pins that authentication is checked
// with the manifest's verify probe and nothing else.
func TestDetector_AuthenticatedCallsVerifyProbe(t *testing.T) {
	runner := newFakeRunner().present("claude", "ok")
	tool := Tool{
		ID:     "claude",
		Detect: Probe{Command: "claude"},
		Auth: &AuthSpec{
			Login:  Probe{Command: "claude", Args: []string{"auth", "login"}},
			Verify: Probe{Command: "claude", Args: []string{"auth", "status"}},
		},
	}

	NewDetector(runner).Authenticated(context.Background(), tool)

	if len(runner.calls) != 1 {
		t.Fatalf("calls = %v, want exactly one", runner.calls)
	}
	if want := "claude auth status"; runner.calls[0] != want {
		t.Errorf("call = %q, want %q", runner.calls[0], want)
	}
}
