package tui_test

import (
	"math"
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

// --- Original dragon inside the portal ring (S3 / T5, L16 + L17) -------------

const (
	colorDragonRed = "#8B0000"
	colorLavender  = "#b4befe"
	// Portal ellipse centre (row, col) and semi-axes of the 46x100 canvas.
	portalRowC, portalColC = 22.5, 49.5
)

// originalDragonLines loads testdata/original_dragon.txt, a byte copy of
// design/isekai-theme/original-dragon.txt (the user's 42x100 dragon).
func originalDragonLines(t *testing.T) []string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(goldenDir, "original_dragon.txt"))
	if err != nil {
		t.Fatalf("read original dragon: %v", err)
	}
	s := strings.TrimRight(strings.ReplaceAll(string(raw), "\r\n", "\n"), "\n")
	lines := strings.Split(s, "\n")
	if len(lines) != 42 {
		t.Fatalf("original dragon rows = %d, want 42", len(lines))
	}
	return lines
}

// originalAt is the original dragon glyph shown at a cell of the 46-row
// canvas (the dragon is offset by 2 blank rows), or ' '.
func originalAt(orig []string, row, col int) byte {
	if row < 2 || row-2 >= len(orig) || col >= len(orig[row-2]) {
		return ' '
	}
	return orig[row-2][col]
}

// TestDragonArtIsOriginalDragonInPortal pins the approved art (L17): the
// original dragon, unchanged, padded with 2 blank rows above and below, and
// the portal ring + sparkles drawn only in cells the dragon leaves blank.
// Every original dragon glyph is in place and is the only dragonRed cell.
func TestDragonArtIsOriginalDragonInPortal(t *testing.T) {
	if tui.DragonRows != 46 || tui.DragonCols != 100 {
		t.Fatalf("DragonArt = %dx%d, want 46x100", tui.DragonRows, tui.DragonCols)
	}
	if strings.ContainsAny(tui.DragonArt, "\r\t") {
		t.Error("DragonArt must not contain CR or TAB")
	}
	orig := originalDragonLines(t)
	art := strings.Split(tui.DragonArt, "\n")
	ring := 0
	for r := range art {
		for c := 0; c < len(art[r]); c++ {
			o, got, color := originalAt(orig, r, c), art[r][c], tui.DragonCellColor(r, c)
			switch {
			case o != ' ':
				if got != o {
					t.Fatalf("cell (%d,%d) = %q, want original dragon glyph %q", r, c, got, o)
				}
				if color != colorDragonRed {
					t.Errorf("dragon cell (%d,%d) %q color = %q, want %s", r, c, got, color, colorDragonRed)
				}
			case got == ' ':
				if color != "" {
					t.Errorf("blank cell (%d,%d) color = %q, want none", r, c, color)
				}
			default:
				ring++
				if color != colorLavender {
					t.Errorf("portal cell (%d,%d) %q color = %q, want %s", r, c, got, color, colorLavender)
				}
			}
		}
	}
	if ring == 0 {
		t.Error("no portal ring cells found around the dragon")
	}
	for _, r := range []int{0, 1, 44, 45} {
		if strings.TrimSpace(art[r]) == "" {
			t.Errorf("padding row %d should carry the portal ring", r)
		}
	}
}

// TestDragonMaskGolden pins the per-cell region mask. Review
// testdata/dragon_mask.golden side by side with the art when it changes.
// Letters: d=dragon (original art) r=portal ring s=sparkle.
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
			if !blankMask && !strings.ContainsRune("drs", rune(mask[r][c])) {
				t.Errorf("cell (%d,%d): unknown region %q", r, c, mask[r][c])
			}
			if mask[r][c] == 's' && art[r][c] != '.' {
				t.Errorf("cell (%d,%d) %q marked as sparkle; only '.' outside the dragon is", r, c, art[r][c])
			}
		}
	}
}

// TestDragonCellColor checks representative cells: dragonRed dragon, Lavender
// ring and sparkles, nothing for blanks or out-of-range cells.
func TestDragonCellColor(t *testing.T) {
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
		{"ring top rune", 0, find(0, "ooooooo"), colorLavender},
		{"ring left", 18, find(18, "|"), colorLavender},
		{"ring bottom", 45, find(45, "----"), colorLavender},
		{"sparkle", 2, find(2, "."), colorLavender},
		{"dragon head", 16, find(16, "@"), colorDragonRed},
		{"dragon ':' next to ring (row 3 col 69)", 3, 69, colorDragonRed},
		{"dragon tail", 26, find(26, "@@@@@@@@@@@@@@+:"), colorDragonRed},
		{"blank", 10, 20, ""},
	}
	for _, tc := range cases {
		if got := tui.DragonCellColor(tc.row, tc.col); got != tc.want {
			t.Errorf("%s (%d,%d %q): color = %q, want %q", tc.name, tc.row, tc.col, art[tc.row][tc.col], got, tc.want)
		}
	}
	for _, rc := range [][2]int{{-1, 0}, {0, -1}, {tui.DragonRows, 0}, {0, tui.DragonCols}} {
		if got := tui.DragonCellColor(rc[0], rc[1]); got != "" {
			t.Errorf("out of range cell %v color = %q, want empty", rc, got)
		}
	}
}

// portalAngle is the clockwise angle of a cell around the portal centre, 0 at
// the top, measured on the ellipse-normalised canvas.
func portalAngle(row, col int) float64 {
	dx := (float64(col) - portalColC) / portalColC
	dy := (float64(row) - portalRowC) / portalRowC
	a := math.Atan2(dx, -dy)
	if a < 0 {
		a += 2 * math.Pi
	}
	return a
}

// portalDistance is the ellipse-normalised distance from the portal centre.
func portalDistance(row, col int) float64 {
	return math.Hypot((float64(col)-portalColC)/portalColC, (float64(row)-portalRowC)/portalRowC)
}

// TestDragonFrame_DeterministicMonotonicAndFinal covers the storyboard:
// frame 0 is blank; the ring traces clockwise from the top around the portal
// centre within the first 6 frames; sparkles appear once the ring is whole;
// the dragon is revealed from the portal centre outward after the sparkles;
// frames only ever grow and the final frame is exactly DragonArt.
func TestDragonFrame_DeterministicMonotonicAndFinal(t *testing.T) {
	steps := tui.DragonIntroSteps
	mask := strings.Split(tui.DragonMask(), "\n")
	type phase struct{ first, full int }
	phases := map[byte]*phase{'r': {-1, -1}, 's': {-1, -1}, 'd': {-1, -1}}
	prev := ""
	for s := 0; s < steps; s++ {
		f := tui.DragonFrame(s)
		if f != tui.DragonFrame(s) {
			t.Fatalf("DragonFrame(%d) is not deterministic", s)
		}
		fl := strings.Split(f, "\n")
		if len(fl) != tui.DragonRows {
			t.Fatalf("DragonFrame(%d) rows = %d, want %d", s, len(fl), tui.DragonRows)
		}
		art := strings.Split(tui.DragonArt, "\n")
		shown := map[byte]int{}
		total := map[byte]int{}
		maxAngle, minHiddenAngle := -1.0, 99.0
		maxDist, minHiddenDist := -1.0, 99.0
		for r := range fl {
			if len(fl[r]) != tui.DragonCols {
				t.Fatalf("DragonFrame(%d) row %d width = %d, want %d", s, r, len(fl[r]), tui.DragonCols)
			}
			for c := range fl[r] {
				reg := mask[r][c]
				if reg == ' ' {
					continue
				}
				total[reg]++
				vis := fl[r][c] != ' '
				if vis && fl[r][c] != art[r][c] {
					t.Fatalf("frame %d cell (%d,%d) = %q, want %q", s, r, c, fl[r][c], art[r][c])
				}
				if vis {
					shown[reg]++
				}
				switch {
				case reg == 'r' && vis:
					maxAngle = math.Max(maxAngle, portalAngle(r, c))
				case reg == 'r':
					minHiddenAngle = math.Min(minHiddenAngle, portalAngle(r, c))
				case reg == 'd' && vis:
					maxDist = math.Max(maxDist, portalDistance(r, c))
				case reg == 'd':
					minHiddenDist = math.Min(minHiddenDist, portalDistance(r, c))
				}
			}
		}
		if maxAngle >= minHiddenAngle {
			t.Errorf("frame %d: ring not traced clockwise from the top (visible up to %.3f rad, hidden from %.3f)", s, maxAngle, minHiddenAngle)
		}
		if maxDist >= minHiddenDist {
			t.Errorf("frame %d: dragon not revealed from the portal centre outward (visible up to %.3f, hidden from %.3f)", s, maxDist, minHiddenDist)
		}
		for reg, p := range phases {
			if p.first < 0 && shown[reg] > 0 {
				p.first = s
			}
			if p.full < 0 && shown[reg] == total[reg] {
				p.full = s
			}
		}
		if s > 0 {
			pl := strings.Split(prev, "\n")
			for r := range pl {
				for c := range pl[r] {
					if pl[r][c] != ' ' && fl[r][c] != pl[r][c] {
						t.Fatalf("frame %d hides cell (%d,%d) revealed by frame %d", s, r, c, s-1)
					}
				}
			}
			if f == prev {
				t.Errorf("frame %d reveals nothing new over frame %d", s, s-1)
			}
		}
		prev = f
	}
	if strings.TrimSpace(tui.DragonFrame(0)) != "" {
		t.Error("frame 0 must be blank")
	}
	ring, spark, dragon := phases['r'], phases['s'], phases['d']
	if ring.first != 1 || ring.full > 6 {
		t.Errorf("ring traced over steps %d..%d, want it to start at 1 and close by 6", ring.first, ring.full)
	}
	if spark.first <= ring.full {
		t.Errorf("sparkles appear at step %d, want after the ring closes at %d", spark.first, ring.full)
	}
	if dragon.first <= spark.full {
		t.Errorf("dragon appears at step %d, want after all sparkles (step %d)", dragon.first, spark.full)
	}
	if got := tui.DragonFrame(steps - 1); got != tui.DragonArt {
		t.Error("final frame must equal DragonArt")
	}
	if tui.DragonFrame(steps+5) != tui.DragonArt || tui.DragonFrame(-3) != tui.DragonFrame(0) {
		t.Error("out-of-range steps must clamp to the first/final frame")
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
