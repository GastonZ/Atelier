package tui_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/gastonz/atelier/internal/tui"
)

// TestDragonArtDimensions enforces the dimensional contract for DragonArt:
// - Line count: between 20 and 50 inclusive
// - Every line: width between 60 and 100 inclusive
// - All lines same width (uniform padding)
// - All bytes < 128 (strict 7-bit ASCII)
// - No backtick characters
func TestDragonArtDimensions(t *testing.T) {
	lines := strings.Split(tui.DragonArt, "\n")

	// Line count check
	lineCount := len(lines)
	if lineCount < 20 || lineCount > 50 {
		t.Errorf("DragonArt line count = %d, want between 20 and 50 inclusive", lineCount)
	}

	// Per-line checks
	var firstWidth int
	for i, line := range lines {
		w := utf8.RuneCountInString(line)
		if i == 0 {
			firstWidth = w
		}

		// Width bounds
		if w < 60 || w > 100 {
			t.Errorf("line %d: width = %d, want between 60 and 100 inclusive", i, w)
		}

		// Uniform width
		if w != firstWidth {
			t.Errorf("line %d: width = %d, want %d (uniform width required)", i, w, firstWidth)
		}

		// 7-bit ASCII and no backtick
		for j, r := range line {
			if r >= 128 {
				t.Errorf("line %d, byte %d: rune %d >= 128 (non-ASCII)", i, j, r)
			}
			if r == '`' {
				t.Errorf("line %d, byte %d: backtick character found (forbidden in raw string literals)", i, j)
			}
		}
	}
}

// TestDragonDimensionConstants verifies that DragonRows and DragonCols
// match the actual dimensions of the DragonArt constant.
func TestDragonDimensionConstants(t *testing.T) {
	lines := strings.Split(tui.DragonArt, "\n")
	expectedRows := len(lines)
	if tui.DragonRows != expectedRows {
		t.Errorf("DragonRows = %d, want %d (actual line count)", tui.DragonRows, expectedRows)
	}

	if len(lines) == 0 {
		t.Fatal("DragonArt has no lines")
	}
	expectedCols := utf8.RuneCountInString(lines[0])
	if tui.DragonCols != expectedCols {
		t.Errorf("DragonCols = %d, want %d (width of first line)", tui.DragonCols, expectedCols)
	}
}

// --- Direction A: "El Portal del Dragon" (S3 / T5) ---------------------------

// TestDragonArtIsPortalDirection pins the approved direction A canvas
// (design/isekai-theme/direction-a.txt): 29 rows x 92 cols, the dragon's eyes
// inside the portal and the portal floor closing the bottom ring.
func TestDragonArtIsPortalDirection(t *testing.T) {
	if tui.DragonRows != 29 || tui.DragonCols != 92 {
		t.Fatalf("DragonArt = %dx%d, want 29x92 (direction A)", tui.DragonRows, tui.DragonCols)
	}
	lines := strings.Split(tui.DragonArt, "\n")
	if !strings.Contains(lines[9], "(@)_(@)") {
		t.Errorf("row 9 should hold the dragon eyes (@)_(@); got %q", lines[9])
	}
	if !strings.Contains(lines[27], `\_______________________________/`) {
		t.Errorf("row 27 should close the outer portal ring; got %q", lines[27])
	}
	if strings.ContainsAny(tui.DragonArt, "\r\t") {
		t.Error("DragonArt must not contain CR or TAB")
	}
}

// TestDragonMaskGolden pins the per-cell region mask. Review
// testdata/dragon_mask.golden side by side with the art when it changes.
// Letters: s=star r=portal ring u=rune w=swirl e=eye a=ember accent d=dragon.
func TestDragonMaskGolden(t *testing.T) {
	got := tui.DragonMask()
	path := filepath.Join(goldenDir, "dragon_mask.golden")
	if *updateGolden {
		if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
			t.Fatalf("write golden: %v", err)
		}
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read golden %s: %v (run with -update to create it)", path, err)
	}
	if got != strings.ReplaceAll(string(want), "\r\n", "\n") {
		t.Errorf("DragonMask() differs from %s:\n%s", path, got)
	}
}

// TestDragonMaskCoversArt: every glyph has exactly one region and every blank
// cell has none, so no character is ever left uncoloured or coloured twice.
func TestDragonMaskCoversArt(t *testing.T) {
	art := strings.Split(tui.DragonArt, "\n")
	mask := strings.Split(tui.DragonMask(), "\n")
	if len(mask) != len(art) {
		t.Fatalf("mask rows = %d, want %d", len(mask), len(art))
	}
	for r := range art {
		if len(mask[r]) != len(art[r]) {
			t.Fatalf("mask row %d width = %d, want %d", r, len(mask[r]), len(art[r]))
		}
		for c := 0; c < len(art[r]); c++ {
			blankArt, blankMask := art[r][c] == ' ', mask[r][c] == ' '
			if blankArt != blankMask {
				t.Errorf("cell (%d,%d) art %q mask %q: blank mismatch", r, c, art[r][c], mask[r][c])
			}
			if !blankMask && !strings.ContainsRune("sruweads", rune(mask[r][c])) {
				t.Errorf("cell (%d,%d): unknown region %q", r, c, mask[r][c])
			}
		}
	}
}

// TestDragonCellColor checks the color map of direction A on representative
// cells: dragonRed silhouette, dragonEmber eyes/fangs/nostrils/swirl, Lavender
// portal rings, runes and stars, nothing for blanks.
func TestDragonCellColor(t *testing.T) {
	const red, ember, lavender = "#8B0000", "#a83232", "#b4befe"
	art := strings.Split(tui.DragonArt, "\n")
	find := func(row int, s string) int {
		c := strings.Index(art[row], s)
		if c < 0 {
			t.Fatalf("row %d does not contain %q", row, s)
		}
		return c
	}
	cases := []struct {
		name     string
		row, col int
		want     string
	}{
		{"star top row", 0, find(0, "."), lavender},
		{"star corner", 1, 2, lavender},
		{"outer ring left", 14, 3, lavender},
		{"inner ring left", 14, 9, lavender},
		{"outer ring right (mirror of col 3 about axis 45)", 14, 87, lavender},
		{"portal floor", 27, 40, lavender},
		{"rune", 9, find(9, "x"), lavender},
		{"eye", 9, find(9, "(@)") + 1, ember},
		{"nostril", 11, find(11, "o o"), ember},
		{"fang", 13, find(13, "v V v") + 2, ember},
		{"fang tip", 14, find(14, "^"), ember},
		{"swirl", 21, find(21, "~"), ember},
		{"wing tip", 1, 15, red},
		{"wing edge", 2, 15, red},
		{"head", 7, find(7, "|_ _ _|"), red},
		{"claw", 19, find(19, "vVv"), red},
		{"blank", 10, 20, ""},
	}
	for _, tc := range cases {
		if got := tui.DragonCellColor(tc.row, tc.col); got != tc.want {
			t.Errorf("%s (%d,%d %q): color = %q, want %q", tc.name, tc.row, tc.col, art[tc.row][tc.col], got, tc.want)
		}
	}
	if got := tui.DragonCellColor(-1, 0); got != "" {
		t.Errorf("out of range cell color = %q, want empty", got)
	}
}

// TestDragonFrame_DeterministicMonotonicAndFinal covers the entrance storyboard
// contract: frames are pure, each frame reveals a superset of the previous one,
// frame 0 shows only the starfield, and the final frame is the full art.
func TestDragonFrame_DeterministicMonotonicAndFinal(t *testing.T) {
	steps := tui.DragonIntroSteps
	if steps < 6 {
		t.Fatalf("DragonIntroSteps = %d, want >= 6 (storyboard has 6 beats)", steps)
	}
	mask := strings.Split(tui.DragonMask(), "\n")
	prev := ""
	for s := 0; s < steps; s++ {
		f := tui.DragonFrame(s)
		if f != tui.DragonFrame(s) {
			t.Fatalf("DragonFrame(%d) is not deterministic", s)
		}
		if strings.Count(f, "\n")+1 != tui.DragonRows {
			t.Fatalf("DragonFrame(%d) rows = %d, want %d", s, strings.Count(f, "\n")+1, tui.DragonRows)
		}
		if s > 0 {
			pl, fl := strings.Split(prev, "\n"), strings.Split(f, "\n")
			for r := range pl {
				if len(fl[r]) != tui.DragonCols {
					t.Fatalf("DragonFrame(%d) row %d width = %d, want %d", s, r, len(fl[r]), tui.DragonCols)
				}
				for c := range pl[r] {
					if pl[r][c] != ' ' && fl[r][c] != pl[r][c] {
						t.Fatalf("frame %d hides cell (%d,%d) revealed by frame %d", s, r, c, s-1)
					}
				}
			}
			if f == prev && s < steps-1 && s != steps-2 {
				t.Errorf("frame %d reveals nothing new over frame %d", s, s-1)
			}
		}
		prev = f
	}
	// F1: only stars.
	f0 := strings.Split(tui.DragonFrame(0), "\n")
	for r := range f0 {
		for c := range f0[r] {
			if f0[r][c] != ' ' && mask[r][c] != 's' {
				t.Fatalf("frame 0 shows non-star cell (%d,%d) region %q", r, c, mask[r][c])
			}
		}
	}
	if !strings.Contains(tui.DragonFrame(0), ".") {
		t.Error("frame 0 should show the starfield")
	}
	if got := tui.DragonFrame(steps - 1); got != tui.DragonArt {
		t.Error("final frame must equal DragonArt")
	}
	if tui.DragonFrame(steps+5) != tui.DragonArt || tui.DragonFrame(-3) != tui.DragonFrame(0) {
		t.Error("out-of-range steps must clamp to the first/final frame")
	}
	// The eyes appear before the rest of the silhouette (F4 before F5).
	eyesAt, wingAt := -1, -1
	for s := 0; s < steps; s++ {
		l := strings.Split(tui.DragonFrame(s), "\n")
		if eyesAt < 0 && strings.Contains(l[9], "(@)_(@)") {
			eyesAt = s
		}
		if wingAt < 0 && l[1][15] == '_' {
			wingAt = s
		}
	}
	if !(eyesAt > 0 && wingAt > eyesAt) {
		t.Errorf("eyes revealed at step %d, wing tip at step %d; want eyes first", eyesAt, wingAt)
	}
}

// TestDragonIntroTiming keeps the entrance short: 60-90 ms ticks, <= 1.5 s total.
func TestDragonIntroTiming(t *testing.T) {
	iv := tui.DragonIntroInterval
	if iv < 60*time.Millisecond || iv > 90*time.Millisecond {
		t.Errorf("DragonIntroInterval = %v, want 60-90ms", iv)
	}
	if total := time.Duration(tui.DragonIntroSteps-1) * iv; total > 1500*time.Millisecond {
		t.Errorf("intro total = %v, want <= 1.5s", total)
	}
}
