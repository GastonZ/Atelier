package tui

import (
	"context"
	"os/exec"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/gastonz/atelier/internal/setup"
)

// setupAuthDoneMsg reports the outcome of an interactive login.
type setupAuthDoneMsg struct {
	authenticated bool
	err           error
}

// pendingLogins extracts the tools whose login the runner could not perform
// because it needs the terminal.
func pendingLogins(report setup.Report) []setup.Tool {
	var tools []setup.Tool
	for _, f := range report.Failed {
		if tool, ok := setup.LoginRequired(f.Err); ok {
			tools = append(tools, tool)
		}
	}
	return tools
}

// runLoginCmd hands the terminal to the login command.
//
// tea.ExecProcess is the only correct way to do this: it suspends the program,
// restores the terminal, runs the command with real stdin and stdout, and
// resumes afterwards. A browser login prints a URL and waits — captured output
// under an alt-screen TUI would leave the user staring at a frozen window.
func runLoginCmd(deps SetupDeps, tool setup.Tool) tea.Cmd {
	c := exec.Command(tool.Auth.Login.Command, tool.Auth.Login.Args...)

	return tea.ExecProcess(c, func(err error) tea.Msg {
		if err != nil {
			return setupAuthDoneMsg{err: err}
		}
		// Trust the verify probe, not the exit code: a login command can exit
		// zero after the user closed the browser without finishing.
		ok := setup.NewDetector(deps.Runner).Authenticated(context.Background(), tool)
		return setupAuthDoneMsg{authenticated: ok}
	})
}

// handleSetupAuthKeys drives the login screen.
func (m Model) handleSetupAuthKeys(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "enter":
		tool, ok := m.currentLogin()
		if !ok {
			return m.finishAuth()
		}
		m.setup.authErr = ""
		return m, runLoginCmd(m.setup.deps, tool)

	case "s", "esc":
		// Skipping is allowed, but it is a decision the user makes knowingly —
		// the summary says plainly that the assistant will not work yet.
		m.setup.authSkipped = true
		return m.finishAuth()
	}
	return m, nil
}

// handleSetupAuthDone processes the result of an interactive login.
func (m Model) handleSetupAuthDone(msg setupAuthDoneMsg) (tea.Model, tea.Cmd) {
	if msg.err != nil {
		m.setup.authErr = msg.err.Error()
		return m, nil
	}
	if !msg.authenticated {
		m.setup.authErr = "Todavía no aparece conectada. Podés intentar de nuevo."
		return m, nil
	}

	// This login succeeded; move to the next tool, or finish.
	if len(m.setup.pendingLogins) > 0 {
		m.setup.pendingLogins = m.setup.pendingLogins[1:]
	}
	if len(m.setup.pendingLogins) == 0 {
		return m.finishAuth()
	}
	m.setup.authErr = ""
	return m, nil
}

// finishAuth leaves the login screen for the summary.
func (m Model) finishAuth() (tea.Model, tea.Cmd) {
	m.Screen = ScreenSetupDone
	return m, nil
}

// currentLogin returns the tool waiting to be authenticated.
func (m Model) currentLogin() (setup.Tool, bool) {
	if len(m.setup.pendingLogins) == 0 {
		return setup.Tool{}, false
	}
	return m.setup.pendingLogins[0], true
}

// viewSetupAuth renders the login step.
func (m Model) viewSetupAuth() string {
	var b strings.Builder
	b.WriteString(TitleBarStyle.Render("=== Conectá tu cuenta ==="))
	b.WriteString("\n\n")

	tool, ok := m.currentLogin()
	if !ok {
		b.WriteString("Todo conectado.\n")
		return b.String()
	}

	b.WriteString("Falta conectar " + tool.Label + ".\n\n")
	b.WriteString(HintStyle.Render("Al continuar se abre tu navegador. Iniciá sesión y volvé acá."))
	b.WriteString("\n")

	if m.setup.authErr != "" {
		b.WriteString("\n" + HintStyle.Render(flatten(m.setup.authErr, 70)) + "\n")
	}

	if remaining := len(m.setup.pendingLogins); remaining > 1 {
		b.WriteString("\n" + HintStyle.Render("Quedan "+itoa(remaining)+" cuentas por conectar."))
	}

	b.WriteString("\n\n" + HintStyle.Render("enter: conectar  ·  s: saltear por ahora"))
	return b.String()
}

// itoa is a tiny helper so the view file needs no strconv import.
func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var digits []byte
	for n > 0 {
		digits = append([]byte{byte('0' + n%10)}, digits...)
		n /= 10
	}
	return string(digits)
}
