package setup

import (
	"os"
	"path/filepath"
	"strings"
)

// EnsureUserPath makes dir reachable by bare command name for this user.
//
// It exists because the engram plugin's MCP entry invokes "engram", not an
// absolute path, so a binary Atelier installs into its own directory has to be
// findable by name. The change is user-scoped: no elevation, and reversible.
//
// Implementations live in userpath_windows.go and userpath_other.go.
func EnsureUserPath(dir string) error { return ensureUserPath(dir) }

// PathWith returns the current process environment with dir prepended to PATH.
//
// This is what makes an install usable immediately. A PATH change written to
// the user's environment does not reach processes that are already running —
// including Atelier itself. But Atelier is what launches the assistant, so it
// can hand the child a PATH that already contains the new directory, and the
// tool works right away instead of after a reboot nobody explained.
func PathWith(dir string) []string {
	env := os.Environ()
	if dir == "" {
		return env
	}

	const key = "PATH"
	out := make([]string, 0, len(env)+1)
	found := false

	for _, entry := range env {
		name, value, ok := strings.Cut(entry, "=")
		if ok && strings.EqualFold(name, key) {
			if !pathContains(value, dir) {
				value = dir + string(os.PathListSeparator) + value
			}
			out = append(out, name+"="+value)
			found = true
			continue
		}
		out = append(out, entry)
	}

	if !found {
		out = append(out, key+"="+dir)
	}
	return out
}

// pathContains reports whether list already holds dir, comparing cleaned paths
// so a trailing slash or a different separator does not cause a duplicate.
func pathContains(list, dir string) bool {
	want := filepath.Clean(dir)
	for _, entry := range strings.Split(list, string(os.PathListSeparator)) {
		if entry == "" {
			continue
		}
		if strings.EqualFold(filepath.Clean(entry), want) {
			return true
		}
	}
	return false
}

// DefaultBinDir returns ~/.atelier/bin, where Atelier installs the binaries it
// downloads itself.
func DefaultBinDir() string { return userPath(os.UserHomeDir, ".atelier", "bin") }
