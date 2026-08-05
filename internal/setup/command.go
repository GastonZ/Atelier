package setup

import (
	"context"
	"os/exec"
	"strings"
)

// Result is the outcome of running one command.
type Result struct {
	ExitCode int
	Stdout   string
	Stderr   string
}

// OK reports whether the command exited successfully.
func (r Result) OK() bool { return r.ExitCode == 0 }

// FirstLine returns the first non-empty line of stdout, trimmed. Detection
// probes print a version banner; this is how that becomes a version string.
func (r Result) FirstLine() string {
	for _, line := range strings.Split(r.Stdout, "\n") {
		if s := strings.TrimSpace(line); s != "" {
			return s
		}
	}
	return ""
}

// CommandRunner executes external commands. It is the seam that keeps the whole
// engine testable: production uses execRunner, every test uses a fake. No test
// in this package ever shells out.
type CommandRunner interface {
	Run(ctx context.Context, name string, args ...string) (Result, error)
	LookPath(name string) (string, error)
}

// execRunner is the production CommandRunner, backed by os/exec.
type execRunner struct{}

// NewCommandRunner returns the production CommandRunner.
func NewCommandRunner() CommandRunner { return execRunner{} }

// Run executes name with args and captures both streams. A non-zero exit is
// reported through Result.ExitCode, not as an error — only failures to start
// the process (missing binary, permission denied) return a non-nil error.
func (execRunner) Run(ctx context.Context, name string, args ...string) (Result, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	var stdout, stderr strings.Builder
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	err := cmd.Run()
	res := Result{
		Stdout: stdout.String(),
		Stderr: stderr.String(),
	}

	if err != nil {
		var exitErr *exec.ExitError
		if ok := asExitError(err, &exitErr); ok {
			res.ExitCode = exitErr.ExitCode()
			return res, nil
		}
		return res, err
	}
	return res, nil
}

// LookPath reports whether name resolves on PATH.
func (execRunner) LookPath(name string) (string, error) { return exec.LookPath(name) }

// asExitError is errors.As specialised to *exec.ExitError, kept separate so the
// Run body stays readable.
func asExitError(err error, target **exec.ExitError) bool {
	if e, ok := err.(*exec.ExitError); ok {
		*target = e
		return true
	}
	return false
}
