package setup

import "context"

// Detection is the answer to "is this tool already on the machine?".
type Detection struct {
	ToolID  string
	Present bool
	Version string // first line of the probe's output, when it succeeded
	Path    string // resolved executable path, when found
}

// Detector answers detection questions through an injected CommandRunner.
type Detector struct {
	runner CommandRunner
}

// NewDetector returns a Detector bound to runner.
func NewDetector(runner CommandRunner) Detector { return Detector{runner: runner} }

// Detect probes one tool. A tool counts as present only when its executable
// resolves on PATH *and* its probe exits successfully — a binary that is on
// PATH but broken is not "installed" for our purposes.
//
// Detection never returns an error: a tool that cannot be probed is simply not
// present, which is exactly what the plan needs to know.
func (d Detector) Detect(ctx context.Context, tool Tool) Detection {
	det := Detection{ToolID: tool.ID}

	if tool.Detect.IsZero() {
		return det
	}

	path, err := d.runner.LookPath(tool.Detect.Command)
	if err != nil {
		return det
	}
	det.Path = path

	res, err := d.runner.Run(ctx, tool.Detect.Command, tool.Detect.Args...)
	if err != nil || !res.OK() {
		return det
	}

	det.Present = true
	det.Version = res.FirstLine()
	return det
}

// DetectAll probes every tool and returns the results keyed by tool ID.
func (d Detector) DetectAll(ctx context.Context, tools []Tool) map[string]Detection {
	out := make(map[string]Detection, len(tools))
	for _, t := range tools {
		out[t.ID] = d.Detect(ctx, t)
	}
	return out
}

// Authenticated reports whether a tool's auth verify probe currently succeeds.
// A tool that declares no auth block is treated as authenticated, since there
// is nothing to confirm.
func (d Detector) Authenticated(ctx context.Context, tool Tool) bool {
	if tool.Auth == nil || tool.Auth.Verify.IsZero() {
		return true
	}
	res, err := d.runner.Run(ctx, tool.Auth.Verify.Command, tool.Auth.Verify.Args...)
	return err == nil && res.OK()
}
