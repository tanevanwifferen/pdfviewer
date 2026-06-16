# pdfviewer — notes for Claude

Terminal PDF viewer in Go: a `less`-style reader with a text view and a
browsh-style colour-block graphics view. See `README.md` for user-facing docs.

## Build / test / run

```sh
go build -o pdfviewer .            # cgo links vendored MuPDF; needs a C compiler
go test ./...                      # unit + SimulationScreen-driven UI tests
./pdfviewer testdata/sample.pdf    # needs a real TTY (tcell)
```

`testdata/sample.pdf` is "The Little Go Book" (84 pages, real text + layout),
used by the document and UI tests.

## Layout

- `main.go` — flag parsing, opens the document, initialises the tcell screen,
  runs the app. Restores the terminal via `screen.Fini()` even on panic.
- `internal/document` — wraps `github.com/gen2brain/go-fitz` (MuPDF). Serializes
  all MuPDF calls behind a mutex (the context is not re-entrant), caches text
  and rendered bitmaps. `path == "-"` reads stdin into memory.
- `internal/render` — `WrapText` (uniseg-width-aware word wrap) and
  `ImageToBlocks` (maps an `*image.RGBA` to half-block `▀` cells: 1 col/pixel,
  1 row per 2 pixel rows).
- `internal/ui` — `App` holds all state and the tcell screen. `app.go` is state
  + input handling; `draw.go` is rendering. Layout caches (`lines`, `grid`) are
  keyed by page + terminal size + zoom and invalidated on resize.

## Things that bit us (don't regress)

- **go-fitz backend**: with `CGO_ENABLED=1` it statically links the vendored
  `libmupdf_*.a` (self-contained). With cgo off it would instead need a runtime
  `libmupdf.so` via purego. Keep cgo on.
- **Enter from a pty**: some pty/line-discipline setups deliver CR/LF as a rune
  rather than `tcell.KeyEnter`. `isEnter()` in `app.go` accepts both — keep it.
- **Driving the TUI in tests**: blasting bytes through `script` races tcell's
  init handshake (looks like a hang). Prefer the `SimulationScreen` tests; for a
  real-pty smoke test, feed keystrokes with small delays (see git history).
- **Graphics sizing**: the page is rendered at a DPI computed from the fit
  scale × zoom, then mapped pixel→cell with no draw-time resampling. Don't add a
  rescale in `ImageToBlocks` — it would double-apply zoom and blur edges.
- **MuPDF C-stderr noise**: MuPDF writes warnings (e.g. "format error: object
  out of range" on damaged-xref PDFs) directly to fd 2, which would corrupt the
  tcell screen. `quietCStderr()` (silence_linux.go) redirects fd 2 to /dev/null
  for the session; it's the deferred-first restore in `main.go` so stderr is
  back before the panic handler prints. Don't silence fd 1 — tcell may use it.
- **Garbled/unmapped text**: PDFs with subsetted fonts lacking a ToUnicode CMap
  extract as U+FFFD / control / private-use runes. `textQuality()` flags a page
  as `textGarbled` when ≥25% of non-space runes are unreadable and the text view
  shows a "press g for graphics" hint instead. `drawTextLine` also replaces
  non-printable runes with spaces so extracted text can't inject escape codes.
