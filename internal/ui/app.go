// Package ui implements the interactive, less-style terminal front end: a text
// reading view and a browsh-style colour-block graphics view of each page,
// with paging, scrolling, zoom/pan, search and a help overlay.
package ui

import (
	"image/color"
	"strconv"
	"strings"

	"github.com/gdamore/tcell/v2"

	"github.com/tanevanwifferen/pdfviewer/internal/document"
	"github.com/tanevanwifferen/pdfviewer/internal/render"
)

type mode int

const (
	modeText mode = iota
	modeGraphics
)

func (m mode) String() string {
	if m == modeGraphics {
		return "GRAPHICS"
	}
	return "TEXT"
}

type promptKind int

const (
	promptNone promptKind = iota
	promptSearch
	promptGoto
)

const (
	zoomMin  = 0.25
	zoomMax  = 8.0
	zoomStep = 1.25
)

// App holds all viewer state and owns the tcell screen for its lifetime.
type App struct {
	doc    *document.Document
	screen tcell.Screen

	page int
	mode mode

	// Text view: wrapped lines cached per (page, width).
	scroll    int
	lines     []string
	lineWidth int
	linePage  int
	linesOK   bool

	// Graphics view: colour-block grid cached per (page, cols, rows, zoom).
	zoom      float64
	panX      int
	panY      int
	grid      render.Grid
	gridOK    bool
	gridPage  int
	gridCols  int
	gridRows  int
	gridZoom  float64
	renderErr error

	// Search.
	query      string
	matchPages []int
	matchIdx   int

	// Active text prompt (search "/" or goto ":").
	prompt    promptKind
	promptBuf string

	showHelp bool
	message  string
	quit     bool

	stDefault   tcell.Style
	stStatus    tcell.Style
	stStatusKey tcell.Style
	stHighlight tcell.Style
	stHelp      tcell.Style
	stHelpKey   tcell.Style
	stError     tcell.Style
	stHint      tcell.Style
}

// New builds an App for doc, starting on startPage (zero-based, clamped) in the
// given mode. graphics selects the colour-block view as the initial mode.
func New(doc *document.Document, screen tcell.Screen, startPage int, graphics bool) *App {
	a := &App{
		doc:    doc,
		screen: screen,
		zoom:   1.0,
	}
	if startPage < 0 {
		startPage = 0
	}
	if startPage >= doc.NumPages() {
		startPage = doc.NumPages() - 1
	}
	a.page = startPage
	if graphics {
		a.mode = modeGraphics
	}
	a.initStyles()
	return a
}

func (a *App) initStyles() {
	a.stDefault = tcell.StyleDefault
	a.stStatus = tcell.StyleDefault.
		Background(tcell.NewRGBColor(40, 44, 52)).
		Foreground(tcell.NewRGBColor(220, 223, 228))
	a.stStatusKey = a.stStatus.Foreground(tcell.NewRGBColor(130, 200, 255)).Bold(true)
	a.stHighlight = tcell.StyleDefault.
		Background(tcell.NewRGBColor(255, 214, 102)).
		Foreground(tcell.ColorBlack).Bold(true)
	a.stHelp = tcell.StyleDefault.
		Background(tcell.NewRGBColor(30, 30, 40)).
		Foreground(tcell.NewRGBColor(230, 230, 230))
	a.stHelpKey = a.stHelp.Foreground(tcell.NewRGBColor(130, 200, 255)).Bold(true)
	a.stError = tcell.StyleDefault.Foreground(tcell.NewRGBColor(255, 120, 120)).Bold(true)
	a.stHint = tcell.StyleDefault.Foreground(tcell.NewRGBColor(120, 120, 130))
}

// Run draws the first frame and then processes input until the user quits.
func (a *App) Run() {
	a.draw()
	for !a.quit {
		ev := a.screen.PollEvent()
		if ev == nil {
			return // screen finalized
		}
		switch ev := ev.(type) {
		case *tcell.EventResize:
			a.invalidate()
			a.screen.Sync()
		case *tcell.EventKey:
			a.handleKey(ev)
		}
		a.draw()
	}
}

// invalidate drops cached layout so the next draw recomputes for the current
// terminal size (called on resize).
func (a *App) invalidate() {
	a.linesOK = false
	a.gridOK = false
}

// --- geometry ---------------------------------------------------------------

// contentSize returns the columns and rows available for page content, with the
// last row reserved for the status bar.
func (a *App) contentSize() (cols, rows int) {
	w, h := a.screen.Size()
	rows = h - 1
	if rows < 0 {
		rows = 0
	}
	return w, rows
}

// textWidth is the wrap width for the text view, leaving a one-column gutter on
// each side.
func (a *App) textWidth() int {
	cols, _ := a.contentSize()
	if cols < 3 {
		return 1
	}
	return cols - 2
}

// --- caches -----------------------------------------------------------------

func (a *App) ensureText() {
	w := a.textWidth()
	if a.linesOK && a.linePage == a.page && a.lineWidth == w {
		return
	}
	text, err := a.doc.Text(a.page)
	if err != nil {
		a.lines = []string{"error: " + err.Error()}
	} else {
		a.lines = render.WrapText(text, w)
	}
	a.linePage = a.page
	a.lineWidth = w
	a.linesOK = true
	a.clampScroll()
}

func (a *App) ensureGrid() {
	cols, rows := a.contentSize()
	if a.gridOK && a.gridPage == a.page && a.gridCols == cols &&
		a.gridRows == rows && a.gridZoom == a.zoom {
		return
	}
	a.renderErr = nil
	pw, ph, err := a.doc.PointSize(a.page)
	if err != nil || pw <= 0 || ph <= 0 {
		a.renderErr = err
		a.gridOK = false
		return
	}
	fitScale := min(float64(cols)/pw, float64(rows*2)/ph)
	if fitScale <= 0 {
		fitScale = 1
	}
	dpi := 72 * fitScale * a.zoom
	img, err := a.doc.RenderImage(a.page, dpi)
	if err != nil {
		a.renderErr = err
		a.gridOK = false
		return
	}
	a.grid = render.ImageToBlocks(img)
	a.gridOK = true
	a.gridPage = a.page
	a.gridCols = cols
	a.gridRows = rows
	a.gridZoom = a.zoom
	a.clampPan()
}

func (a *App) clampScroll() {
	_, rows := a.contentSize()
	maxScroll := max(0, len(a.lines)-rows)
	a.scroll = clamp(a.scroll, 0, maxScroll)
}

func (a *App) clampPan() {
	cols, rows := a.contentSize()
	a.panX = clamp(a.panX, 0, max(0, a.grid.Cols-cols))
	a.panY = clamp(a.panY, 0, max(0, a.grid.Rows-rows))
}

// --- navigation -------------------------------------------------------------

func (a *App) gotoPage(p int, atBottom bool) {
	p = clamp(p, 0, a.doc.NumPages()-1)
	if p == a.page && a.linesOK {
		// Still honour atBottom for same-page jumps (used by backward paging
		// only across pages, so this branch rarely fires).
	}
	a.page = p
	a.linesOK = false
	a.gridOK = false
	a.panX, a.panY = 0, 0
	a.scroll = 0
	a.message = ""

	if atBottom {
		_, rows := a.contentSize()
		if a.mode == modeText {
			a.ensureText()
			a.scroll = max(0, len(a.lines)-rows)
		} else {
			a.ensureGrid()
			a.panY = max(0, a.grid.Rows-rows)
		}
	}
}

func (a *App) scrollLines(d int) {
	if a.mode == modeText {
		a.ensureText()
		a.scroll += d
		a.clampScroll()
	} else {
		a.ensureGrid()
		a.panY += d
		a.clampPan()
	}
}

func (a *App) panHoriz(d int) {
	if a.mode != modeGraphics {
		return
	}
	a.ensureGrid()
	a.panX += d
	a.clampPan()
}

// forward advances by a screenful, rolling onto the next page when the bottom
// of the current page is reached (classic less behaviour).
func (a *App) forward() {
	_, rows := a.contentSize()
	step := max(1, rows-1)
	if a.mode == modeText {
		a.ensureText()
		if a.scroll < max(0, len(a.lines)-rows) {
			a.scrollLines(step)
		} else {
			a.advancePage()
		}
	} else {
		a.ensureGrid()
		if a.panY < max(0, a.grid.Rows-rows) {
			a.scrollLines(step)
		} else {
			a.advancePage()
		}
	}
}

func (a *App) backward() {
	_, rows := a.contentSize()
	step := max(1, rows-1)
	if (a.mode == modeText && a.scroll > 0) || (a.mode == modeGraphics && a.panY > 0) {
		a.scrollLines(-step)
		return
	}
	if a.page > 0 {
		a.gotoPage(a.page-1, true)
	} else {
		a.message = "(start of document)"
	}
}

func (a *App) advancePage() {
	if a.page < a.doc.NumPages()-1 {
		a.gotoPage(a.page+1, false)
	} else {
		a.message = "(end of document)"
	}
}

func (a *App) setZoom(z float64) {
	z = clampF(z, zoomMin, zoomMax)
	if z == a.zoom {
		return
	}
	a.zoom = z
	a.gridOK = false
	a.message = "zoom " + strconv.Itoa(int(z*100+0.5)) + "%"
}

// --- search -----------------------------------------------------------------

func (a *App) runSearch(q string) {
	a.query = q
	a.matchPages = nil
	a.matchIdx = 0
	if strings.TrimSpace(q) == "" {
		a.query = ""
		a.message = ""
		return
	}
	needle := strings.ToLower(q)
	for p := 0; p < a.doc.NumPages(); p++ {
		text, err := a.doc.Text(p)
		if err != nil {
			continue
		}
		if strings.Contains(strings.ToLower(text), needle) {
			a.matchPages = append(a.matchPages, p)
		}
	}
	if len(a.matchPages) == 0 {
		a.message = "pattern not found: " + q
		return
	}
	// Jump to the first match at or after the current page.
	a.matchIdx = 0
	for i, p := range a.matchPages {
		if p >= a.page {
			a.matchIdx = i
			break
		}
	}
	a.jumpToMatch()
}

func (a *App) jumpToMatch() {
	if len(a.matchPages) == 0 {
		return
	}
	page := a.matchPages[a.matchIdx]
	a.mode = modeText
	a.gotoPage(page, false)
	a.ensureText()
	// Scroll so the first matching line is visible near the top.
	needle := strings.ToLower(a.query)
	for i, line := range a.lines {
		if strings.Contains(strings.ToLower(line), needle) {
			a.scroll = i
			a.clampScroll()
			break
		}
	}
	a.message = "match " + strconv.Itoa(a.matchIdx+1) + "/" + strconv.Itoa(len(a.matchPages))
}

func (a *App) nextMatch(dir int) {
	if len(a.matchPages) == 0 {
		a.message = "no active search"
		return
	}
	a.matchIdx = (a.matchIdx + dir + len(a.matchPages)) % len(a.matchPages)
	a.jumpToMatch()
}

// --- input ------------------------------------------------------------------

// isEnter reports whether ev is an Enter/Return keypress. Most terminals make
// tcell emit KeyEnter, but some pty/line-discipline setups deliver a raw CR or
// LF rune instead, so we accept both.
func isEnter(ev *tcell.EventKey) bool {
	if ev.Key() == tcell.KeyEnter {
		return true
	}
	return ev.Key() == tcell.KeyRune && (ev.Rune() == '\r' || ev.Rune() == '\n')
}

func (a *App) handleKey(ev *tcell.EventKey) {
	if a.prompt != promptNone {
		a.handlePromptKey(ev)
		return
	}
	if a.showHelp {
		// Any key dismisses help; let q still quit.
		a.showHelp = false
		if ev.Key() == tcell.KeyRune && (ev.Rune() == 'q') {
			a.quit = true
		}
		if ev.Key() == tcell.KeyCtrlC {
			a.quit = true
		}
		return
	}

	a.message = ""

	if isEnter(ev) {
		a.forward()
		return
	}

	switch ev.Key() {
	case tcell.KeyCtrlC:
		a.quit = true
	case tcell.KeyEscape:
		a.query = ""
		a.matchPages = nil
	case tcell.KeyUp:
		a.scrollLines(-1)
	case tcell.KeyDown:
		a.scrollLines(1)
	case tcell.KeyLeft:
		a.gotoPage(a.page-1, false)
	case tcell.KeyRight:
		a.gotoPage(a.page+1, false)
	case tcell.KeyPgUp, tcell.KeyCtrlB:
		a.backward()
	case tcell.KeyPgDn, tcell.KeyCtrlF:
		a.forward()
	case tcell.KeyHome:
		a.toTop()
	case tcell.KeyEnd:
		a.toBottom()
	case tcell.KeyRune:
		a.handleRune(ev.Rune())
	}
}

func (a *App) handleRune(r rune) {
	switch r {
	case 'q':
		a.quit = true
	case '?':
		a.showHelp = true
	case 't':
		a.mode = modeText
	case 'g':
		a.mode = modeGraphics
	case 'j':
		a.scrollLines(1)
	case 'k':
		a.scrollLines(-1)
	case 'h':
		a.panHoriz(-2)
	case 'l':
		a.panHoriz(2)
	case ' ', 'f':
		a.forward()
	case 'b':
		a.backward()
	case ',', '<', 'p':
		a.gotoPage(a.page-1, false)
	case '.', '>':
		a.gotoPage(a.page+1, false)
	case 'G':
		a.gotoPage(a.doc.NumPages()-1, false)
	case '+', '=':
		a.setZoom(a.zoom * zoomStep)
	case '-', '_':
		a.setZoom(a.zoom / zoomStep)
	case '0':
		a.setZoom(1.0)
	case '/':
		a.prompt = promptSearch
		a.promptBuf = ""
	case ':':
		a.prompt = promptGoto
		a.promptBuf = ""
	case 'n':
		a.nextMatch(1)
	case 'N':
		a.nextMatch(-1)
	}
}

func (a *App) toTop() {
	if a.mode == modeText {
		a.scroll = 0
	} else {
		a.panY = 0
	}
}

func (a *App) toBottom() {
	_, rows := a.contentSize()
	if a.mode == modeText {
		a.ensureText()
		a.scroll = max(0, len(a.lines)-rows)
	} else {
		a.ensureGrid()
		a.panY = max(0, a.grid.Rows-rows)
	}
}

func (a *App) handlePromptKey(ev *tcell.EventKey) {
	if isEnter(ev) {
		buf := strings.TrimSpace(a.promptBuf)
		kind := a.prompt
		a.prompt = promptNone
		switch kind {
		case promptSearch:
			a.runSearch(buf)
		case promptGoto:
			if n, err := strconv.Atoi(buf); err == nil {
				a.gotoPage(n-1, false)
				a.message = ""
			} else if buf != "" {
				a.message = "not a page number: " + buf
			}
		}
		return
	}
	switch ev.Key() {
	case tcell.KeyEscape, tcell.KeyCtrlC:
		a.prompt = promptNone
		a.promptBuf = ""
	case tcell.KeyBackspace, tcell.KeyBackspace2:
		if a.promptBuf != "" {
			r := []rune(a.promptBuf)
			a.promptBuf = string(r[:len(r)-1])
		}
	case tcell.KeyRune:
		r := ev.Rune()
		if a.prompt == promptGoto && (r < '0' || r > '9') {
			return // page prompt accepts digits only
		}
		if r >= ' ' {
			a.promptBuf += string(r)
		}
	}
}

// --- small helpers ----------------------------------------------------------

func tColor(c color.RGBA) tcell.Color {
	return tcell.NewRGBColor(int32(c.R), int32(c.G), int32(c.B))
}

func clamp(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func clampF(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
