package tui

// project_actions.go — single source of truth for the per-project actions menu
// (ScreenProjectActions). Both the renderer (view.go) and the key dispatcher
// (keys.go) derive the ordered item list from buildProjectActions, so labels and
// dispatch indices can never drift apart. Configurable agent launchers come
// first; the fixed actions follow, with the destructive "Borrar" last.

import "strings"

// portalPrefix is the isekai verb for opening a project through a launcher
// (design/isekai-theme/copy-glossary.md A1, D1). Default launcher labels already
// start with it ("Cruzar el portal · Personal"), so they are shown verbatim;
// user-defined labels get "Cruzar el portal: <label>".
const portalPrefix = "Cruzar el portal"

// portalMenuLabel composes the menu row for a launcher without doubling the prefix.
func portalMenuLabel(label string) string {
	if strings.HasPrefix(label, portalPrefix) {
		return label
	}
	return portalPrefix + ": " + label
}

// portalFlashName is the launcher name used in the "Portal abierto: <name>"
// flash: "Cruzar el portal · Personal" becomes "Personal"; other labels are kept.
func portalFlashName(label string) string {
	if rest, ok := strings.CutPrefix(label, portalPrefix+" · "); ok && rest != "" {
		return rest
	}
	return label
}

// actionKind tags how a menu item is dispatched on Enter.
type actionKind int

const (
	actionLauncher actionKind = iota // spawn a configured agent CLI via LaunchInDir
	actionVSCode
	actionPowerShell
	actionCopyPath
	actionMemory
	actionMemoryLink
	actionHistory
	actionDisk
	actionDelete
)

// projectAction is one row in the project actions menu.
type projectAction struct {
	label string
	kind  actionKind

	// launcher fields (only meaningful when kind == actionLauncher)
	name      string // bare launcher label, e.g. "Cruzar el portal · Personal" (for flash text)
	command   string
	args      []string
	available bool // CLI resolves on PATH (display-only; dispatch still attempts)
}

// buildProjectActions returns the ordered actions menu for the current project:
// the configured launchers (see portalMenuLabel) followed by the fixed
// actions. It is pure over the model's config, so view and keys stay in sync.
func (m Model) buildProjectActions() []projectAction {
	items := make([]projectAction, 0, len(m.atelierCfg.Launchers)+7)

	for _, l := range m.atelierCfg.Launchers {
		available := true
		if m.launcherAvailable != nil {
			available = m.launcherAvailable(l.Command)
		}
		items = append(items, projectAction{
			label:     portalMenuLabel(l.Label),
			kind:      actionLauncher,
			name:      l.Label,
			command:   l.Command,
			args:      l.Args,
			available: available,
		})
	}

	items = append(items,
		projectAction{label: "Forjar en VS Code", kind: actionVSCode},
		projectAction{label: "Invocar PowerShell", kind: actionPowerShell},
		projectAction{label: "Copiar el sendero", kind: actionCopyPath},
		projectAction{label: "Leer memorias", kind: actionMemory},
		projectAction{label: "Vincular memoria (Engram)", kind: actionMemoryLink},
		projectAction{label: "Ver crónica", kind: actionHistory},
		projectAction{label: "Ver tesoro", kind: actionDisk},
		projectAction{label: "Borrar", kind: actionDelete},
	)
	return items
}
