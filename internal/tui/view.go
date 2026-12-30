package tui

import (
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/gastonz/atelier/internal/disk"
	"github.com/gastonz/atelier/internal/transcripts"
)

// View renders the current screen state as a string.
// Bubble Tea calls this after every model update to refresh the display.
func (m Model) View() string {
	if m.Quitting {
		return "Hasta el próximo cruce.\n"
	}
	switch m.Screen {
	case ScreenWelcome:
		return m.viewWelcome()
	case ScreenProjects:
		return m.viewProjects()
	case ScreenAddProject:
		return m.viewAddProject()
	case ScreenProjectActions:
		return m.viewProjectActions()
	case ScreenConfirmDelete:
		return m.viewConfirmDelete()
	case ScreenAgentMonitor:
		return m.viewAgentMonitor()
	case ScreenAgentZoom:
		return m.viewAgentZoom()
	case ScreenAgentReplay:
		return m.viewAgentReplay()
	case ScreenMemoryBrowser:
		return m.viewMemoryBrowser()
	case ScreenProjectHistory:
		return m.viewProjectHistory()
	case ScreenDiskUsage:
		return m.viewDiskUsage()
	case ScreenLaunchers:
		return m.viewLaunchers()
	case ScreenLauncherForm:
		return m.viewLauncherForm()
	case ScreenMemoryLink:
		return m.viewMemoryLink()
	case ScreenSetupPack:
		return m.viewSetupPack()
	case ScreenSetupPreflight:
		return m.viewSetupPreflight()
	case ScreenSetupProgress:
		return m.viewSetupProgress()
	case ScreenSetupDone:
		return m.viewSetupDone()
	case ScreenSetupWizard:
		return m.viewSetupWizard()
	case ScreenSetupAuth:
		return m.viewSetupAuth()
	}
	return ""
}

// viewWelcome renders the welcome/mission-control screen.
// Forks on terminal size: full welcome with dragon art when the terminal is large enough,
// or a minimal text-only fallback when the terminal is too small.
func (m Model) viewWelcome() string {
	if m.welcomeFits() {
		return m.renderFullWelcome()
	}
	return m.renderSmallFallback()
}

// renderFullWelcome composes the complete welcome screen:
// portal + dragon art (per-region palette) + tagline + subtitle + hints.
// While the entrance animation runs, the art shows the current frame and the
// text rows stay blank (same height, so nothing jumps when they appear).
// The art is cropped to the rows the text leaves free (portal ring rows only,
// never the dragon), re-evaluated on every render so resizing adapts live.
func (m Model) renderFullWelcome() string {
	art := RenderDragonFrameFit(m.introStep, m.welcomeArtRows())
	tagline := TaglineStyle.Render("Dragon Atelier")
	subtitle := SubtitleStyle.Render("Portal entre mundos para tus agentes")
	hint := HintStyle.Render("q: volver a tu mundo")
	enterHint := HintStyle.Render("presioná Enter para cruzar a tus mundos")
	keysHint := HintStyle.Render("a: gremio de agentes  ·  l: portales  ·  s: setup")

	// On a machine where setup has never run, the call to action outranks
	// everything else: a new user should not have to find it among the hints.
	lines := []string{art, "", tagline, subtitle, ""}
	if m.setupConfigured() && m.firstRun() {
		lines = append(lines, setupCallToAction(), "")
	}
	lines = append(lines, enterHint, keysHint, hint)
	if m.introAnimating() {
		for i := 1; i < len(lines); i++ {
			lines[i] = ""
		}
	}

	block := lipgloss.JoinVertical(lipgloss.Center, lines...)
	canvas := lipgloss.Place(m.Width, m.Height, lipgloss.Center, lipgloss.Center, block)

	// Float the now-playing card in the top-left corner, over the canvas.
	if card := renderNowPlaying(m.currentTrack, m.barLevels); card != "" {
		canvas = overlayTopLeft(canvas, card, 1, 2)
	}
	return canvas
}

// renderSmallFallback renders a minimal text-only welcome for small terminals.
func (m Model) renderSmallFallback() string {
	tagline := TaglineStyle.Render("Dragon Atelier")
	note := SubtitleStyle.Render("Agrandá la ventana para ver el portal")
	hint := HintStyle.Render("q: volver a tu mundo")
	enterHint := HintStyle.Render("presioná Enter para cruzar a tus mundos")

	// The call to action belongs here too. Small windows are common (a 120x40
	// terminal is too short for the portal, and so are most split panes) —
	// hiding the most important action behind a resize would lose exactly the people this
	// screen exists for.
	lines := []string{tagline, note, ""}
	if m.setupConfigured() && m.firstRun() {
		lines = append(lines, setupCallToAction(), "")
	}
	lines = append(lines, enterHint, hint)

	block := lipgloss.JoinVertical(lipgloss.Center, lines...)
	if m.Width > 0 && m.Height > 0 {
		return lipgloss.Place(m.Width, m.Height, lipgloss.Center, lipgloss.Center, block)
	}
	return block
}

// viewProjects renders the project list screen (ScreenProjects).
func (m Model) viewProjects() string {
	title := TitleBarStyle.Render("=== Tus Mundos ===")

	var body string
	if len(m.projects) == 0 {
		// Empty state — S2.7
		empty := lipgloss.JoinVertical(lipgloss.Left,
			"",
			"  Todavía no descubriste ningún mundo.",
			"  Presioná `n` para descubrir tu primer mundo.",
			"",
		)
		body = empty
	} else if m.ListInited {
		body = m.list.View()
	} else {
		body = HintStyle.Render("  Invocando los mundos...")
	}

	var flash string
	if m.ActionFlash != "" {
		flash = FlashSuccessStyle.Render("  " + m.ActionFlash)
	}

	var footer string
	if len(m.projects) == 0 {
		footer = FooterHintStyle.Render("  n: descubrir  ·  esc: volver")
	} else {
		footer = FooterHintStyle.Render(CopyFooterProjectsExt)
	}

	parts := []string{title, body}
	if flash != "" {
		parts = append(parts, flash)
	}
	parts = append(parts, footer)

	return lipgloss.JoinVertical(lipgloss.Left, parts...)
}

// viewAddProject renders the add project form (ScreenAddProject).
func (m Model) viewAddProject() string {
	title := TitleBarStyle.Render("=== Descubrir un nuevo mundo ===")

	nameLbl := "  Nombre"
	pathLbl := "  Sendero"
	if m.AddFocus == 0 {
		nameLbl = lipgloss.NewStyle().Bold(true).Render(nameLbl)
	} else {
		pathLbl = lipgloss.NewStyle().Bold(true).Render(pathLbl)
	}

	nameField := nameLbl + "\n  " + m.nameInput.View()
	pathField := pathLbl + "\n  " + m.pathInput.View()

	parts := []string{title, "", nameField, "", pathField}

	if m.AddError != "" {
		errLine := "  " + ErrorInlineStyle.Render(m.AddError)
		parts = append(parts, "", errLine)
	}

	footer := FooterHintStyle.Render("  tab: alternar  ·  enter: confirmar  ·  esc: cancelar")
	parts = append(parts, "", footer)

	return lipgloss.JoinVertical(lipgloss.Left, parts...)
}

// viewProjectActions renders the project action menu (ScreenProjectActions).
func (m Model) viewProjectActions() string {
	// Find the selected project name/path for the title
	proj := m.findProject(m.SelectedID)
	projectName := m.SelectedID
	projectPath := ""
	if proj != nil {
		projectName = proj.Name
		projectPath = proj.Path
	}

	title := TitleBarStyle.Render("=== " + projectName + " ===")
	pathLine := SubtitleStyle.Render("  " + projectPath)

	actions := m.buildProjectActions()

	var actionLines []string
	for i, a := range actions {
		label := a.label
		if a.kind == actionLauncher && !a.available {
			label += " (no instalado)"
		}
		if i == m.ActionCursor {
			actionLines = append(actionLines, SelectedRowStyle.Render("  [*] "+label))
		} else {
			actionLines = append(actionLines, "  [ ] "+label)
		}
	}

	parts := []string{title, pathLine, ""}
	parts = append(parts, actionLines...)
	parts = append(parts, "")

	if m.ActionFlash != "" {
		parts = append(parts, FlashSuccessStyle.Render("  "+m.ActionFlash), "")
	}

	footer := FooterHintStyle.Render("  j/k: navegar  ·  enter: ejecutar  ·  esc: volver")
	parts = append(parts, footer)

	return lipgloss.JoinVertical(lipgloss.Left, parts...)
}

// viewConfirmDelete renders the deletion confirmation screen (ScreenConfirmDelete).
func (m Model) viewConfirmDelete() string {
	proj := m.findProject(m.SelectedID)
	projectName := m.SelectedID
	projectPath := ""
	if proj != nil {
		projectName = proj.Name
		projectPath = proj.Path
	}

	prompt := fmt.Sprintf("¿Borrar el mundo %q?", projectName)
	pathLine := SubtitleStyle.Render(projectPath)
	instruction := "(y / n)"
	footer := FooterHintStyle.Render("y: confirmar  ·  n / esc: cancelar")

	inner := lipgloss.JoinVertical(lipgloss.Center,
		TaglineStyle.Render(prompt),
		"",
		pathLine,
		"",
		HintStyle.Render(instruction),
		"",
		footer,
	)

	if m.Width > 0 && m.Height > 0 {
		return lipgloss.Place(m.Width, m.Height, lipgloss.Center, lipgloss.Center, inner)
	}
	return inner
}

// ============================================================================
// Agent monitor views
// ============================================================================

// viewAgentMonitor renders ScreenAgentMonitor — live tile grid.
func (m Model) viewAgentMonitor() string {
	title := TitleBarStyle.Render("=== El Gremio ===")

	// Flash line (watcher errors, price warnings)
	var flash string
	if m.AgentFlash != "" {
		flash = AgentFlashStyle.Render("  " + m.AgentFlash)
	}

	// Body: empty state or tile list
	var body string
	if len(m.agentSessions) == 0 {
		emptyText := CopyMonitorEmpty
		if m.Width > 0 && m.Height > 0 {
			body = lipgloss.Place(m.Width, m.Height-4, lipgloss.Center, lipgloss.Center, emptyText)
		} else {
			body = emptyText
		}
	} else {
		body = m.renderTileList()
	}

	footer := FooterHintStyle.Render(CopyFooterMonitor)

	parts := []string{title}
	if flash != "" {
		parts = append(parts, flash)
	}
	parts = append(parts, body, footer)
	return lipgloss.JoinVertical(lipgloss.Left, parts...)
}

// renderTileList renders all session tiles stacked vertically.
func (m Model) renderTileList() string {
	var rows []string
	for i, s := range m.agentSessions {
		rows = append(rows, m.renderTile(i, s))
		// Expanded sub-agents
		if m.agentExpanded[s.ID] {
			for _, sub := range s.SubSessions {
				rows = append(rows, SubAgentIndentStyle.Render(m.renderSubTile(sub)))
			}
		}
	}
	return strings.Join(rows, "\n")
}

// renderTile renders a single root session tile.
func (m Model) renderTile(idx int, s transcripts.Session) string {
	selected := idx == m.AgentTileCursor

	name := s.ProjectName
	if name == "" {
		name = CopyMonitorUnmatched
	}

	// Last activity line
	since := relativeTime(s.LastEventTime)
	header := fmt.Sprintf("%s  ·  %s", name, since)

	// Cost line
	costLine := TileCostStyle.Render(fmt.Sprintf(CopyCostLine, s.AccumulatedUSD))

	// Sub-agent indicator
	var subLine string
	if len(s.SubSessions) > 0 {
		if m.agentExpanded[s.ID] {
			subLine = fmt.Sprintf("  %d compañeros (abiertos)", len(s.SubSessions))
		} else {
			subLine = fmt.Sprintf("  %d compañeros", len(s.SubSessions))
		}
	}

	// Last event preview
	var lastEvt string
	if len(s.Events) > 0 {
		lastEvt = TileLastEventHeaderStyle.Render(CopyLastEventHeader) + " " + eventPreview(s.Events[len(s.Events)-1])
	}

	inner := header + "\n" + costLine
	if subLine != "" {
		inner += "\n" + subLine
	}
	if lastEvt != "" {
		inner += "\n" + lastEvt
	}

	if selected {
		return TileActiveStyle.Render(inner)
	}
	return TileInactiveStyle.Render(inner)
}

// renderSubTile renders a sub-agent session as a compact nested tile.
func (m Model) renderSubTile(s transcripts.Session) string {
	name := s.ProjectName
	if name == "" {
		name = "compañero"
	}
	since := relativeTime(s.LastEventTime)
	return fmt.Sprintf("  · %s  %s  %s", name, since, fmt.Sprintf(CopyCostLine, s.AccumulatedUSD))
}

// viewAgentZoom renders ScreenAgentZoom — detail view for a single session.
func (m Model) viewAgentZoom() string {
	title := TitleBarStyle.Render("=== El Gremio — Detalle ===")

	// Find the zoomed session
	var s *transcripts.Session
	for i := range m.agentSessions {
		if m.agentSessions[i].ID == m.AgentZoomedID {
			s = &m.agentSessions[i]
			break
		}
	}

	var body string
	if s == nil {
		body = SubtitleStyle.Render("  Sesión perdida entre mundos.")
	} else {
		name := s.ProjectName
		if name == "" {
			name = CopyMonitorUnmatched
		}
		since := relativeTime(s.LastEventTime)
		costLine := TileCostStyle.Render(fmt.Sprintf(CopyCostLine, s.AccumulatedUSD))
		lastEvt := ""
		if len(s.Events) > 0 {
			lastEvt = TileLastEventHeaderStyle.Render(CopyLastEventHeader) + "\n  " + eventPreview(s.Events[len(s.Events)-1])
		}

		lines := []string{
			SubtitleStyle.Render("  " + name + "  ·  " + since),
			"  " + costLine,
		}
		if lastEvt != "" {
			lines = append(lines, "  "+lastEvt)
		}
		body = strings.Join(lines, "\n")
	}

	// Flash
	var flash string
	if m.AgentFlash != "" {
		flash = AgentFlashStyle.Render("  " + m.AgentFlash)
	}

	footer := FooterHintStyle.Render(CopyFooterZoom)

	parts := []string{title, body}
	if flash != "" {
		parts = append(parts, flash)
	}
	parts = append(parts, footer)
	return lipgloss.JoinVertical(lipgloss.Left, parts...)
}

// viewAgentReplay renders ScreenAgentReplay — step-by-step event replay.
func (m Model) viewAgentReplay() string {
	title := ReplayHeaderStyle.Render(CopyReplayHeader)

	// Status line: cursor/total, speed, paused flag
	totalEvents := len(m.replayEvents)
	paused := ""
	if m.ReplayPaused {
		paused = "  [pausado]"
	}
	status := fmt.Sprintf("  evento %d / %d  ·  velocidad %.1fx%s",
		m.ReplayCursor+1, totalEvents, m.ReplaySpeed, paused)

	// Current event body
	var eventBody string
	if totalEvents > 0 && m.ReplayCursor < totalEvents {
		eventBody = "  " + eventPreview(m.replayEvents[m.ReplayCursor])
	}

	footer := FooterHintStyle.Render(CopyFooterReplay)

	parts := []string{title, status}
	if eventBody != "" {
		parts = append(parts, eventBody)
	}
	parts = append(parts, footer)
	return lipgloss.JoinVertical(lipgloss.Left, parts...)
}

// ============================================================================
// Daily driver pack views (T34, T37, T39, T41)
// ============================================================================

// viewMemoryBrowser renders ScreenMemoryBrowser.
func (m Model) viewMemoryBrowser() string {
	title := TitleBarStyle.Render("=== Memorias del mundo ===")

	// Detail mode: show viewport.
	if m.memoryViewing != nil {
		header := SubtitleStyle.Render(fmt.Sprintf("  %s  [%s]  %s",
			FormatHistoryDate(m.memoryViewing.Timestamp),
			m.memoryViewing.Type,
			m.memoryViewing.Title))
		body := m.memoryViewport.View()
		flash := ""
		if m.memoryError != "" {
			flash = AgentFlashStyle.Render("  " + m.memoryError)
		}
		footer := FooterHintStyle.Render(CopyFooterMemoryDetail)
		parts := []string{title, header, body}
		if flash != "" {
			parts = append(parts, flash)
		}
		parts = append(parts, footer)
		return lipgloss.JoinVertical(lipgloss.Left, parts...)
	}

	// List mode.
	var body string
	if m.memoryLoading {
		body = HintStyle.Render("  " + CopyMemoryLoading)
	} else if m.memoryError != "" {
		body = AgentFlashStyle.Render("  " + m.memoryError)
	} else if len(m.memoryEntries) == 0 {
		body = HintStyle.Render("  " + CopyMemoryEmpty)
	} else {
		body = m.memoryList.View()
	}

	footer := FooterHintStyle.Render(CopyFooterMemoryList)
	return lipgloss.JoinVertical(lipgloss.Left, title, body, footer)
}

// viewProjectHistory renders ScreenProjectHistory.
func (m Model) viewProjectHistory() string {
	title := TitleBarStyle.Render("=== Crónica ===")

	// Detail mode: show viewport.
	if m.historyViewingRef != "" {
		var header string
		if m.historyDetailLoading {
			header = HintStyle.Render("  " + CopyHistoryLoading)
		}
		body := m.historyViewport.View()
		footer := FooterHintStyle.Render(CopyFooterHistoryDetail)
		parts := []string{title}
		if header != "" {
			parts = append(parts, header)
		}
		parts = append(parts, body, footer)
		return lipgloss.JoinVertical(lipgloss.Left, parts...)
	}

	// List mode.
	var body string
	if m.historyLoading {
		body = HintStyle.Render("  " + CopyHistoryLoading)
	} else if m.historyError != "" {
		body = AgentFlashStyle.Render("  " + m.historyError)
	} else if len(m.historyEntries) == 0 {
		body = HintStyle.Render("  " + CopyHistoryEmpty)
	} else {
		body = m.historyList.View()
	}

	footer := FooterHintStyle.Render(CopyFooterHistoryList)
	return lipgloss.JoinVertical(lipgloss.Left, title, body, footer)
}

// viewDiskUsage renders ScreenDiskUsage.
func (m Model) viewDiskUsage() string {
	title := TitleBarStyle.Render("=== Tesoro del Dragón ===")

	if m.diskLoading {
		footer := FooterHintStyle.Render(CopyFooterDiskUsage)
		return lipgloss.JoinVertical(lipgloss.Left, title,
			HintStyle.Render("  "+CopyDiskLoading), footer)
	}

	if m.diskError != "" {
		footer := FooterHintStyle.Render(CopyFooterDiskUsage)
		return lipgloss.JoinVertical(lipgloss.Left, title,
			AgentFlashStyle.Render("  "+m.diskError), footer)
	}

	var rows []string

	// Row 0: Engram DB
	engramLine := fmt.Sprintf("  Engram DB:     %s", disk.HumanReadable(m.diskEngramBytes))
	if m.diskCursor == 0 {
		rows = append(rows, SelectedRowStyle.Render(engramLine))
	} else {
		rows = append(rows, engramLine)
	}

	// Row 1: Claude projects total
	claudeLine := fmt.Sprintf("  Claude total:  %s", disk.HumanReadable(m.diskClaudeProjectsTotal))
	if m.diskCursor == 1 {
		rows = append(rows, SelectedRowStyle.Render(claudeLine))
	} else {
		rows = append(rows, claudeLine)
	}

	// Rows 2+: per-tomo
	for idx, p := range m.projects {
		var size string
		if m.diskPerTomo != nil {
			if b, ok := m.diskPerTomo[p.ID]; ok && b > 0 {
				size = disk.HumanReadable(b)
			} else {
				size = CopyDiskZeroPerTomo
			}
		} else {
			size = CopyDiskZeroPerTomo
		}
		line := fmt.Sprintf("  %-20s %s", p.Name, size)
		rowIdx := idx + 2
		if m.diskCursor == rowIdx {
			rows = append(rows, SelectedRowStyle.Render(line))
		} else {
			rows = append(rows, line)
		}
	}

	body := strings.Join(rows, "\n")
	footer := FooterHintStyle.Render(CopyFooterDiskUsage)
	return lipgloss.JoinVertical(lipgloss.Left, title, "", body, "", footer)
}

// ============================================================================
// Shared view helpers
// ============================================================================

// nowFunc is the clock used by relativeTime. It defaults to time.Now but is
// overridable in tests so relative-time rendering is deterministic regardless
// of the real wall clock (golden tests depend on this).
var nowFunc = time.Now

// relativeTime returns a human-readable relative time string ("2m ago", "just now").
func relativeTime(t time.Time) string {
	if t.IsZero() {
		return "—"
	}
	diff := nowFunc().Sub(t)
	switch {
	case diff < time.Minute:
		return "ahora mismo"
	case diff < time.Hour:
		return fmt.Sprintf("%dm", int(diff.Minutes()))
	case diff < 24*time.Hour:
		return fmt.Sprintf("%dh", int(diff.Hours()))
	default:
		return fmt.Sprintf("%dd", int(diff.Hours()/24))
	}
}

// eventPreview returns a one-line summary of an event for display.
func eventPreview(evt transcripts.Event) string {
	if evt == nil {
		return "—"
	}
	switch e := evt.(type) {
	case *transcripts.AssistantEvent:
		preview := e.Text
		if len(preview) > 80 {
			preview = preview[:80] + "…"
		}
		return preview
	case *transcripts.ToolUseEvent:
		return "tool: " + e.ToolName
	case *transcripts.UserEvent:
		preview := e.Text
		if len(preview) > 60 {
			preview = preview[:60] + "…"
		}
		return "user: " + preview
	case *transcripts.ToolResultEvent:
		if e.IsError {
			return "tool_result: [error] " + e.OutputSummary
		}
		return "tool_result: " + e.OutputSummary
	default:
		return fmt.Sprintf("[%T]", evt)
	}
}
