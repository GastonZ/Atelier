package setup

import (
	"context"
	"fmt"
)

// InstallCommand turns a typed install action into the exact command to run.
//
// This is the only place in the codebase that constructs an install command,
// and it builds it from a fixed template plus a package name taken from the
// manifest. A manifest therefore cannot influence *which flags* are passed or
// inject additional commands — it only names a package. See design §5.1.
func InstallCommand(a InstallAction) (name string, args []string, err error) {
	kind, pkg := a.Kind()
	switch kind {
	case ProviderWinget:
		return "winget", []string{
			"install",
			"--id", pkg,
			"--exact",
			"--silent",
			"--accept-package-agreements",
			"--accept-source-agreements",
			"--disable-interactivity",
		}, nil
	case ProviderNPM:
		return "npm", []string{"install", "-g", pkg}, nil
	default:
		return "", nil, fmt.Errorf("install action declares no provider")
	}
}

// ProviderCommand is the executable a provider kind depends on.
func ProviderCommand(k ProviderKind) string {
	switch k {
	case ProviderWinget:
		return "winget"
	case ProviderNPM:
		return "npm"
	default:
		return ""
	}
}

// ProviderAvailable reports whether the machine can run the given provider.
// A machine without winget is not a failure — the caller degrades to
// detect-and-guide rather than aborting (design §8.3).
func ProviderAvailable(runner CommandRunner, k ProviderKind) bool {
	// A release download depends on the network, not on a local package
	// manager, so there is no command to look for. Treating it as unavailable
	// would silently drop engram from every plan — and engram is the point.
	if k == ProviderGitHubRelease {
		return true
	}

	cmd := ProviderCommand(k)
	if cmd == "" {
		return false
	}
	_, err := runner.LookPath(cmd)
	return err == nil
}

// RequiredProviders returns the distinct provider kinds a plan depends on, so
// the preflight screen can report a missing one before anything is written.
func RequiredProviders(tools []Tool) []ProviderKind {
	var (
		seen  = map[ProviderKind]bool{}
		kinds []ProviderKind
	)
	for _, t := range tools {
		k, _ := t.Install.Kind()
		if k == ProviderNone || seen[k] {
			continue
		}
		seen[k] = true
		kinds = append(kinds, k)
	}
	return kinds
}

// MissingProviders returns the provider kinds required by tools that are not
// available on this machine.
func MissingProviders(ctx context.Context, runner CommandRunner, tools []Tool) []ProviderKind {
	var missing []ProviderKind
	for _, k := range RequiredProviders(tools) {
		if !ProviderAvailable(runner, k) {
			missing = append(missing, k)
		}
	}
	return missing
}
