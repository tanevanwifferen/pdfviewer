package ui

import (
	"testing"

	"github.com/gdamore/tcell/v2"

	"github.com/tanevanwifferen/pdfviewer/internal/document"
)

const samplePath = "../../testdata/sample.pdf"

func newTestApp(t *testing.T, w, h int) *App {
	t.Helper()
	doc, err := document.Open(samplePath)
	if err != nil {
		t.Fatalf("open doc: %v", err)
	}
	t.Cleanup(func() { doc.Close() })

	sim := tcell.NewSimulationScreen("")
	if err := sim.Init(); err != nil {
		t.Fatalf("sim init: %v", err)
	}
	t.Cleanup(sim.Fini)
	sim.SetSize(w, h)

	a := New(doc, sim, 0, false)
	a.draw()
	return a
}

func runeKey(r rune) *tcell.EventKey  { return tcell.NewEventKey(tcell.KeyRune, r, tcell.ModNone) }
func key(k tcell.Key) *tcell.EventKey { return tcell.NewEventKey(k, 0, tcell.ModNone) }

func (a *App) press(ev *tcell.EventKey) {
	a.handleKey(ev)
	a.draw()
}

func screenHasRune(a *App, target rune) bool {
	sim := a.screen.(tcell.SimulationScreen)
	cells, _, _ := sim.GetContents()
	for _, c := range cells {
		for _, r := range c.Runes {
			if r == target {
				return true
			}
		}
	}
	return false
}

func TestModeToggleRendersBlocks(t *testing.T) {
	a := newTestApp(t, 80, 24)
	if a.mode != modeText {
		t.Fatal("should start in text mode")
	}
	a.press(runeKey('g'))
	if a.mode != modeGraphics {
		t.Fatal("g should switch to graphics mode")
	}
	if !screenHasRune(a, upperHalfBlock) {
		t.Fatal("graphics view should draw half-block glyphs")
	}
	a.press(runeKey('t'))
	if a.mode != modeText {
		t.Fatal("t should switch back to text mode")
	}
}

func TestPageNavigation(t *testing.T) {
	a := newTestApp(t, 80, 24)
	last := a.doc.NumPages() - 1

	a.press(runeKey('.'))
	if a.page != 1 {
		t.Fatalf("'.' page = %d, want 1", a.page)
	}
	a.press(runeKey(','))
	if a.page != 0 {
		t.Fatalf("',' page = %d, want 0", a.page)
	}
	a.press(key(tcell.KeyRight))
	if a.page != 1 {
		t.Fatalf("Right page = %d, want 1", a.page)
	}
	a.press(runeKey('G'))
	if a.page != last {
		t.Fatalf("G page = %d, want %d", a.page, last)
	}
	// Going past the end is a no-op, not an error.
	a.press(runeKey('.'))
	if a.page != last {
		t.Fatalf("past-end page = %d, want %d", a.page, last)
	}
}

func TestScrollWithinPage(t *testing.T) {
	// Small screen so a content page certainly overflows.
	a := newTestApp(t, 40, 8)
	a.press(runeKey('.')) // page 2 (license text)
	a.press(runeKey('.'))
	before := a.scroll
	a.press(runeKey('j'))
	if a.scroll <= before {
		t.Fatalf("j did not scroll down (%d -> %d)", before, a.scroll)
	}
	a.press(runeKey('k'))
	if a.scroll != before {
		t.Fatalf("k did not scroll back (%d, want %d)", a.scroll, before)
	}
	// Home/End.
	a.press(key(tcell.KeyEnd))
	if a.scroll == 0 {
		t.Fatal("End should move off the top")
	}
	a.press(key(tcell.KeyHome))
	if a.scroll != 0 {
		t.Fatalf("Home should return to top, got %d", a.scroll)
	}
}

func TestGotoPagePrompt(t *testing.T) {
	a := newTestApp(t, 80, 24)
	a.press(runeKey(':'))
	if a.prompt != promptGoto {
		t.Fatal("':' should open goto prompt")
	}
	a.press(runeKey('5'))
	a.press(runeKey('a')) // non-digit ignored in goto prompt
	if a.promptBuf != "5" {
		t.Fatalf("goto buffer = %q, want \"5\"", a.promptBuf)
	}
	a.press(key(tcell.KeyEnter))
	if a.page != 4 {
		t.Fatalf("goto 5 -> page index %d, want 4", a.page)
	}
	if a.prompt != promptNone {
		t.Fatal("prompt should close after Enter")
	}
}

func TestSearch(t *testing.T) {
	a := newTestApp(t, 80, 24)
	a.press(runeKey('/'))
	for _, r := range "license" {
		a.press(runeKey(r))
	}
	a.press(key(tcell.KeyEnter))
	if a.query != "license" {
		t.Fatalf("query = %q", a.query)
	}
	if len(a.matchPages) == 0 {
		t.Fatal("expected at least one matching page for 'license'")
	}
	if a.mode != modeText {
		t.Fatal("search should land in text mode")
	}
	// Cycling matches should not panic and should stay in range.
	startPage := a.page
	a.press(runeKey('n'))
	if a.page < 0 || a.page >= a.doc.NumPages() {
		t.Fatalf("after n, page out of range: %d", a.page)
	}
	_ = startPage
	// Esc clears the highlight.
	a.press(key(tcell.KeyEscape))
	if a.query != "" {
		t.Fatal("Esc should clear the search query")
	}
}

func TestForwardRollsToNextPage(t *testing.T) {
	a := newTestApp(t, 80, 24)
	// Jump to bottom of page 0, then a forward should advance the page.
	a.press(key(tcell.KeyEnd))
	a.press(runeKey('f'))
	if a.page == 0 && a.scroll == 0 {
		t.Fatal("forward at page bottom should advance the page")
	}
}

func TestZoomChangesState(t *testing.T) {
	a := newTestApp(t, 80, 24)
	a.press(runeKey('g'))
	z0 := a.zoom
	a.press(runeKey('+'))
	if a.zoom <= z0 {
		t.Fatalf("+ should zoom in (%v -> %v)", z0, a.zoom)
	}
	a.press(runeKey('0'))
	if a.zoom != 1.0 {
		t.Fatalf("0 should reset zoom, got %v", a.zoom)
	}
}

func TestQuitAndHelp(t *testing.T) {
	a := newTestApp(t, 80, 24)
	a.press(runeKey('?'))
	if !a.showHelp {
		t.Fatal("? should open help")
	}
	a.press(runeKey('x')) // any key dismisses help
	if a.showHelp {
		t.Fatal("a key should dismiss help")
	}
	a.press(runeKey('q'))
	if !a.quit {
		t.Fatal("q should quit")
	}
}

func TestTextQuality(t *testing.T) {
	cases := []struct {
		name  string
		lines []string
		want  textKind
	}{
		{"normal", []string{"The Grand Grimoire", "Chapter I"}, textOK},
		{"empty", []string{"", "   ", "\t"}, textEmpty},
		{"all replacement", []string{"���", "� �"}, textGarbled},
		{"mostly replacement", []string{"��a�", "����"}, textGarbled},
		{"few replacement among text", []string{"hello wor�d", "this is fine"}, textOK},
	}
	for _, c := range cases {
		if got := textQuality(c.lines); got != c.want {
			t.Errorf("%s: textQuality = %v, want %v", c.name, got, c.want)
		}
	}
}

func TestTinyTerminalDoesNotPanic(t *testing.T) {
	a := newTestApp(t, 1, 1)
	a.press(runeKey('g'))
	a.press(runeKey('t'))
	a.press(runeKey('j'))
	a.press(key(tcell.KeyEnd))
	// Reaching here without panicking is the assertion.
}
