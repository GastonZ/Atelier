package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/gastonz/atelier/internal/setup"
)

// viewSetupPack renders the one question that decides the whole install.
func (m Model) viewSetupPack() string {
	var b strings.Builder
	b.WriteString(TitleBarStyle.Render("=== Tu llegada a este mundo ==="))
	b.WriteString("\n\n")

	if m.setup.err != nil {
		b.WriteString(HintStyle.Render("No se pudo leer el catálogo: " + m.setup.err.Error()))
		b.WriteString("\n\n" + HintStyle.Render("esc: volver"))
		return b.String()
	}
	if m.setup.loading && len(m.setup.packs) == 0 {
		b.WriteString("Buscando el catálogo...\n")
		return b.String()
	}

	b.WriteString("¿Para qué vas a usar esto?\n\n")
	for i, pack := range m.setup.packs {
		cursor := "  "
		line := pack.Label
		if i == m.SetupCursor {
			cursor = "> "
			line = SelectedRowStyle.Render(line)
		}
		b.WriteString(cursor + line + "\n")
	}

	b.WriteString("\n")
	if m.setup.loading {
		b.WriteString(HintStyle.Render("Revisando qué tenés instalado..."))
	} else {
		b.WriteString(HintStyle.Render("flechas: elegir  ·  enter: continuar  ·  esc: salir"))
	}
	return b.String()
}

// viewSetupPreflight shows exactly what will happen before anything is written.
// Nothing has touched the machine at this point, and that is the whole purpose
// of this screen.
func (m Model) viewSetupPreflight() string {
	var b strings.Builder
	b.WriteString(TitleBarStyle.Render("=== Esto es lo que voy a hacer ==="))
	b.WriteString("\n\n")

	if m.setup.err != nil {
		b.WriteString(HintStyle.Render("No se pudo armar el plan: " + m.setup.err.Error()))
		b.WriteString("\n\n" + HintStyle.Render("esc: volver"))
		return b.String()
	}

	for _, step := range m.setup.plan.Steps {
		b.WriteString("  " + stepIcon(step.Status) + " " + stepLine(step) + "\n")
	}

	if len(m.setup.plan.MissingProviders) > 0 {
		b.WriteString("\n" + HintStyle.Render(
			"Falta "+providerNames(m.setup.plan.MissingProviders)+" en esta máquina."))
		b.WriteString("\n" + HintStyle.Render("Lo que dependa de eso queda sin instalar."))
	}

	b.WriteString("\n")
	if m.setup.plan.HasWork() {
		b.WriteString(HintStyle.Render(fmt.Sprintf("%d cosas por hacer  ·  enter: empezar  ·  esc: volver",
			len(m.setup.plan.Pending()))))
	} else {
		b.WriteString(HintStyle.Render("Ya tenés todo. enter: continuar  ·  esc: volver"))
	}
	return b.String()
}

// viewSetupProgress streams what is happening, one line per step.
func (m Model) viewSetupProgress() string {
	var b strings.Builder
	b.WriteString(TitleBarStyle.Render("=== Instalando ==="))
	b.WriteString("\n\n")

	for _, e := range m.setup.events {
		if e.Phase == setup.PhaseStarted {
			continue // the outcome line replaces it
		}
		b.WriteString("  " + phaseIcon(e.Phase) + " " + stepLine(e.Step))
		if e.Err != nil {
			b.WriteString("  " + HintStyle.Render(flatten(e.Err.Error(), 60)))
		} else if e.Detail != "" {
			b.WriteString("  " + HintStyle.Render(flatten(e.Detail, 40)))
		}
		b.WriteString("\n")
	}

	if current := m.currentStep(); current != "" {
		b.WriteString("  * " + current + "\n")
	}

	b.WriteString("\n" + HintStyle.Render("Esto puede tardar unos minutos. No cierres la ventana."))
	return b.String()
}

// viewSetupDone summarises the run, failures included and legible.
func (m Model) viewSetupDone() string {
	var b strings.Builder

	report := m.setup.report
	failures := realFailures(report)

	if len(failures) == 0 {
		b.WriteString(TitleBarStyle.Render("=== Listo ==="))
	} else {
		b.WriteString(TitleBarStyle.Render("=== Terminó con problemas ==="))
	}
	b.WriteString("\n\n")

	b.WriteString(fmt.Sprintf("  %d instalados  ·  %d ya estaban  ·  %d con problemas\n",
		len(report.Succeeded), len(report.Skipped), len(failures)))

	// A skipped login is not an error, but it does mean the assistant will not
	// work yet — saying so plainly beats a green screen that lies.
	if m.setup.authSkipped {
		b.WriteString("\n" + HintStyle.Render(
			"Tu cuenta quedó sin conectar. El asistente no va a funcionar hasta que la conectes."))
		b.WriteString("\n")
	}

	if len(failures) > 0 {
		b.WriteString("\n")
		for _, f := range failures {
			b.WriteString("  x " + stepLine(f.Step) + "\n")
			b.WriteString("    " + HintStyle.Render(flatten(f.Err.Error(), 70)) + "\n")
		}
		b.WriteString("\n" + HintStyle.Render("r: reintentar lo que falló  ·  enter: seguir igual"))
	} else {
		b.WriteString("\n" + HintStyle.Render("enter: fundar tu primer mundo"))
	}
	return b.String()
}

// realFailures drops the "needs the terminal" login signals, which the auth
// screen handles and which are not failures the user should see as errors.
func realFailures(report setup.Report) []setup.FailedStep {
	var out []setup.FailedStep
	for _, f := range report.Failed {
		if _, isLogin := setup.LoginRequired(f.Err); isLogin {
			continue
		}
		out = append(out, f)
	}
	return out
}

// viewSetupWizard collects the first project.
func (m Model) viewSetupWizard() string {
	var b strings.Builder
	b.WriteString(TitleBarStyle.Render("=== Tu primer mundo ==="))
	b.WriteString("\n\n")

	b.WriteString("¿En qué andás trabajando?\n")
	b.WriteString(m.wizardName.View() + "\n\n")
	b.WriteString("¿Dónde lo guardamos?\n")
	b.WriteString(m.wizardPath.View() + "\n")

	if m.setup.err != nil {
		b.WriteString("\n" + HintStyle.Render(m.setup.err.Error()) + "\n")
	}

	b.WriteString("\n" + HintStyle.Render("tab: cambiar campo  ·  enter: crear  ·  esc: saltear"))
	return b.String()
}

// currentStep names the step that is running right now, if any.
func (m Model) currentStep() string {
	for i := len(m.setup.events) - 1; i >= 0; i-- {
		e := m.setup.events[i]
		if e.Phase != setup.PhaseStarted {
			continue
		}
		// Started with no later outcome for the same step means still in flight.
		for _, later := range m.setup.events[i+1:] {
			if later.Step.ID == e.Step.ID && later.Step.Kind == e.Step.Kind {
				return ""
			}
		}
		return stepLine(e.Step)
	}
	return ""
}

// stepLine renders one step in plain language. The words a non-technical person
// reads here are the whole interface, so they are sentences, not identifiers.
func stepLine(s setup.Step) string {
	switch s.Kind {
	case setup.StepInstallTool:
		return "Instalar " + s.Label
	case setup.StepRegisterLauncher:
		return "Poder abrir " + s.Label + " desde tus mundos"
	case setup.StepInstallPlugin:
		return "Conectar la memoria"
	case setup.StepInstallConfig:
		return s.Label + " en " + s.Detail
	case setup.StepInstallSkill:
		return "Agregar " + s.Label
	case setup.StepAuth:
		return "Conectar tu cuenta de " + s.Label
	default:
		return s.Label
	}
}

// stepIcon shows a planned step's decision.
func stepIcon(status setup.StepStatus) string {
	switch status {
	case setup.StepAlreadyPresent:
		return "ok"
	case setup.StepSkippedUserOwned:
		return "--"
	case setup.StepUnsupported:
		return "x "
	default:
		return "+ "
	}
}

// phaseIcon shows an executed step's outcome.
func phaseIcon(p setup.Phase) string {
	switch p {
	case setup.PhaseSucceeded:
		return "ok"
	case setup.PhaseFailed:
		return "x "
	case setup.PhaseSkipped:
		return "--"
	default:
		return "* "
	}
}

// providerNames renders missing providers for a human.
func providerNames(kinds []setup.ProviderKind) string {
	names := make([]string, 0, len(kinds))
	for _, k := range kinds {
		names = append(names, k.String())
	}
	return strings.Join(names, ", ")
}

// flatten collapses s onto one line and shortens it to max runes. Installer
// errors arrive multi-line; a progress list needs one line per step.
func flatten(s string, max int) string {
	s = strings.TrimSpace(strings.ReplaceAll(s, "\n", " "))
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	if max <= 1 {
		return string(r[:max])
	}
	return string(r[:max-1]) + "..."
}

// setupCallToAction is the line the welcome screen shows on a fresh machine.
func setupCallToAction() string {
	return lipgloss.NewStyle().Bold(true).Render("Empezá acá - instalar todo") +
		HintStyle.Render("   [s]")
}
