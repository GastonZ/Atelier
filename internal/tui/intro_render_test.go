package tui_test

// Rendering check for the direction A palette (S3 / T5). Tests normally run
// without a color profile, so this one forces TrueColor to see the escapes.

import (
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
	"github.com/gastonz/atelier/internal/tui"
	"github.com/muesli/termenv"
)

func TestRenderDragonFrame_UsesRegionPalette(t *testing.T) {
	prev := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(termenv.TrueColor)
	defer lipgloss.SetColorProfile(prev)

	final := tui.RenderDragonFrame(tui.DragonIntroSteps - 1)
	for name, sgr := range map[string]string{
		"dragonRed #8B0000":   "38;2;139;0;0",
		"dragonEmber #a83232": "38;2;168;50;50",
		// colorful rounds 0xb4 to 179, so match the green/blue channels.
		"Lavender #b4befe": ";190;254m",
	} {
		if !strings.Contains(final, sgr) {
			t.Errorf("final frame has no %s foreground (%s)", name, sgr)
		}
	}
	if row0 := strings.Split(final, "\n")[0]; !strings.Contains(row0, "\x1b[2;38;2;") {
		t.Errorf("stars should be rendered faint Lavender; row 0 = %q", row0)
	}
	if strings.Contains(tui.RenderDragonFrame(0), "38;2;139;0;0") {
		t.Error("frame 0 (starfield) must not draw the dragon")
	}
	if got := stripANSI(final); got != tui.DragonArt {
		t.Error("final rendered frame, without escapes, must equal DragonArt")
	}
}

// stripANSI drops CSI escape sequences.
func stripANSI(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == 0x1b && i+1 < len(s) && s[i+1] == '[' {
			j := i + 2
			for j < len(s) && (s[j] < 0x40 || s[j] > 0x7e) {
				j++
			}
			i = j
			continue
		}
		b.WriteByte(s[i])
	}
	return b.String()
}
