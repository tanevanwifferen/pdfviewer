package ui

import (
	"fmt"
	"strings"
	"unicode"

	"github.com/gdamore/tcell/v2"

	"github.com/tanevanwifferen/pdfviewer/internal/render"
)

// upperHalfBlock is the glyph that lets each cell show two stacked pixels.
const upperHalfBlock = '▀'

func (a *App) draw() {
	a.screen.Clear()
	cols, rows := a.contentSize()
	if cols > 0 && rows > 0 {
		if a.mode == modeText {
			a.drawText(cols, rows)
		} else {
			a.drawGraphics(cols, rows)
		}
	}
	a.drawStatus()
	if a.prompt != promptNone {
		a.drawPrompt()
	} else {
		a.screen.HideCursor()
	}
	if a.showHelp {
		a.drawHelp()
	}
	a.screen.Show()
}

func (a *App) drawText(cols, rows int) {
	a.ensureText()

	switch textQuality(a.lines) {
	case textEmpty:
		msg := fmt.Sprintf("(no extractable text on page %d — press g for the graphics view)", a.page+1)
		a.drawStr((cols-render.StringWidth(msg))/2, rows/2, a.stHint, msg, cols)
		return
	case textGarbled:
		msg := fmt.Sprintf("(page %d has no recoverable text — its font lacks a Unicode mapping; press g for the graphics view)", a.page+1)
		a.drawStr((cols-render.StringWidth(msg))/2, rows/2, a.stHint, msg, cols)
		return
	}

	needle := []rune(strings.ToLower(a.query))
	for i := 0; i < rows; i++ {
		idx := a.scroll + i
		if idx >= len(a.lines) {
			break
		}
		a.drawTextLine(1, i, a.lines[idx], cols-1, needle)
	}
}

// drawTextLine draws s at (x0,y), highlighting case-insensitive matches of the
// active search needle. Drawing clips at maxX.
func (a *App) drawTextLine(x0, y int, s string, maxX int, needle []rune) {
	runes := []rune(s)
	ranges := matchRanges(runes, needle)
	x := x0
	for ri, r := range runes {
		// Replace control / non-graphic runes so a malformed extraction can
		// never emit escape sequences into the terminal. U+FFFD is printable
		// and is left as the visible replacement glyph.
		if !unicode.IsPrint(r) {
			r = ' '
		}
		w := render.RuneWidth(r)
		if w == 0 {
			continue // combining mark; skip to keep cell math simple
		}
		if x+w > maxX {
			break
		}
		style := a.stDefault
		if inRanges(ri, ranges) {
			style = a.stHighlight
		}
		a.screen.SetContent(x, y, r, nil, style)
		x += w
	}
}

func (a *App) drawGraphics(cols, rows int) {
	a.ensureGrid()
	if !a.gridOK {
		msg := "could not render this page"
		if a.renderErr != nil {
			msg = "render error: " + a.renderErr.Error()
		}
		a.drawStr(1, rows/2, a.stError, msg, cols)
		return
	}
	g := a.grid

	// Centre when the page is smaller than the viewport, otherwise pan.
	var sxPad, gx0 int
	if g.Cols <= cols {
		sxPad = (cols - g.Cols) / 2
	} else {
		gx0 = clamp(a.panX, 0, g.Cols-cols)
	}
	var syPad, gy0 int
	if g.Rows <= rows {
		syPad = (rows - g.Rows) / 2
	} else {
		gy0 = clamp(a.panY, 0, g.Rows-rows)
	}

	for sy := 0; sy < rows; sy++ {
		gy := gy0 + sy - syPad
		if gy < 0 || gy >= g.Rows {
			continue
		}
		rowCells := g.Cells[gy]
		for sx := 0; sx < cols; sx++ {
			gx := gx0 + sx - sxPad
			if gx < 0 || gx >= g.Cols {
				continue
			}
			c := rowCells[gx]
			style := a.stDefault.
				Foreground(tColor(c.Top)).
				Background(tColor(c.Bottom))
			a.screen.SetContent(sx, sy, upperHalfBlock, nil, style)
		}
	}
}

func (a *App) drawStatus() {
	w, h := a.screen.Size()
	y := h - 1
	if y < 0 {
		return
	}
	for x := 0; x < w; x++ {
		a.screen.SetContent(x, y, ' ', nil, a.stStatus)
	}

	left := fmt.Sprintf(" %s  %d/%d  %s ",
		a.doc.Name(), a.page+1, a.doc.NumPages(), a.mode)

	var right string
	if a.mode == modeText {
		right = fmt.Sprintf(" %d%% ", a.scrollPercent())
	} else {
		right = fmt.Sprintf(" zoom %d%% ", int(a.zoom*100+0.5))
	}
	right += " ?:help  q:quit "

	a.drawStr(0, y, a.stStatus, left, w)
	rx := w - render.StringWidth(right)
	if rx < 0 {
		rx = 0
	}
	a.drawStr(rx, y, a.stStatus, right, w)

	// Middle: transient message or the active search pattern.
	mid := a.message
	if mid == "" && a.query != "" {
		mid = "/" + a.query
	}
	if mid != "" {
		mx := render.StringWidth(left) + 2
		limit := rx - 1
		if mx < limit {
			a.drawStrClip(mx, y, a.stStatus, mid, limit)
		}
	}
}

func (a *App) scrollPercent() int {
	_, rows := a.contentSize()
	maxScroll := max(0, len(a.lines)-rows)
	if maxScroll == 0 {
		return 100
	}
	return clamp(int(float64(a.scroll)/float64(maxScroll)*100+0.5), 0, 100)
}

func (a *App) drawPrompt() {
	w, h := a.screen.Size()
	y := h - 1
	for x := 0; x < w; x++ {
		a.screen.SetContent(x, y, ' ', nil, a.stStatus)
	}
	var prefix string
	switch a.prompt {
	case promptSearch:
		prefix = "/"
	case promptGoto:
		prefix = fmt.Sprintf(":goto page (1-%d): ", a.doc.NumPages())
	}
	line := prefix + a.promptBuf
	a.drawStr(0, y, a.stStatus, line, w)
	cur := render.StringWidth(line)
	if cur >= w {
		cur = w - 1
	}
	a.screen.ShowCursor(cur, y)
}

// helpEntries is the key reference shown by the help overlay.
var helpEntries = [][2]string{
	{"t / g", "switch to text / graphics (colour-block) view"},
	{"", ""},
	{"↑ ↓  j k", "scroll a line (text) / pan (graphics)"},
	{"h l", "pan left / right (graphics)"},
	{"Space / f / ^F", "forward one screen (rolls to next page)"},
	{"b / ^B", "backward one screen"},
	{"PgUp / PgDn", "backward / forward one screen"},
	{"Home / End", "top / bottom of current page"},
	{"", ""},
	{"← →  , .", "previous / next page"},
	{"G", "last page"},
	{":", "go to page number"},
	{"", ""},
	{"+ / -", "zoom in / out (graphics)"},
	{"0", "reset zoom to fit"},
	{"", ""},
	{"/", "search the whole document"},
	{"n / N", "next / previous match"},
	{"Esc", "clear search highlight"},
	{"", ""},
	{"? ", "toggle this help"},
	{"q", "quit"},
}

func (a *App) drawHelp() {
	w, h := a.screen.Size()
	title := "pdfviewer — key bindings"

	innerW := render.StringWidth(title)
	for _, e := range helpEntries {
		lw := len(e[0]) + 2 + render.StringWidth(e[1])
		if lw > innerW {
			innerW = lw
		}
	}
	keyW := 0
	for _, e := range helpEntries {
		if len(e[0]) > keyW {
			keyW = len(e[0])
		}
	}

	boxW := innerW + 4
	boxH := len(helpEntries) + 4
	if boxW > w {
		boxW = w
	}
	if boxH > h {
		boxH = h
	}
	x0 := (w - boxW) / 2
	y0 := (h - boxH) / 2

	// Fill and border.
	for y := y0; y < y0+boxH; y++ {
		for x := x0; x < x0+boxW; x++ {
			a.screen.SetContent(x, y, ' ', nil, a.stHelp)
		}
	}
	a.drawBorder(x0, y0, boxW, boxH, a.stHelp)
	a.drawStr(x0+2, y0+1, a.stHelpKey, title, x0+boxW-1)

	for i, e := range helpEntries {
		y := y0 + 3 + i
		if y >= y0+boxH-1 {
			break
		}
		if e[0] == "" && e[1] == "" {
			continue
		}
		a.drawStr(x0+2, y, a.stHelpKey, e[0], x0+boxW-2)
		a.drawStr(x0+2+keyW+2, y, a.stHelp, e[1], x0+boxW-2)
	}
}

func (a *App) drawBorder(x0, y0, bw, bh int, style tcell.Style) {
	set := func(x, y int, r rune) { a.screen.SetContent(x, y, r, nil, style) }
	x1, y1 := x0+bw-1, y0+bh-1
	for x := x0 + 1; x < x1; x++ {
		set(x, y0, '─')
		set(x, y1, '─')
	}
	for y := y0 + 1; y < y1; y++ {
		set(x0, y, '│')
		set(x1, y, '│')
	}
	set(x0, y0, '┌')
	set(x1, y0, '┐')
	set(x0, y1, '└')
	set(x1, y1, '┘')
}

// drawStr draws s starting at (x,y), advancing by rune width and stopping
// before column maxX. Returns the next free column.
func (a *App) drawStr(x, y int, style tcell.Style, s string, maxX int) int {
	for _, r := range s {
		w := render.RuneWidth(r)
		if w == 0 {
			continue
		}
		if x+w > maxX {
			break
		}
		a.screen.SetContent(x, y, r, nil, style)
		x += w
	}
	return x
}

// drawStrClip is drawStr that appends an ellipsis if s is too wide for maxX.
func (a *App) drawStrClip(x, y int, style tcell.Style, s string, maxX int) {
	if x+render.StringWidth(s) <= maxX {
		a.drawStr(x, y, style, s, maxX)
		return
	}
	for _, r := range s {
		w := render.RuneWidth(r)
		if w == 0 {
			continue
		}
		if x+w > maxX-1 {
			a.screen.SetContent(x, y, '…', nil, style)
			return
		}
		a.screen.SetContent(x, y, r, nil, style)
		x += w
	}
}

// matchRanges returns rune-index ranges [start,end) of needle within runes,
// comparing case-insensitively. needle must already be lower-cased.
func matchRanges(runes []rune, needle []rune) [][2]int {
	if len(needle) == 0 || len(needle) > len(runes) {
		return nil
	}
	lower := make([]rune, len(runes))
	for i, r := range runes {
		lower[i] = unicode.ToLower(r)
	}
	var out [][2]int
	for i := 0; i+len(needle) <= len(lower); i++ {
		if equalAt(lower, needle, i) {
			out = append(out, [2]int{i, i + len(needle)})
			i += len(needle) - 1
		}
	}
	return out
}

func equalAt(hay, needle []rune, at int) bool {
	for j, r := range needle {
		if hay[at+j] != r {
			return false
		}
	}
	return true
}

type textKind int

const (
	textOK textKind = iota
	textEmpty
	textGarbled
)

// textQuality classifies extracted page text. Pages whose fonts lack a usable
// Unicode mapping extract as a mix of U+FFFD replacement characters, control
// codes, or private-use glyphs; when these make up a meaningful share of the
// page the text view is useless and the caller should steer the user to the
// graphics view instead. The threshold (a quarter of the non-space runes) is
// well above the ~0% a cleanly-encoded page shows.
func textQuality(lines []string) textKind {
	var nonSpace, bad int
	for _, l := range lines {
		for _, r := range l {
			if unicode.IsSpace(r) {
				continue
			}
			nonSpace++
			if isUnreadable(r) {
				bad++
			}
		}
	}
	if nonSpace == 0 {
		return textEmpty
	}
	if bad*4 >= nonSpace {
		return textGarbled
	}
	return textOK
}

// isUnreadable reports whether a rune cannot convey meaningful text: the Unicode
// replacement character, a control code, or a private-use-area codepoint (which
// broken PDF font encodings commonly emit).
func isUnreadable(r rune) bool {
	switch {
	case r == '�':
		return true
	case unicode.IsControl(r):
		return true
	case r >= 0xE000 && r <= 0xF8FF: // BMP private use area
		return true
	case r >= 0xF0000: // supplementary private use areas
		return true
	default:
		return false
	}
}

func inRanges(i int, ranges [][2]int) bool {
	for _, r := range ranges {
		if i >= r[0] && i < r[1] {
			return true
		}
	}
	return false
}
