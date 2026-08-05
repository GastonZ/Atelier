package setup

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPathWith_PrependsDirectory(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "bin")

	env := PathWith(dir)

	value, ok := lookupEnv(env, "PATH")
	if !ok {
		t.Fatal("PathWith() produced an environment with no PATH")
	}
	entries := strings.Split(value, string(os.PathListSeparator))
	if len(entries) == 0 || !strings.EqualFold(filepath.Clean(entries[0]), filepath.Clean(dir)) {
		t.Errorf("PATH starts with %q, want %q first so our binary wins", entries[0], dir)
	}
}

// TestPathWith_DoesNotDuplicate keeps a repeated setup from growing PATH
// without bound.
func TestPathWith_DoesNotDuplicate(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "bin")

	first := PathWith(dir)
	value, _ := lookupEnv(first, "PATH")

	t.Setenv("PATH", value)
	second := PathWith(dir)
	got, _ := lookupEnv(second, "PATH")

	if count := countPathEntry(got, dir); count != 1 {
		t.Errorf("directory appears %d times in PATH, want 1", count)
	}
}

func TestPathWith_EmptyDirectoryIsANoOp(t *testing.T) {
	before, _ := lookupEnv(os.Environ(), "PATH")
	after, _ := lookupEnv(PathWith(""), "PATH")

	if before != after {
		t.Error("PathWith(\"\") changed PATH, want it left alone")
	}
}

func TestPathContains(t *testing.T) {
	sep := string(os.PathListSeparator)
	list := strings.Join([]string{`C:\Windows`, `C:\Users\Test\.atelier\bin`, ""}, sep)

	tests := []struct {
		name string
		dir  string
		want bool
	}{
		{"present", `C:\Users\Test\.atelier\bin`, true},
		{"present with trailing separator", `C:\Users\Test\.atelier\bin\`, true},
		{"absent", `C:\Other`, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := pathContains(list, tt.dir); got != tt.want {
				t.Errorf("pathContains(%q) = %v, want %v", tt.dir, got, tt.want)
			}
		})
	}
}

func lookupEnv(env []string, key string) (string, bool) {
	for _, entry := range env {
		name, value, ok := strings.Cut(entry, "=")
		if ok && strings.EqualFold(name, key) {
			return value, true
		}
	}
	return "", false
}

func countPathEntry(list, dir string) int {
	want := filepath.Clean(dir)
	n := 0
	for _, entry := range strings.Split(list, string(os.PathListSeparator)) {
		if entry != "" && strings.EqualFold(filepath.Clean(entry), want) {
			n++
		}
	}
	return n
}
