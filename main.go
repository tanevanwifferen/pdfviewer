// Command pdfviewer is a terminal PDF (and EPUB/XPS/CBZ…) viewer in the spirit
// of less: read a document as reflowed text, or flip to a browsh-style
// colour-block render of each page to see images and layout.
package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/gdamore/tcell/v2"

	"github.com/tanevanwifferen/pdfviewer/internal/document"
	"github.com/tanevanwifferen/pdfviewer/internal/ui"
)

// version is overridden at build time via -ldflags "-X main.version=...".
var version = "dev"

const usage = `pdfviewer — a less-like terminal viewer for PDF and friends

Usage:
  pdfviewer [flags] <file>
  somecommand | pdfviewer [flags] -      # read from stdin

Flags:
  -p N        open at page N (1-based)
  -g          start in the graphics (colour-block) view
  -h, --help  show this help

Once open, press ? for the in-app key bindings.

Tip: for the best colour-block rendering, use a true-colour terminal
(set COLORTERM=truecolor if your terminal supports it but does not advertise it).
`

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "pdfviewer:", err)
		os.Exit(1)
	}
}

func run() error {
	flag.Usage = func() { fmt.Fprint(os.Stderr, usage) }
	startPage := flag.Int("p", 1, "open at page N (1-based)")
	graphics := flag.Bool("g", false, "start in the graphics (colour-block) view")
	showVersion := flag.Bool("version", false, "print version and exit")
	flag.Parse()

	if *showVersion {
		fmt.Println("pdfviewer", version)
		return nil
	}

	if flag.NArg() != 1 {
		flag.Usage()
		return fmt.Errorf("expected exactly one file argument, got %d", flag.NArg())
	}

	doc, err := document.Open(flag.Arg(0))
	if err != nil {
		return err
	}
	defer doc.Close()

	if doc.NumPages() < 1 {
		return fmt.Errorf("document has no pages")
	}

	screen, err := tcell.NewScreen()
	if err != nil {
		return fmt.Errorf("creating terminal screen: %w", err)
	}
	if err := screen.Init(); err != nil {
		return fmt.Errorf("initializing terminal screen: %w", err)
	}
	// Guarantee the terminal is restored even on panic.
	defer screen.Fini()
	defer func() {
		if r := recover(); r != nil {
			screen.Fini()
			fmt.Fprintln(os.Stderr, "pdfviewer: internal error:", r)
			os.Exit(1)
		}
	}()

	// Silence MuPDF's direct C-stderr warnings (malformed-xref noise, etc.) so
	// they cannot corrupt the screen. Registered last so it runs first on
	// unwind — restoring stderr before the panic handler above prints anything.
	defer quietCStderr()()

	screen.SetStyle(tcell.StyleDefault)
	screen.HideCursor()
	screen.Clear()

	app := ui.New(doc, screen, *startPage-1, *graphics)
	app.Run()
	return nil
}
