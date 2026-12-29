package tui_test

// Rendering check for the portal palette (S3 / T5). Tests normally run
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
		"dragonRed #8B0000": "38;2;139;0;0",
		// colorful rounds 0xb4 to 179, so match the green/blue channels.
		"Lavender #b4befe": ";190;254m",
	} {
		if !strings.Contains(final, sgr) {
			t.Errorf("final frame has no %s foreground (%s)", name, sgr)
		}
	}
	// The original dragon was all dragonRed; no ember accents any more.
	if strings.Contains(final, "38;2;168;50;50") {
		t.Error("final frame must not use dragonEmber: the original dragon is all dragonRed")
	}
	if row2 := strings.Split(final, "\n")[2]; !strings.Contains(row2, "\x1b[2;38;2;") {
		t.Errorf("sparkles should be rendered faint Lavender; row 2 = %q", row2)
	}
	if f0 := tui.RenderDragonFrame(0); strings.Contains(f0, "\x1b[") || strings.TrimSpace(f0) != "" {
		t.Error("frame 0 must be blank")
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
