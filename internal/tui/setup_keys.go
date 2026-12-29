package tui

import (
	"os"
	"path/filepath"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/gastonz/atelier/internal/setup"
)

// startSetup enters the guided setup flow from the welcome screen.
func (m Model) startSetup() (tea.Model, tea.Cmd) {
	if !m.setupConfigured() {
		return m, nil
	}
	m.Screen = ScreenSetupPack
	m.SetupCursor = 0
	m.setup.loading = true
	m.setup.err = nil
	return m, loadManifestCmd(m.setup.deps)
}

// handleSetupPackKeys drives the "what will you use this for?" choice.
func (m Model) handleSetupPackKeys(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "q", "esc":
		m.Screen = ScreenWelcome
		return m, nil
	case "up", "k":
		if m.SetupCursor > 0 {
			m.SetupCursor--
		}
		return m, nil
	case "down", "j":
		if m.SetupCursor < len(m.setup.packs)-1 {
			m.SetupCursor++
		}
		return m, nil
	case "enter":
		pack, ok := m.selectedPack()
		if !ok || m.setup.loading {
			return m, nil
		}
		m.setup.loading = true
		m.setup.plan = setup.Plan{}
		return m, buildPlanCmd(m.setup, pack)
	}
	return m, nil
}

// handleSetupPreflightKeys shows the plan and waits for an explicit go-ahead.
// Nothing has been written to the machine at this point.
func (m Model) handleSetupPreflightKeys(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "q", "esc":
		m.Screen = ScreenSetupPack
		return m, nil
	case "enter":
		if !m.setup.plan.HasWork() {
			// Nothing to do — go straight to the summary.
			m.Screen = ScreenSetupDone
			return m, nil
		}
		m.Screen = ScreenSetupProgress
		m.setup.events = nil
		return m, startRunCmd(m.setup)
	}
	return m, nil
}

// handleSetupProgressKeys deliberately ignores everything except ctrl+c, which
// is handled globally. A half-applied install should not be abandoned by a
// stray keypress.
func (m Model) handleSetupProgressKeys(_ tea.KeyMsg) (tea.Model, tea.Cmd) {
	return m, nil
}

// handleSetupDoneKeys moves on to the first-project wizard, or retries.
func (m Model) handleSetupDoneKeys(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "r":
		if len(realFailures(m.setup.report)) == 0 {
			return m, nil
		}
		// Re-planning against the current machine state is what makes a retry
		// safe: whatever succeeded is detected and skipped.
		pack, ok := m.selectedPack()
		if !ok {
			return m, nil
		}
		m.setup.loading = true
		return m, buildPlanCmd(m.setup, pack)
	case "enter":
		m.Screen = ScreenSetupWizard
		m.WizardField = 0
		m.wizardName.Focus()
		m.wizardPath.Blur()
		return m, nil
	case "q", "esc":
		m.Screen = ScreenWelcome
		return m, nil
	}
	return m, nil
}

// handleSetupWizardKeys collects the first project and registers it.
func (m Model) handleSetupWizardKeys(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc":
		m.Screen = ScreenWelcome
		return m, nil

	case "tab", "down":
		m.WizardField = 1
		m.wizardName.Blur()
		m.wizardPath.Focus()
		// A suggestion, not pre-filled text. Someone non-technical should not
		// have to delete a path before typing their own — and leaving it blank
		// accepts the suggestion anyway.
		m.wizardPath.Placeholder = defaultProjectPath(m.wizardName.Value())
		return m, nil

	case "shift+tab", "up":
		m.WizardField = 0
		m.wizardPath.Blur()
		m.wizardName.Focus()
		return m, nil

	case "enter":
		if m.WizardField == 0 {
			m.WizardField = 1
			m.wizardName.Blur()
			m.wizardPath.Focus()
			if strings.TrimSpace(m.wizardPath.Value()) == "" {
				m.wizardPath.SetValue(defaultProjectPath(m.wizardName.Value()))
			}
			return m, nil
		}
		return m.createFirstProject()
	}

	var cmd tea.Cmd
	if m.WizardField == 0 {
		m.wizardName, cmd = m.wizardName.Update(msg)
	} else {
		m.wizardPath, cmd = m.wizardPath.Update(msg)
	}
	return m, cmd
}

// createFirstProject creates the directory, registers the tomo, and lands the
// user inside it — so setup ends somewhere useful instead of on an empty list.
func (m Model) createFirstProject() (tea.Model, tea.Cmd) {
	name := strings.TrimSpace(m.wizardName.Value())
	path := strings.TrimSpace(m.wizardPath.Value())

	if name == "" {
		m.setup.err = errEmptyName
		return m, nil
	}
	if path == "" {
		path = defaultProjectPath(name)
	}

	if err := os.MkdirAll(path, 0o755); err != nil {
		m.setup.err = err
		return m, nil
	}

	project, err := m.registry.Add(name, path)
	if err != nil {
		m.setup.err = err
		return m, nil
	}

	m.setup.err = nil
	m.setup.createdProjectID = project.ID
	m.SelectedID = project.ID
	m.Screen = ScreenProjects
	m.ListInited = false
	return m, loadProjectsCmd(m.registry)
}

// defaultProjectPath suggests ~/Documentos/<name>, which is where a
// non-technical user expects their own things to live.
func defaultProjectPath(name string) string {
	clean := strings.TrimSpace(name)
	if clean == "" {
		clean = "Mi primer mundo"
	}
	clean = strings.Map(func(r rune) rune {
		if strings.ContainsRune(`\/:*?"<>|`, r) {
			return '-'
		}
		return r
	}, clean)

	home, err := os.UserHomeDir()
	if err != nil {
		return clean
	}
	docs := filepath.Join(home, "Documentos")
	if _, err := os.Stat(docs); err != nil {
		docs = filepath.Join(home, "Documents")
		if _, err := os.Stat(docs); err != nil {
			docs = home
		}
	}
	return filepath.Join(docs, clean)
}
