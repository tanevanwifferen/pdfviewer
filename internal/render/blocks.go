package render

import (
	"image"
	"image/color"
)

// BlockCell is one terminal cell rendered with the upper-half-block glyph "▀".
// The glyph's foreground paints the top pixel and its background paints the
// bottom pixel, so every cell encodes a 1×2 pixel slice of the source image —
// the trick browsh uses to roughly double vertical resolution.
type BlockCell struct {
	Top    color.RGBA
	Bottom color.RGBA
}

// Grid is a rectangular block of BlockCells, addressed as Cells[row][col].
// Cols equals the source image width in pixels; Rows is half its height
// (rounded up). Callers size the source image (via render DPI) so the grid
// lands at the desired on-screen size, then pan a viewport over it.
type Grid struct {
	Cells [][]BlockCell
	Cols  int
	Rows  int
}

// ImageToBlocks maps a rasterized page directly to a half-block colour grid:
// one cell column per source pixel column, one cell row per two source pixel
// rows. No rescaling happens here — the caller controls size through the
// render DPI, which keeps glyph edges crisp.
func ImageToBlocks(img *image.RGBA) Grid {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= 0 || h <= 0 {
		return Grid{}
	}
	rows := (h + 1) / 2
	cells := make([][]BlockCell, rows)
	for cy := 0; cy < rows; cy++ {
		row := make([]BlockCell, w)
		topY := b.Min.Y + cy*2
		botY := topY + 1
		hasBottom := cy*2+1 < h
		for cx := 0; cx < w; cx++ {
			x := b.Min.X + cx
			top := img.RGBAAt(x, topY)
			bot := top // odd final row: mirror top so colour stays correct
			if hasBottom {
				bot = img.RGBAAt(x, botY)
			}
			row[cx] = BlockCell{Top: top, Bottom: bot}
		}
		cells[cy] = row
	}
	return Grid{Cells: cells, Cols: w, Rows: rows}
}
