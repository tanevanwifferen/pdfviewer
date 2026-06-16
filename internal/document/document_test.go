package document

import (
	"strings"
	"testing"
)

const samplePath = "../../testdata/sample.pdf"

func open(t *testing.T) *Document {
	t.Helper()
	d, err := Open(samplePath)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { d.Close() })
	return d
}

func TestOpenAndPageCount(t *testing.T) {
	d := open(t)
	if d.NumPages() < 1 {
		t.Fatalf("expected pages, got %d", d.NumPages())
	}
	if d.Name() != "sample.pdf" {
		t.Fatalf("Name = %q, want sample.pdf", d.Name())
	}
}

func TestText(t *testing.T) {
	d := open(t)
	var found bool
	for p := 0; p < d.NumPages() && p < 6; p++ {
		txt, err := d.Text(p)
		if err != nil {
			t.Fatalf("Text(%d): %v", p, err)
		}
		if strings.TrimSpace(txt) != "" {
			found = true
		}
	}
	if !found {
		t.Fatal("expected some extractable text in the first pages")
	}
	// Cached call must succeed too.
	if _, err := d.Text(0); err != nil {
		t.Fatalf("cached Text(0): %v", err)
	}
}

func TestRenderImageAndBounds(t *testing.T) {
	d := open(t)
	pw, ph, err := d.PointSize(0)
	if err != nil {
		t.Fatalf("PointSize: %v", err)
	}
	if pw <= 0 || ph <= 0 {
		t.Fatalf("bad point size %vx%v", pw, ph)
	}
	img, err := d.RenderImage(0, 72)
	if err != nil {
		t.Fatalf("RenderImage: %v", err)
	}
	b := img.Bounds()
	if b.Dx() <= 0 || b.Dy() <= 0 {
		t.Fatalf("empty image bounds %v", b)
	}
	// At 72 DPI, pixel size should track point size closely.
	if d := abs(b.Dx() - int(pw+0.5)); d > 2 {
		t.Fatalf("width %d not ~ points %v", b.Dx(), pw)
	}
}

func TestOutOfRange(t *testing.T) {
	d := open(t)
	if _, err := d.Text(-1); err == nil {
		t.Fatal("expected error for negative page")
	}
	if _, err := d.RenderImage(d.NumPages(), 72); err == nil {
		t.Fatal("expected error for page past end")
	}
}

func TestOpenMissing(t *testing.T) {
	if _, err := Open("/no/such/file.pdf"); err == nil {
		t.Fatal("expected error opening missing file")
	}
}

func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}
