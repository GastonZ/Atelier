//go:build !windows

package setup

import "fmt"

// ensureUserPath is not implemented outside Windows.
//
// Phase 1 targets Windows only. Returning a real error rather than nil keeps
// the failure honest: on another platform the binary is installed but not
// reachable by name, and setup should say so instead of reporting success and
// leaving the user with a plugin that cannot find its server.
func ensureUserPath(dir string) error {
	return fmt.Errorf("adding %s to PATH is not supported on this platform yet", dir)
}
