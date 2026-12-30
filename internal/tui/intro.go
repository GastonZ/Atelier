// intro.go — color mask and entrance animation of the welcome art (S3/T5):
// the user's original dragon emerging from an elliptical rune portal (L16, L17).
//
// Everything about the art is a pure function of DragonArt and
// originalDragonArt:
//   - dragonRegion classifies each cell — the color mask: a cell is dragon iff
//     the original dragon has a glyph there (row offset dragonRowOffset), so
//     the dragon keeps its exact shape and its single dragonRed color; every
//     other '.' is a portal sparkle and every other glyph is the portal ring.
//   - dragonCellVisible decides whether a cell is shown at a given animation
//     step; reveals only ever grow, and the last step shows the whole art.
//
// Storyboard (one step every DragonIntroInterval, ~1.3 s in total):
//
//	step 0       blank (also shown while the first frame is pending)
//	steps 1-6    the portal ring traces itself clockwise from the top around
//	             the ellipse centre
//	steps 7-8    the sparkles appear (half, then all) — faint Lavender
//	steps 9-15   the dragon is revealed from the portal centre outward
//	step 15      final art + tagline, subtitle and hints
package tui

import (
	"math"
	"os"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// DragonIntroSteps is the number of animation frames; frame DragonIntroSteps-1
// is the final, static welcome.
const DragonIntroSteps = 16

// DragonIntroInterval is the delay between animation frames
// ((DragonIntroSteps-1) x 85 ms ~= 1.3 s in total).
const DragonIntroInterval = 85 * time.Millisecond

// introNoAnimationEnv disables the entrance animation when set to anything
// other than "", "0" or "false" (documented as ATELIER_NO_ANIMATION=1).
const introNoAnimationEnv = "ATELIER_NO_ANIMATION"

// Storyboard step boundaries (see the file header).
const (
	introStepRingFrom   = 1
	introRingSteps      = 6
	introStepSparkles   = 7
	introStepDragonFrom = 9
	introDragonSteps    = DragonIntroSteps - introStepDragonFrom
)

// Region letters used by the color mask (DragonMask).
const (
	regionNone    byte = ' '
	regionDragon  byte = 'd' // the original dragon — dragonRed
	regionRing    byte = 'r' // portal ring and its runes — Lavender
	regionSparkle byte = 's' // '.' sparkles around the dragon — faint Lavender
)

var (
	dragonLines   = strings.Split(DragonArt, "\n")
	originalLines = strings.Split(originalDragonArt, "\n")
)

// Portal ellipse centre (row, col) on the 46x100 canvas. Angles and distances
// are measured with each axis normalised by its half-size, so the ring trace
// and the radial reveal follow the ellipse.
const (
	portalCentreRow = 22.5
	portalCentreCol = 49.5
)

// isOriginalDragonCell reports whether the original dragon has a glyph at
// this DragonArt cell.
func isOriginalDragonCell(row, col int) bool {
	r := row - dragonRowOffset
	return r >= 0 && r < len(originalLines) && col >= 0 && col < len(originalLines[r]) && originalLines[r][col] != ' '
}

// dragonRegion classifies one cell of DragonArt. Pure and deterministic.
func dragonRegion(row, col int) byte {
	if row < 0 || row >= len(dragonLines) || col < 0 || col >= len(dragonLines[row]) {
		return regionNone
	}
	switch ch := dragonLines[row][col]; {
	case ch == ' ':
		return regionNone
	case isOriginalDragonCell(row, col):
		return regionDragon
	case ch == '.':
		return regionSparkle
	default:
		return regionRing
	}
}

// DragonMask returns the region letter of every cell of DragonArt, with the
// same shape as the art (blank where the art is blank).
func DragonMask() string {
	var b strings.Builder
	for r, line := range dragonLines {
		if r > 0 {
			b.WriteByte('\n')
		}
		for c := 0; c < len(line); c++ {
			b.WriteByte(dragonRegion(r, c))
		}
	}
	return b.String()
}

// DragonCellColor returns the hex color of a cell, or "" for blank /
// out-of-range cells.
func DragonCellColor(row, col int) string {
	switch dragonRegion(row, col) {
	case regionRing, regionSparkle:
		return cLavender
	case regionDragon:
		return dragonRed
	}
	return ""
}

// portalAngle is the clockwise angle of a cell around the portal centre, 0 at
// the top, in [0, 2*pi).
func portalAngle(row, col int) float64 {
	dx := (float64(col) - portalCentreCol) / portalCentreCol
	dy := (float64(row) - portalCentreRow) / portalCentreRow
	a := math.Atan2(dx, -dy)
	if a < 0 {
		a += 2 * math.Pi
	}
	return a
}

// portalDistance is the ellipse-normalised distance from the portal centre.
func portalDistance(row, col int) float64 {
	return math.Hypot((float64(col)-portalCentreCol)/portalCentreCol, (float64(row)-portalCentreRow)/portalCentreRow)
}

// dragonMaxDistance is the distance of the farthest dragon cell.
var dragonMaxDistance = func() float64 {
	maxD := 0.0
	for r, line := range dragonLines {
		for c := 0; c < len(line); c++ {
			if dragonRegion(r, c) == regionDragon {
				maxD = math.Max(maxD, portalDistance(r, c))
			}
		}
	}
	return maxD
}()

func clampIntroStep(step int) int {
	if step < 0 {
		return 0
	}
	if step > DragonIntroSteps-1 {
		return DragonIntroSteps - 1
	}
	return step
}

// dragonCellVisible reports whether a cell is drawn at the given step.
// For every cell, once visible it stays visible at all later steps.
func dragonCellVisible(step, row, col int) bool {
	step = clampIntroStep(step)
	reg := dragonRegion(row, col)
	if reg == regionNone {
		return false
	}
	if step == DragonIntroSteps-1 {
		return true
	}
	switch reg {
	case regionRing:
		k := step - introStepRingFrom + 1
		if k <= 0 {
			return false
		}
		return k >= introRingSteps || portalAngle(row, col) < 2*math.Pi*float64(k)/introRingSteps
	case regionSparkle:
		return step > introStepSparkles || (step == introStepSparkles && (row+col)%2 == 0)
	case regionDragon:
		k := step - introStepDragonFrom + 1
		if k <= 0 {
			return false
		}
		return portalDistance(row, col) <= dragonMaxDistance*float64(k)/introDragonSteps
	}
	return false
}

// DragonFrame returns the plain-text art at an animation step: hidden cells
// are blanks, so every frame keeps the art's exact shape. Steps are clamped;
// the final step returns DragonArt itself.
func DragonFrame(step int) string {
	var b strings.Builder
	for r, line := range dragonLines {
		if r > 0 {
			b.WriteByte('\n')
		}
		for c := 0; c < len(line); c++ {
			if dragonCellVisible(step, r, c) {
				b.WriteByte(line[c])
			} else {
				b.WriteByte(' ')
			}
		}
	}
	return b.String()
}

func regionStyle(reg byte) (lipgloss.Style, bool) {
	switch reg {
	case regionSparkle:
		return PortalStarStyle, true
	case regionRing:
		return PortalStyle, true
	case regionDragon:
		return DragonRedStyle, true
	}
	return lipgloss.Style{}, false
}

// RenderDragonFrame renders DragonFrame(step) with the portal palette,
// styling each run of same-region cells once. Blanks stay unstyled.
func RenderDragonFrame(step int) string {
	var b strings.Builder
	for r, line := range dragonLines {
		if r > 0 {
			b.WriteByte('\n')
		}
		for c := 0; c < len(line); {
			reg := regionNone
			if dragonCellVisible(step, r, c) {
				reg = dragonRegion(r, c)
			}
			end := c + 1
			for end < len(line) {
				next := regionNone
				if dragonCellVisible(step, r, end) {
					next = dragonRegion(r, end)
				}
				if next != reg {
					break
				}
				end++
			}
			if style, ok := regionStyle(reg); ok {
				b.WriteString(style.Render(line[c:end]))
			} else {
				b.WriteString(strings.Repeat(" ", end-c))
			}
			c = end
		}
	}
	return b.String()
}

// --- Adaptive height (L18) ---------------------------------------------------

// DragonMinRows is the fewest art rows the welcome ever shows: the rows of the
// original dragon. Only the portal ring rows above and below it are cropped.
var DragonMinRows = len(originalLines)

// dragonCrop returns how many art rows to drop from the top and the bottom so
// the art fits in maxRows: symmetric, the odd row from the bottom, never a
// row of the original dragon (so never fewer than DragonMinRows rows).
func dragonCrop(maxRows int) (top, bottom int) {
	maxTop := dragonRowOffset
	maxBottom := len(dragonLines) - dragonRowOffset - len(originalLines)
	extra := len(dragonLines) - maxRows
	if extra <= 0 {
		return 0, 0
	}
	if extra > maxTop+maxBottom {
		extra = maxTop + maxBottom
	}
	top = min(extra/2, maxTop)
	bottom = extra - top
	if bottom > maxBottom {
		top, bottom = extra-maxBottom, maxBottom
	}
	return top, bottom
}

// cropFrameRows drops the cropped rows from a rendered frame grid (plain or
// colored: every row is one line, styles never span a newline).
func cropFrameRows(frame string, maxRows int) string {
	top, bottom := dragonCrop(maxRows)
	if top == 0 && bottom == 0 {
		return frame
	}
	lines := strings.Split(frame, "\n")
	return strings.Join(lines[top:len(lines)-bottom], "\n")
}

// DragonFrameFit is DragonFrame(step) cropped to at most maxRows rows (never
// below DragonMinRows); the final step is DragonArt cropped the same way.
func DragonFrameFit(step, maxRows int) string {
	return cropFrameRows(DragonFrame(step), maxRows)
}

// RenderDragonFrameFit is RenderDragonFrame(step) cropped like DragonFrameFit.
func RenderDragonFrameFit(step, maxRows int) string {
	return cropFrameRows(RenderDragonFrame(step), maxRows)
}

// --- Bubble Tea wiring -------------------------------------------------------

// introFrameMsg asks the model to show animation frame step.
type introFrameMsg struct{ step int }

// introStartCmd delivers the first frame immediately.
func introStartCmd() tea.Cmd {
	return func() tea.Msg { return introFrameMsg{step: 0} }
}

// introTickCmd schedules the given frame one interval from now.
func introTickCmd(step int) tea.Cmd {
	return tea.Tick(DragonIntroInterval, func(_ time.Time) tea.Msg {
		return introFrameMsg{step: step}
	})
}

// introDisabledByEnv reports whether ATELIER_NO_ANIMATION opts out.
func introDisabledByEnv() bool {
	v := strings.TrimSpace(strings.ToLower(os.Getenv(introNoAnimationEnv)))
	return v != "" && v != "0" && v != "false"
}

// introAnimating reports whether a non-final frame is on screen.
func (m Model) introAnimating() bool {
	return !m.introDone && m.introStep < DragonIntroSteps-1
}

// settleIntro jumps to the final frame and ends the animation for good, so a
// late tick can never restart it.
func (m Model) settleIntro() Model {
	m.introStep = DragonIntroSteps - 1
	m.introDone = true
	return m
}

// welcomeChromeRows is the number of text rows under the art in the full
// welcome: blank, tagline, subtitle, blank, [setup CTA, blank], 3 hints.
func (m Model) welcomeChromeRows() int {
	rows := 7
	if m.setupConfigured() && m.firstRun() {
		rows += 2
	}
	return rows
}

// welcomeArtRows is the height available to the art: the terminal height
// minus the text rows under it. The art is cropped to it (dragonCrop).
func (m Model) welcomeArtRows() int {
	return m.Height - m.welcomeChromeRows()
}

// welcomeFits reports whether the terminal can hold the full welcome block
// with the art cropped as far as it goes (the original dragon rows only):
// 100x49, or 100x51 with the setup call to action.
func (m Model) welcomeFits() bool {
	return m.Width >= DragonCols && m.welcomeArtRows() >= DragonMinRows
}

// handleIntroFrame advances the entrance animation. It never runs when the
// terminal is known to be too small, off the welcome screen, or once settled.
func (m Model) handleIntroFrame(msg introFrameMsg) (tea.Model, tea.Cmd) {
	if m.introDone {
		return m, nil
	}
	sized := m.Width > 0 && m.Height > 0
	if msg.step >= DragonIntroSteps-1 || m.Screen != ScreenWelcome || (sized && !m.welcomeFits()) {
		return m.settleIntro(), nil
	}
	m.introStep = clampIntroStep(msg.step)
	return m, introTickCmd(m.introStep + 1)
}

// PrepareIntro readies a model that is about to be run (the Run entry points
// call it before tea.NewProgram): when the entrance animation will play, the
// welcome starts on frame 0 instead of the final art, so a WindowSizeMsg that
// arrives before the first frame never flashes the full welcome. With
// ATELIER_NO_ANIMATION set, or once settled, the model is returned unchanged.
func (m Model) PrepareIntro() Model {
	if m.introDone || introDisabledByEnv() {
		return m
	}
	m.introStep = 0
	if m.Width > 0 && m.Height > 0 && !m.welcomeFits() {
		return m.settleIntro()
	}
	return m
}
