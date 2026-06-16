// Package render turns document content into things the terminal can draw:
// word-wrapped text lines and "half-block" colour cells for page images.
package render

import (
	"strings"

	"github.com/rivo/uniseg"
)

// RuneWidth reports the monospace cell width of a single rune (0 for combining
// marks, 2 for wide CJK glyphs, 1 otherwise). It matches tcell's own metrics
// because both rely on uniseg/East-Asian-Width data.
func RuneWidth(r rune) int {
	return uniseg.StringWidth(string(r))
}

// StringWidth reports the total monospace cell width of s.
func StringWidth(s string) int { return uniseg.StringWidth(s) }

// WrapText reflows extracted page text to fit within width columns. Existing
// newlines are treated as hard breaks (PDF text extraction already inserts them
// between layout lines and paragraphs), and over-long words are split so that
// no returned line exceeds width. A width <= 0 disables wrapping.
func WrapText(text string, width int) []string {
	// Normalise line endings and tabs; tabs render unpredictably in a grid.
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	text = strings.ReplaceAll(text, "\t", "    ")

	var out []string
	for _, paragraph := range strings.Split(text, "\n") {
		if width <= 0 {
			out = append(out, paragraph)
			continue
		}
		out = append(out, wrapLine(paragraph, width)...)
	}
	return out
}

// wrapLine word-wraps a single logical line (no embedded newlines).
func wrapLine(line string, width int) []string {
	if strings.TrimSpace(line) == "" {
		return []string{""}
	}

	var (
		out  []string
		cur  strings.Builder
		curW int
	)
	flush := func() {
		out = append(out, cur.String())
		cur.Reset()
		curW = 0
	}

	for _, word := range splitWords(line) {
		ww := StringWidth(word)

		// A single word wider than the line must be hard-split.
		if ww > width {
			if curW > 0 {
				flush()
			}
			for _, chunk := range splitWide(word, width) {
				if StringWidth(chunk) == width {
					out = append(out, chunk)
				} else {
					cur.WriteString(chunk)
					curW = StringWidth(chunk)
				}
			}
			continue
		}

		switch {
		case curW == 0:
			cur.WriteString(word)
			curW = ww
		case curW+1+ww <= width:
			cur.WriteByte(' ')
			cur.WriteString(word)
			curW += 1 + ww
		default:
			flush()
			cur.WriteString(word)
			curW = ww
		}
	}
	if curW > 0 || len(out) == 0 {
		flush()
	}
	return out
}

// splitWords splits on runs of whitespace, discarding the whitespace.
func splitWords(s string) []string {
	return strings.FieldsFunc(s, func(r rune) bool {
		return r == ' ' || r == '\t' || r == '\v' || r == '\f'
	})
}

// splitWide breaks a word that is wider than width into width-sized chunks,
// respecting rune (and wide-rune) boundaries.
func splitWide(word string, width int) []string {
	var (
		chunks []string
		cur    strings.Builder
		curW   int
	)
	for _, r := range word {
		rw := RuneWidth(r)
		if curW+rw > width && curW > 0 {
			chunks = append(chunks, cur.String())
			cur.Reset()
			curW = 0
		}
		cur.WriteRune(r)
		curW += rw
	}
	if cur.Len() > 0 {
		chunks = append(chunks, cur.String())
	}
	return chunks
}
