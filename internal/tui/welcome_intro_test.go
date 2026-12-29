package tui_test

// welcome_intro_test.go — S3 / T5: direction A entrance animation on the
// welcome screen. Driven only through Init/Update/View, as Bubble Tea does.

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/gastonz/atelier/internal/tui"
)

const eyesLine = "(@)_(@)"

// introMsgs runs cmd and returns the messages it produces, flattening batches.
func introMsgs(cmd tea.Cmd) []tea.Msg {
	if cmd == nil {
		return nil
	}
	msg := cmd()
	if batch, ok := msg.(tea.BatchMsg); ok {
		var out []tea.Msg
		for _, c := range batch {
			out = append(out, introMsgs(c)...)
		}
		return out
	}
	return []tea.Msg{msg}
}

// startIntro sizes the terminal and delivers the Init messages, returning the
// model and the follow-up command (the next animation tick, if any).
func startIntro(t *testing.T, m tui.Model, w, h int) (tui.Model, tea.Cmd) {
	t.Helper()
	m, _ = dispatchKey(t, m, tea.WindowSizeMsg{Width: w, Height: h})
	var next tea.Cmd
	for _, msg := range introMsgs(m.Init()) {
		var cmd tea.Cmd
		m, cmd = dispatchKey(t, m, msg)
		if cmd != nil {
			next = cmd
		}
	}
	return m, next
}

func TestIntro_StartsOnInitAndRunsToFinalFrame(t *testing.T) {
	t.Setenv("ATELIER_NO_ANIMATION", "")
	m, next := startIntro(t, newTestModel(t), 120, 50)

	if !tui.IntroAnimatingForTest(m) || tui.IntroStepForTest(m) != 0 {
		t.Fatalf("after Init: animating=%v step=%d, want animating at step 0", tui.IntroAnimatingForTest(m), tui.IntroStepForTest(m))
	}
	view := m.View()
	if strings.Contains(view, "Dragon Atelier") || strings.Contains(view, eyesLine) {
		t.Errorf("frame 0 must show only the starfield (no tagline, no dragon):\n%s", view)
	}
	if next == nil {
		t.Fatal("animation did not schedule its next frame")
	}

	ticks := 0
	prevStep := 0
	for next != nil {
		msgs := introMsgs(next)
		next = nil
		for _, msg := range msgs {
			var cmd tea.Cmd
			m, cmd = dispatchKey(t, m, msg)
			next = cmd
		}
		ticks++
		if s := tui.IntroStepForTest(m); s < prevStep {
			t.Fatalf("step went backwards: %d -> %d", prevStep, s)
		} else {
			prevStep = s
		}
		if ticks > tui.DragonIntroSteps {
			t.Fatal("animation never stopped")
		}
	}
	if ticks != tui.DragonIntroSteps-1 {
		t.Errorf("ticks = %d, want %d", ticks, tui.DragonIntroSteps-1)
	}
	if tui.IntroAnimatingForTest(m) {
		t.Error("animation still running after the last frame")
	}
	view = m.View()
	for _, want := range []string{eyesLine, "Dragon Atelier", "Portal entre mundos para tus agentes", "presioná Enter para cruzar a tus mundos"} {
		if !strings.Contains(view, want) {
			t.Errorf("final frame missing %q", want)
		}
	}
}

func TestIntro_AnyKeySkipsToFinalFrame(t *testing.T) {
	t.Setenv("ATELIER_NO_ANIMATION", "")
	m, _ := startIntro(t, newTestModel(t), 120, 50)

	m, cmd := dispatchKey(t, m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("z")})
	if cmd != nil {
		t.Errorf("unbound key on welcome returned a command")
	}
	if tui.IntroAnimatingForTest(m) || tui.IntroStepForTest(m) != tui.DragonIntroSteps-1 {
		t.Fatalf("after key: animating=%v step=%d, want final frame", tui.IntroAnimatingForTest(m), tui.IntroStepForTest(m))
	}
	view := m.View()
	if !strings.Contains(view, eyesLine) || !strings.Contains(view, "Dragon Atelier") {
		t.Errorf("key press must show the full welcome:\n%s", view)
	}
	if m.Screen != tui.ScreenWelcome {
		t.Errorf("Screen = %v, want ScreenWelcome", m.Screen)
	}

	// A late tick from the skipped animation must not restart it.
	m2, cmd := dispatchKey(t, m, introMsgs(startCmdFor(t))[0])
	if cmd != nil || tui.IntroAnimatingForTest(m2) {
		t.Error("a stale intro frame restarted the skipped animation")
	}
}

// startCmdFor returns the Init command of a fresh animated model (used to get a
// real intro frame message without reaching into unexported types).
func startCmdFor(t *testing.T) tea.Cmd {
	t.Helper()
	cmd := newTestModel(t).Init()
	if cmd == nil {
		t.Fatal("Init returned nil with animation enabled")
	}
	return cmd
}

func TestIntro_ExistingKeysStillWorkDuringAnimation(t *testing.T) {
	t.Setenv("ATELIER_NO_ANIMATION", "")
	m, _ := startIntro(t, newTestModel(t), 120, 50)
	m, cmd := dispatchKey(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	if m.Screen != tui.ScreenProjects || cmd == nil {
		t.Errorf("Enter during animation: Screen = %v cmd nil = %v, want ScreenProjects with load cmd", m.Screen, cmd == nil)
	}
	if tui.IntroAnimatingForTest(m) {
		t.Error("animation must settle once a key is pressed")
	}

	m, _ = startIntro(t, newTestModel(t), 120, 50)
	_, cmd = dispatchKey(t, m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("q")})
	if cmd == nil {
		t.Error("q during animation must still quit")
	}
}

func TestIntro_NotRunOnSmallTerminal(t *testing.T) {
	t.Setenv("ATELIER_NO_ANIMATION", "")
	for _, size := range [][2]int{{50, 20}, {tui.DragonCols - 1, 50}, {120, tui.DragonRows + 6}} {
		m, next := startIntro(t, newTestModel(t), size[0], size[1])
		if next != nil || tui.IntroAnimatingForTest(m) {
			t.Errorf("%dx%d: animation ran on a terminal too small for the art", size[0], size[1])
		}
		if !strings.Contains(m.View(), "Agrandá la ventana para ver el portal") {
			t.Errorf("%dx%d: want the text fallback", size[0], size[1])
		}
	}
}

func TestIntro_StopsWhenTerminalShrinks(t *testing.T) {
	t.Setenv("ATELIER_NO_ANIMATION", "")
	m, next := startIntro(t, newTestModel(t), 120, 50)
	m, _ = dispatchKey(t, m, tea.WindowSizeMsg{Width: 50, Height: 20})
	if tui.IntroAnimatingForTest(m) {
		t.Error("animation kept running after the terminal shrank below the art")
	}
	for _, msg := range introMsgs(next) {
		var cmd tea.Cmd
		m, cmd = dispatchKey(t, m, msg)
		if cmd != nil {
			t.Error("pending tick rescheduled the animation on a small terminal")
		}
	}
	m, _ = dispatchKey(t, m, tea.WindowSizeMsg{Width: 120, Height: 50})
	if !strings.Contains(m.View(), eyesLine) {
		t.Error("growing back must show the final frame")
	}
}

func TestIntro_OptOutEnvShowsFinalFrame(t *testing.T) {
	for _, v := range []string{"1", "true"} {
		t.Run(v, func(t *testing.T) {
			t.Setenv("ATELIER_NO_ANIMATION", v)
			m, next := startIntro(t, newTestModel(t), 120, 50)
			if next != nil || tui.IntroAnimatingForTest(m) {
				t.Errorf("ATELIER_NO_ANIMATION=%s: animation ran", v)
			}
			if m.Init() != nil {
				t.Errorf("ATELIER_NO_ANIMATION=%s: Init scheduled work with no ambient providers", v)
			}
			view := m.View()
			if !strings.Contains(view, eyesLine) || !strings.Contains(view, "Dragon Atelier") {
				t.Errorf("ATELIER_NO_ANIMATION=%s: want the final frame immediately", v)
			}
		})
	}
	t.Run("0 keeps animation", func(t *testing.T) {
		t.Setenv("ATELIER_NO_ANIMATION", "0")
		if _, next := startIntro(t, newTestModel(t), 120, 50); next == nil {
			t.Error("ATELIER_NO_ANIMATION=0 must not disable the animation")
		}
	})
}

// TestWelcome_FallbackThresholds pins the size gate derived from the art:
// full welcome needs DragonCols columns and DragonRows+7 rows (+2 more when
// the setup call to action is shown); one less in either axis falls back.
func TestWelcome_FallbackThresholds(t *testing.T) {
	full := func(m tui.Model, w, h int) bool {
		m, _ = dispatchKey(t, m, tea.WindowSizeMsg{Width: w, Height: h})
		return strings.Contains(m.View(), eyesLine)
	}
	w, h := tui.DragonCols, tui.DragonRows+7
	if !full(newTestModel(t), w, h) {
		t.Errorf("%dx%d should show the full welcome", w, h)
	}
	if full(newTestModel(t), w-1, h) || full(newTestModel(t), w, h-1) {
		t.Errorf("one cell under %dx%d should fall back to text", w, h)
	}
	// A common 120x40 terminal now gets the portal.
	if !full(newTestModel(t), 120, 40) {
		t.Error("120x40 should show the full welcome with direction A")
	}
	// With the setup call to action the block is two rows taller.
	sm := setupModel(t, &recordingExecutor{}, stubRunner{})
	if !full(sm, w, h+2) || full(sm, w, h+1) {
		t.Errorf("with setup CTA the threshold should be %dx%d", w, h+2)
	}
}
