package tui_test

// welcome_crop_test.go — S3 / T5 (L18): the welcome art adapts to the terminal
// height. Portal ring rows above and below the dragon are cropped
// symmetrically (the odd row from the bottom) so the full welcome fits; the
// 42 rows of the original dragon are never cropped. The text fallback only
// appears when even the dragon alone plus the text block does not fit.

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/gastonz/atelier/internal/tui"
)

// Text rows rendered under the art (view.go renderFullWelcome): blank,
// tagline, subtitle, blank, enter hint, keys hint, quit hint = 7; the setup
// call to action adds itself and a blank = 9.
const (
	chromeRows    = 7
	chromeRowsCTA = 9
	dragonOnly    = 42 // rows of the original dragon (rows 2..43 of DragonArt)
)

// croppedArt is DragonArt without its first top and last bottom rows.
func croppedArt(top, bottom int) string {
	lines := strings.Split(tui.DragonArt, "\n")
	return strings.Join(lines[top:len(lines)-bottom], "\n")
}

// sizedView sizes the model (final frame, no animation) and returns its view.
func sizedView(t *testing.T, m tui.Model, w, h int) string {
	t.Helper()
	t.Setenv("ATELIER_NO_ANIMATION", "1")
	m, _ = dispatchKey(t, m, tea.WindowSizeMsg{Width: w, Height: h})
	return m.View()
}

// artInView reports whether the view shows exactly croppedArt(top, bottom):
// the cropped rows are contiguous and the view line just above / just below
// them is not the next art row (checked by position: rows 1 and 44 of the art
// are identical strings). At width 100 the art lines appear verbatim.
func artInView(view string, top, bottom int) bool {
	lines := strings.Split(tui.DragonArt, "\n")
	cropped := croppedArt(top, bottom)
	idx := strings.Index(view, cropped)
	if idx < 0 {
		return false
	}
	before := strings.Split(view[:idx], "\n")
	after := strings.Split(view[idx+len(cropped):], "\n")
	if top > 0 && len(before) >= 2 && before[len(before)-2] == lines[top-1] {
		return false
	}
	if bottom > 0 && len(after) >= 2 && after[1] == lines[len(lines)-bottom] {
		return false
	}
	return true
}

func TestWelcome_AdaptiveCrop(t *testing.T) {
	cases := []struct {
		name        string
		cta         bool
		h           int
		top, bottom int
	}{
		{"60 rows: full ring", false, 60, 0, 0},
		{"53 rows: full ring", false, 53, 0, 0},
		{"52 rows: odd crop from the bottom", false, 52, 0, 1},
		{"51 rows: one ring row each side", false, 51, 1, 1},
		{"49 rows (minimum): dragon rows only", false, 49, 2, 2},
		{"CTA 55 rows: full ring", true, 55, 0, 0},
		{"CTA 52 rows (maximized Windows Terminal): odd crop", true, 52, 1, 2},
		{"CTA 51 rows (minimum): dragon rows only", true, 51, 2, 2},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m := newTestModel(t)
			if tc.cta {
				m = setupModel(t, &recordingExecutor{}, stubRunner{})
			}
			view := sizedView(t, m, tui.DragonCols, tc.h)
			if strings.Contains(view, "Agrandá la ventana para ver el portal") {
				t.Fatalf("%dx%d: fell back to text, want the cropped art", tui.DragonCols, tc.h)
			}
			if !artInView(view, tc.top, tc.bottom) {
				t.Errorf("%dx%d: want DragonArt cropped %d top / %d bottom:\n%s", tui.DragonCols, tc.h, tc.top, tc.bottom, view)
			}
			if !strings.Contains(view, croppedArt(2, 2)) {
				t.Errorf("%dx%d: the 42 dragon rows must always be intact", tui.DragonCols, tc.h)
			}
			if got := strings.Count(view, "\n") + 1; got > tc.h {
				t.Errorf("%dx%d: view is %d rows, taller than the terminal", tui.DragonCols, tc.h, got)
			}
			for _, want := range []string{"Dragon Atelier", "presioná Enter para cruzar a tus mundos", "q: volver a tu mundo"} {
				if !strings.Contains(view, want) {
					t.Errorf("%dx%d: missing %q", tui.DragonCols, tc.h, want)
				}
			}
			if tc.cta && !strings.Contains(view, "Empezá acá - instalar todo") {
				t.Errorf("%dx%d: missing the setup call to action", tui.DragonCols, tc.h)
			}
		})
	}
}

// TestWelcome_MinimumKeepsRingSides: at the minimum height the ring's top and
// bottom caps are gone but its sides, drawn beside the dragon, stay.
func TestWelcome_MinimumKeepsRingSides(t *testing.T) {
	view := sizedView(t, newTestModel(t), tui.DragonCols, dragonOnly+chromeRows)
	art := strings.Split(tui.DragonArt, "\n")
	for _, r := range []int{2, 20, 43} { // first dragon row, ring 'o' side, last dragon row
		if !strings.Contains(view, art[r]) {
			t.Errorf("row %d (ring sides beside the dragon) missing at the minimum height", r)
		}
	}
	if strings.Contains(view, art[0]) || strings.Contains(view, art[45]) {
		t.Error("ring caps (rows 0 and 45) must be cropped at the minimum height")
	}
}

// TestWelcome_BelowMinimumFallsBack: one row under the minimum shows the text
// fallback, with and without the setup call to action.
func TestWelcome_BelowMinimumFallsBack(t *testing.T) {
	if v := sizedView(t, newTestModel(t), tui.DragonCols, dragonOnly+chromeRows-1); !strings.Contains(v, "Agrandá la ventana para ver el portal") {
		t.Errorf("%dx%d must fall back to text", tui.DragonCols, dragonOnly+chromeRows-1)
	}
	sm := setupModel(t, &recordingExecutor{}, stubRunner{})
	if v := sizedView(t, sm, tui.DragonCols, dragonOnly+chromeRowsCTA-1); !strings.Contains(v, "Agrandá la ventana para ver el portal") {
		t.Errorf("with CTA %dx%d must fall back to text", tui.DragonCols, dragonOnly+chromeRowsCTA-1)
	}
}

// TestDragonFrameFit_CropsFramesConsistently: a cropped frame is the frame
// grid with the same ring rows removed, at every step; frames stay monotonic,
// the last equals the cropped DragonArt, and the colored render matches.
func TestDragonFrameFit_CropsFramesConsistently(t *testing.T) {
	cases := []struct{ rows, top, bottom int }{
		{60, 0, 0}, {46, 0, 0}, {45, 0, 1}, {44, 1, 1}, {43, 1, 2}, {42, 2, 2}, {30, 2, 2},
	}
	for _, tc := range cases {
		prev := ""
		for s := 0; s < tui.DragonIntroSteps; s++ {
			f := tui.DragonFrameFit(s, tc.rows)
			full := strings.Split(tui.DragonFrame(s), "\n")
			if want := strings.Join(full[tc.top:len(full)-tc.bottom], "\n"); f != want {
				t.Fatalf("rows %d step %d: DragonFrameFit is not DragonFrame cropped %d/%d", tc.rows, s, tc.top, tc.bottom)
			}
			if got := stripANSI(tui.RenderDragonFrameFit(s, tc.rows)); got != f {
				t.Fatalf("rows %d step %d: colored render differs from the plain cropped frame", tc.rows, s)
			}
			if prev != "" {
				pl, fl := strings.Split(prev, "\n"), strings.Split(f, "\n")
				for r := range pl {
					for c := range pl[r] {
						if pl[r][c] != ' ' && fl[r][c] != pl[r][c] {
							t.Fatalf("rows %d frame %d hides cell (%d,%d)", tc.rows, s, r, c)
						}
					}
				}
			}
			prev = f
		}
		if prev != croppedArt(tc.top, tc.bottom) {
			t.Errorf("rows %d: final frame must equal DragonArt cropped %d/%d", tc.rows, tc.top, tc.bottom)
		}
	}
}

// TestIntro_AnimatesAtCroppedHeight: the maximized Windows Terminal of L18
// (52 rows, setup CTA shown) plays the animation and ends on the cropped art;
// growing the window re-evaluates the crop live.
func TestIntro_AnimatesAtCroppedHeight(t *testing.T) {
	t.Setenv("ATELIER_NO_ANIMATION", "")
	m, next := startIntro(t, setupModel(t, &recordingExecutor{}, stubRunner{}), tui.DragonCols, 52)
	if next == nil || !tui.IntroAnimatingForTest(m) {
		t.Fatal("animation must run at a height that fits the cropped art")
	}
	for i := 0; next != nil && i <= tui.DragonIntroSteps; i++ {
		var cmd tea.Cmd
		for _, msg := range introMsgs(next) {
			m, cmd = dispatchKey(t, m, msg)
		}
		next = cmd
	}
	if tui.IntroAnimatingForTest(m) {
		t.Fatal("animation did not finish")
	}
	if v := m.View(); !artInView(v, 1, 2) {
		t.Errorf("final frame at 100x52 with CTA: want the art cropped 1/2:\n%s", v)
	}
	m, _ = dispatchKey(t, m, tea.WindowSizeMsg{Width: tui.DragonCols, Height: 60})
	if v := m.View(); !artInView(v, 0, 0) {
		t.Error("growing to 60 rows must show the full ring")
	}
	m, _ = dispatchKey(t, m, tea.WindowSizeMsg{Width: tui.DragonCols, Height: 51})
	if v := m.View(); !artInView(v, 2, 2) {
		t.Error("shrinking to 51 rows with CTA must crop to the dragon rows")
	}
}
