package render

import (
	"image"
	"image/color"
	"strings"
	"testing"
)

func TestWrapTextWidth(t *testing.T) {
	lines := WrapText("the quick brown fox jumps over the lazy dog", 10)
	for _, l := range lines {
		if w := StringWidth(l); w > 10 {
			t.Fatalf("line %q width %d exceeds 10", l, w)
		}
	}
	// Re-joining the words should preserve content.
	got := strings.Join(strings.Fields(strings.Join(lines, " ")), " ")
	want := "the quick brown fox jumps over the lazy dog"
	if got != want {
		t.Fatalf("content changed: got %q want %q", got, want)
	}
}

func TestWrapTextHardSplitsLongWord(t *testing.T) {
	lines := WrapText("supercalifragilisticexpialidocious", 8)
	if len(lines) < 2 {
		t.Fatalf("expected long word to split, got %v", lines)
	}
	for _, l := range lines {
		if w := StringWidth(l); w > 8 {
			t.Fatalf("chunk %q width %d exceeds 8", l, w)
		}
	}
	if joined := strings.Join(lines, ""); joined != "supercalifragilisticexpialidocious" {
		t.Fatalf("reassembly mismatch: %q", joined)
	}
}

func TestWrapTextPreservesBlankLines(t *testing.T) {
	lines := WrapText("a\n\nb", 20)
	if len(lines) != 3 || lines[0] != "a" || lines[1] != "" || lines[2] != "b" {
		t.Fatalf("blank line not preserved: %#v", lines)
	}
}

func TestImageToBlocksDimensions(t *testing.T) {
	// 4 wide, 5 tall -> 4 cols, ceil(5/2)=3 rows.
	img := image.NewRGBA(image.Rect(0, 0, 4, 5))
	red := color.RGBA{R: 255, A: 255}
	blue := color.RGBA{B: 255, A: 255}
	for y := 0; y < 5; y++ {
		for x := 0; x < 4; x++ {
			if y%2 == 0 {
				img.SetRGBA(x, y, red)
			} else {
				img.SetRGBA(x, y, blue)
			}
		}
	}
	g := ImageToBlocks(img)
	if g.Cols != 4 || g.Rows != 3 {
		t.Fatalf("grid dims = %dx%d, want 4x3", g.Cols, g.Rows)
	}
	// Row 0: top pixel (y=0) red, bottom pixel (y=1) blue.
	c := g.Cells[0][0]
	if c.Top != red || c.Bottom != blue {
		t.Fatalf("cell[0][0] colours = %v/%v, want %v/%v", c.Top, c.Bottom, red, blue)
	}
	// Final row has an odd trailing pixel (y=4, red); bottom mirrors top.
	last := g.Cells[2][0]
	if last.Top != red || last.Bottom != red {
		t.Fatalf("trailing row should mirror top: %v/%v", last.Top, last.Bottom)
	}
}

func TestImageToBlocksEmpty(t *testing.T) {
	if g := ImageToBlocks(image.NewRGBA(image.Rect(0, 0, 0, 0))); g.Cols != 0 || g.Rows != 0 {
		t.Fatalf("empty image should give empty grid, got %dx%d", g.Cols, g.Rows)
	}
}
