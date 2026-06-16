// Package document wraps the go-fitz (MuPDF) library, exposing the small,
// thread-safe surface the viewer needs: page count, per-page text, rasterized
// page images, and document metadata. Results are cached so that flipping back
// and forth between pages (and re-rendering on resize) stays cheap.
package document

import (
	"errors"
	"fmt"
	"image"
	"io"
	"os"
	"strings"
	"sync"

	"github.com/gen2brain/go-fitz"
)

// Document is a loaded PDF (or any format MuPDF understands: EPUB, XPS, CBZ…).
// All exported methods are safe for concurrent use; MuPDF's context is not
// re-entrant, so every call is serialized through a single mutex.
type Document struct {
	mu       sync.Mutex
	doc      *fitz.Document
	name     string
	numPages int

	textCache map[int]string
	imgCache  map[imgKey]*image.RGBA
	boundFor  map[int]image.Rectangle
}

// imgKey identifies a rendered page bitmap. DPI is rounded to a whole number so
// that near-identical zoom levels reuse the same cached render.
type imgKey struct {
	page int
	dpi  int
}

// maxCachedImages bounds the rendered-bitmap cache so that paging through a
// large document with a high zoom does not grow memory without limit.
const maxCachedImages = 16

// Open loads the document at path. The special path "-" reads a document from
// standard input into memory (handy for `somecmd | pdfviewer -`).
func Open(path string) (*Document, error) {
	if path == "-" {
		data, err := io.ReadAll(os.Stdin)
		if err != nil {
			return nil, fmt.Errorf("reading stdin: %w", err)
		}
		return openMemory(data, "<stdin>")
	}

	if info, err := os.Stat(path); err != nil {
		return nil, fmt.Errorf("cannot open %q: %w", path, err)
	} else if info.IsDir() {
		return nil, fmt.Errorf("%q is a directory, not a document", path)
	}

	doc, err := fitz.New(path)
	if err != nil {
		return nil, fmt.Errorf("opening %q: %w", path, err)
	}
	return wrap(doc, baseName(path)), nil
}

func openMemory(data []byte, name string) (*Document, error) {
	if len(data) == 0 {
		return nil, errors.New("no input data")
	}
	doc, err := fitz.NewFromMemory(data)
	if err != nil {
		return nil, fmt.Errorf("parsing document: %w", err)
	}
	return wrap(doc, name), nil
}

func wrap(doc *fitz.Document, name string) *Document {
	return &Document{
		doc:       doc,
		name:      name,
		numPages:  doc.NumPage(),
		textCache: make(map[int]string),
		imgCache:  make(map[imgKey]*image.RGBA),
		boundFor:  make(map[int]image.Rectangle),
	}
}

// Name returns a short display name for the document.
func (d *Document) Name() string { return d.name }

// NumPages returns the number of pages. It is always >= 1 for a valid document.
func (d *Document) NumPages() int { return d.numPages }

// Text returns the extracted plain text of the given zero-based page.
func (d *Document) Text(page int) (string, error) {
	if err := d.checkPage(page); err != nil {
		return "", err
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if t, ok := d.textCache[page]; ok {
		return t, nil
	}
	t, err := d.doc.Text(page)
	if err != nil {
		return "", fmt.Errorf("extracting text from page %d: %w", page+1, err)
	}
	d.textCache[page] = t
	return t, nil
}

// PointSize returns the page's natural size in PDF points (1/72 inch). MuPDF
// renders 1 pixel per point at 72 DPI, so we derive it from the page bounds.
func (d *Document) PointSize(page int) (w, h float64, err error) {
	if err := d.checkPage(page); err != nil {
		return 0, 0, err
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	b, ok := d.boundFor[page]
	if !ok {
		b, err = d.doc.Bound(page)
		if err != nil {
			return 0, 0, fmt.Errorf("bounding page %d: %w", page+1, err)
		}
		d.boundFor[page] = b
	}
	return float64(b.Dx()), float64(b.Dy()), nil
}

// RenderImage rasterizes the page at the given DPI. dpi is clamped to a sane
// range. The returned image is owned by the cache and must not be mutated.
func (d *Document) RenderImage(page int, dpi float64) (*image.RGBA, error) {
	if err := d.checkPage(page); err != nil {
		return nil, err
	}
	if dpi < 10 {
		dpi = 10
	} else if dpi > 600 {
		dpi = 600
	}
	key := imgKey{page: page, dpi: int(dpi + 0.5)}

	d.mu.Lock()
	defer d.mu.Unlock()
	if img, ok := d.imgCache[key]; ok {
		return img, nil
	}
	img, err := d.doc.ImageDPI(page, float64(key.dpi))
	if err != nil {
		return nil, fmt.Errorf("rendering page %d at %d dpi: %w", page+1, key.dpi, err)
	}
	if len(d.imgCache) >= maxCachedImages {
		// Evict an arbitrary entry; access patterns are page-local so any
		// eviction keeps the working set warm enough.
		for k := range d.imgCache {
			delete(d.imgCache, k)
			break
		}
	}
	d.imgCache[key] = img
	return img, nil
}

// Metadata returns trimmed document metadata (title, author, …). MuPDF pads
// values with spaces, which we strip.
func (d *Document) Metadata() map[string]string {
	d.mu.Lock()
	raw := d.doc.Metadata()
	d.mu.Unlock()
	out := make(map[string]string, len(raw))
	for k, v := range raw {
		if v = strings.TrimSpace(v); v != "" {
			out[k] = v
		}
	}
	return out
}

// Title returns the document title metadata, or the empty string if unset.
func (d *Document) Title() string { return d.Metadata()["title"] }

// Close releases the underlying MuPDF resources.
func (d *Document) Close() error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.doc == nil {
		return nil
	}
	err := d.doc.Close()
	d.doc = nil
	return err
}

func (d *Document) checkPage(page int) error {
	if page < 0 || page >= d.numPages {
		return fmt.Errorf("page %d out of range (1..%d)", page+1, d.numPages)
	}
	return nil
}

func baseName(path string) string {
	if i := strings.LastIndexAny(path, "/\\"); i >= 0 {
		return path[i+1:]
	}
	return path
}
