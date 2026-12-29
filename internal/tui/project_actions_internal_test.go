package tui

import (
	"testing"

	"github.com/gastonz/atelier/internal/config"
)

// S3/D1: launcher labels that already name the portal ("Cruzar el portal · …")
// are shown verbatim; any other (user-defined) label gets the portal prefix, so
// the menu never reads "Abrir en Cruzar el portal · …".
func TestBuildProjectActions_LauncherLabelComposition(t *testing.T) {
	m := Model{atelierCfg: config.AtelierConfig{Launchers: []config.Launcher{
		{Label: "Cruzar el portal · Personal", Command: "gentle-shell"},
		{Label: "Codex", Command: "codex"},
	}}}
	items := m.buildProjectActions()
	if got, want := items[0].label, "Cruzar el portal · Personal"; got != want {
		t.Errorf("default launcher label = %q, want %q", got, want)
	}
	if got, want := items[1].label, "Cruzar el portal: Codex"; got != want {
		t.Errorf("custom launcher label = %q, want %q", got, want)
	}
	if got, want := items[0].name, "Cruzar el portal · Personal"; got != want {
		t.Errorf("launcher name = %q, want bare label %q", got, want)
	}
}

// S3/F1: the success flash names the portal without repeating the prefix.
func TestPortalFlashName(t *testing.T) {
	for _, tc := range []struct{ in, want string }{
		{"Cruzar el portal · Personal", "Personal"},
		{"Cruzar el portal · Trabajo", "Trabajo"},
		{"Gentle Shell · Trabajo", "Gentle Shell · Trabajo"},
		{"Codex", "Codex"},
	} {
		if got := portalFlashName(tc.in); got != tc.want {
			t.Errorf("portalFlashName(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}
