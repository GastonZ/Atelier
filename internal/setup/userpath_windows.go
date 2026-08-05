//go:build windows

package setup

import (
	"fmt"
	"strings"

	"golang.org/x/sys/windows/registry"
)

// ensureUserPath appends dir to the current user's PATH in the registry.
//
// Two things matter here and both are easy to get wrong:
//
//  1. The value type is preserved. A user PATH is very often REG_EXPAND_SZ
//     because it contains entries like %USERPROFILE%\bin. Rewriting it as a
//     plain REG_SZ would stop those from expanding and quietly break every
//     tool they pointed at. So the existing type is read and written back.
//
//  2. It is idempotent. Running setup twice must not append a duplicate, and
//     over time turn the user's PATH into a swamp.
//
// This writes HKCU only: no administrator rights, and trivially reversible.
func ensureUserPath(dir string) error {
	if dir == "" {
		return fmt.Errorf("no directory given")
	}

	key, err := registry.OpenKey(registry.CURRENT_USER, `Environment`,
		registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		return fmt.Errorf("open user environment: %w", err)
	}
	defer key.Close()

	current, valueType, err := key.GetStringValue("Path")
	if err != nil && err != registry.ErrNotExist {
		return fmt.Errorf("read user PATH: %w", err)
	}
	if err == registry.ErrNotExist {
		current, valueType = "", registry.EXPAND_SZ
	}

	if pathContains(current, dir) {
		return nil
	}

	updated := dir
	if current != "" {
		updated = strings.TrimRight(current, ";") + ";" + dir
	}

	if valueType == registry.EXPAND_SZ {
		err = key.SetExpandStringValue("Path", updated)
	} else {
		err = key.SetStringValue("Path", updated)
	}
	if err != nil {
		return fmt.Errorf("write user PATH: %w", err)
	}
	return nil
}
