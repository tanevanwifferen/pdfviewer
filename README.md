# pdfviewer

A terminal viewer for PDF (and EPUB, XPS, CBZ, MOBI, …) in the spirit of `less`.

Read a document as reflowed, scrollable **text**, or flip to a browsh-style
**colour-block** render of the page to see images, figures and layout — drawn
with half-block characters and 24-bit colour so every terminal cell shows two
stacked "pixels".

```
 sample.pdf  3/84  TEXT                                              42%   ?:help  q:quit
```

## Features

- **Two views, one keystroke apart**
  - `t` — extracted text, word-wrapped to the terminal, scrollable like `less`.
  - `g` — the page rasterized and drawn as truecolor half-block "pixels".
- **Paging & scrolling** — line/screen scroll, page flip, jump to a page, jump to start/end.
- **Zoom & pan** in the graphics view (`+` / `-` / `0`, then `h j k l`).
- **Document-wide search** with match highlighting (`/`, then `n` / `N`).
- **Reads from stdin** — `somecmd | pdfviewer -`.
- Self-contained binary: MuPDF is vendored and statically linked via
  [go-fitz](https://github.com/gen2brain/go-fitz); no system PDF library needed.

## Install / build

Requires Go 1.21+ and a C toolchain (cgo links the bundled MuPDF).

```sh
make build                      # -> ./pdfviewer
make install                    # -> /usr/local/bin (sudo may be needed)
make install PREFIX=$HOME/.local  # user-local, no sudo

# or without make:
go build -o pdfviewer .
go install github.com/tane/pdfviewer@latest
```

## Usage

```
pdfviewer [flags] <file>
somecommand | pdfviewer [flags] -

Flags:
  -p N    open at page N (1-based)
  -g      start in the graphics (colour-block) view
  -h      show help
```

For the best colour-block rendering use a true-colour terminal. If yours
supports it but does not advertise it, export `COLORTERM=truecolor`.

## Key bindings

Press `?` inside the viewer for this list.

| Key | Action |
| --- | --- |
| `t` / `g` | switch to text / graphics view |
| `↑` `↓` / `j` `k` | scroll a line (text) / pan (graphics) |
| `h` `l` | pan left / right (graphics) |
| `Space` / `f` / `Ctrl+F` | forward one screen (rolls onto the next page) |
| `b` / `Ctrl+B` | backward one screen |
| `PgUp` / `PgDn` | backward / forward one screen |
| `Home` / `End` | top / bottom of the current page |
| `←` `→` / `,` `.` | previous / next page |
| `G` | last page |
| `:` | go to a page number |
| `+` / `-` | zoom in / out (graphics) |
| `0` | reset zoom to fit |
| `/` | search the whole document |
| `n` / `N` | next / previous match |
| `Esc` | clear the search highlight |
| `?` | toggle help |
| `q` | quit |

## How the colour blocks work

Each terminal cell is drawn as the upper-half-block glyph `▀`. Its **foreground**
colour paints the top pixel and its **background** colour paints the bottom
pixel, so one cell encodes a 1×2 slice of the page bitmap — roughly doubling the
vertical resolution. The page is rendered by MuPDF at a DPI chosen so the bitmap
lands at the on-screen size for the current zoom, then mapped pixel-for-pixel
onto cells (no resampling at draw time, which keeps edges crisp).

## Architecture

```
main.go                 CLI: flags, open document, init tcell, run
internal/document       go-fitz/MuPDF wrapper: text, page bitmaps, metadata (cached)
internal/render         text reflow + image→half-block-cell conversion
internal/ui             tcell app: modes, navigation, search, zoom/pan, help, drawing
```

## Tests

```sh
go test ./...
```

The UI is exercised end-to-end with tcell's `SimulationScreen`, driving real key
events and asserting on state and rendered cells.

## License

The project source is MIT licensed (see [`LICENSE`](LICENSE)).

Note: it links the **MuPDF** library (vendored via go-fitz), which is licensed
under the **GNU AGPL v3**. If you redistribute binaries, the AGPL terms apply to
the MuPDF portions — see <https://mupdf.com/licensing>.

The test fixture `testdata/sample.pdf` ("The Little Go Book" by Karl Seguin) is
third-party content under CC BY-NC-SA and keeps its own license; see
[`testdata/NOTICE.md`](testdata/NOTICE.md).
