// intro.go — direction A ("El Portal del Dragon", S3/T5) color mask and the
// welcome-screen entrance animation.
//
// Everything about the art is a pure function of DragonArt:
//   - dragonRegion classifies each cell (star, portal ring, rune, swirl, eye,
//     ember accent, dragon silhouette) — the color mask.
//   - dragonCellVisible decides whether a cell is shown at a given animation
//     step; reveals only ever grow, and the last step shows the whole art.
//
// The storyboard (design/isekai-theme/direction-a.txt) maps onto the steps:
//
//	step 0      F1 starfield only (Lavender, faint)
//	steps 1-4   F2 the two portal rings trace themselves clockwise from the top
//	steps 5-6   F3 runes light up (half, then all) and the floor swirl appears (Ember)
//	step 7      F4 the eyes (@) (@) open inside the portal (Ember)
//	steps 8-12  F5 the dragon is revealed from the centre outward (head, claws, wings)
//	step 13     F6 final art + tagline, subtitle and hints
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
const DragonIntroSteps = 14

// DragonIntroInterval is the delay between animation frames
// ((DragonIntroSteps-1) x 85 ms ~= 1.1 s in total).
const DragonIntroInterval = 85 * time.Millisecond

// introNoAnimationEnv disables the entrance animation when set to anything
// other than "", "0" or "false" (documented as ATELIER_NO_ANIMATION=1).
const introNoAnimationEnv = "ATELIER_NO_ANIMATION"

// Storyboard step boundaries (see the file header).
const (
	introStepRingFrom   = 1
	introRingSteps      = 4
	introStepRunes      = 5
	introStepEyes       = 7
	introStepDragonFrom = 8
	introDragonSteps    = 5
)

// Region letters used by the color mask (DragonMask).
const (
	regionNone   byte = ' '
	regionStar   byte = 's' // background stars — Lavender, faint
	regionRing   byte = 'r' // portal rings — Lavender
	regionRune   byte = 'u' // rune band + x * o — Lavender
	regionSwirl  byte = 'w' // vortex floor ~ — dragonEmber
	regionEye    byte = 'e' // (@) (@) — dragonEmber
	regionAccent byte = 'a' // fangs v V v / ^ ^ ^, nostrils o o — dragonEmber
	regionDragon byte = 'd' // silhouette: wings, head, neck, claws — dragonRed
)

var dragonLines = strings.Split(DragonArt, "\n")

// portalRingLeft lists, per art row, the column spans (inclusive) of the outer
// and inner portal rings on the left half. The right half mirrors it. From
// portalFloorRow down, every glyph that is not a rune or swirl is ring.
var portalRingLeft = map[int][][2]int{
	5:  {{16, 17}},
	6:  {{13, 15}},
	7:  {{11, 12}},
	8:  {{9, 10}, {17, 19}},
	9:  {{7, 8}, {15, 16}},
	10: {{6, 6}, {13, 14}},
	11: {{5, 5}, {12, 12}},
	12: {{4, 4}, {11, 11}},
	13: {{4, 4}, {10, 10}},
	14: {{3, 3}, {9, 9}},
	15: {{3, 3}, {9, 9}},
	16: {{3, 3}, {9, 9}},
	17: {{4, 4}, {10, 10}},
	18: {{4, 4}, {11, 11}},
	19: {{5, 5}, {12, 13}},
}

const portalFloorRow = 20

// portalAxisCol is the art's vertical symmetry axis: the drawing spans cols
// 0-90 plus one padding column, so col c mirrors to 2*portalAxisCol-c.
const portalAxisCol = 45

// Geometric centres (row, col) used by the angular and radial reveal masks.
// Columns are halved when measuring distance because terminal cells are
// roughly twice as tall as they are wide.
const (
	portalCentreRow = 16.0
	dragonCentreRow = 11.0
)

func artCentreCol() float64 { return portalAxisCol }

func inPortalRing(row, col int) bool {
	spans, ok := portalRingLeft[row]
	if !ok {
		return false
	}
	mirror := 2*portalAxisCol - col
	for _, s := range spans {
		if (col >= s[0] && col <= s[1]) || (mirror >= s[0] && mirror <= s[1]) {
			return true
		}
	}
	return false
}

// dragonRegion classifies one cell of DragonArt. Pure and deterministic.
func dragonRegion(row, col int) byte {
	if row < 0 || row >= len(dragonLines) || col < 0 || col >= len(dragonLines[row]) {
		return regionNone
	}
	ch := dragonLines[row][col]
	last := len(dragonLines) - 1
	switch {
	case ch == ' ':
		return regionNone
	case row == 0 || row == last || col == 0 || col == DragonCols-1 || (row == 1 && ch == '*'):
		return regionStar
	case ch == '~':
		return regionSwirl
	case ch == '(' || ch == '@' || ch == ')':
		return regionEye
	case row >= 11 && row <= 14 && col >= 40 && col <= 51 && strings.IndexByte("ovV^", ch) >= 0:
		return regionAccent
	case row >= 8 && strings.IndexByte("+xo*", ch) >= 0:
		return regionRune
	case row >= portalFloorRow || inPortalRing(row, col):
		return regionRing
	default:
		return regionDragon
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

// DragonCellColor returns the hex color of a cell per the direction A color
// map, or "" for blank / out-of-range cells.
func DragonCellColor(row, col int) string {
	switch dragonRegion(row, col) {
	case regionStar, regionRing, regionRune:
		return cLavender
	case regionSwirl, regionEye, regionAccent:
		return dragonEmber
	case regionDragon:
		return dragonRed
	}
	return ""
}

// portalAngle is the clockwise angle of a cell around the portal centre, 0 at
// the top, in [0, 2*pi).
func portalAngle(row, col int) float64 {
	dx := (float64(col) - artCentreCol()) / 2
	dy := float64(row) - portalCentreRow
	a := math.Atan2(dx, -dy)
	if a < 0 {
		a += 2 * math.Pi
	}
	return a
}

func dragonRadius(row, col int) float64 {
	dx := (float64(col) - artCentreCol()) / 2
	dy := float64(row) - dragonCentreRow
	return math.Hypot(dx, dy)
}

// dragonMaxRadius is the radius of the farthest dragon cell (a wing tip).
var dragonMaxRadius = func() float64 {
	maxR := 0.0
	for r, line := range dragonLines {
		for c := 0; c < len(line); c++ {
			if reg := dragonRegion(r, c); reg == regionDragon || reg == regionAccent {
				maxR = math.Max(maxR, dragonRadius(r, c))
			}
		}
	}
	return maxR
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
	case regionStar:
		return true
	case regionRing:
		k := step - introStepRingFrom + 1
		if k <= 0 {
			return false
		}
		return k >= introRingSteps || portalAngle(row, col) < 2*math.Pi*float64(k)/introRingSteps
	case regionRune:
		return step > introStepRunes || (step == introStepRunes && (row+col)%2 == 0)
	case regionSwirl:
		return step >= introStepRunes
	case regionEye:
		return step >= introStepEyes
	case regionDragon, regionAccent:
		k := step - introStepDragonFrom + 1
		if k <= 0 {
			return false
		}
		return k >= introDragonSteps || dragonRadius(row, col) <= dragonMaxRadius*float64(k)/introDragonSteps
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
	case regionStar:
		return PortalStarStyle, true
	case regionRing, regionRune:
		return PortalStyle, true
	case regionSwirl, regionEye, regionAccent:
		return DragonEmberStyle, true
	case regionDragon:
		return DragonRedStyle, true
	}
	return lipgloss.Style{}, false
}

// RenderDragonFrame renders DragonFrame(step) with the direction A palette,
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

// welcomeFits reports whether the terminal can hold the full welcome block.
func (m Model) welcomeFits() bool {
	return m.Width >= DragonCols && m.Height >= DragonRows+m.welcomeChromeRows()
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
