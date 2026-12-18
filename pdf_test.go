package zuzu

import (
	"bytes"
	"context"
	"fmt"
	"regexp"
	"testing"
)

// TestPDF makes sure that PDF writes one page at the size of the SVG of the
// chart, and that the page embeds the glyphs of IBM Plex Sans, so that its
// text is text and not paths.
func TestPDF(t *testing.T) {
	t.Parallel()
	c, _, err := Parse([]byte("flowchart LR\n  A[Hello world] --> B(Second)\n"))
	if err != nil {
		t.Fatal(err)
	}
	var svgOut, pdfOut bytes.Buffer
	if _, err := c.SVG(context.Background(), &svgOut); err != nil {
		t.Fatal(err)
	}
	if _, err := c.PDF(context.Background(), &pdfOut); err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`width="([0-9.]+)" height="([0-9.]+)"`).FindSubmatch(svgOut.Bytes())
	if m == nil {
		t.Fatalf("the SVG has no size: %.100s", svgOut.String())
	}
	b := pdfOut.Bytes()
	if !bytes.HasPrefix(b, []byte("%PDF-")) || !bytes.Contains(b, []byte("%%EOF")) {
		t.Fatalf("the output is not a PDF: %.40q", b)
	}
	if n := len(regexp.MustCompile(`/Type\s*/Page[^s]`).FindAll(b, -1)); n != 1 {
		t.Errorf("the PDF has %d pages, want 1", n)
	}
	if box := fmt.Sprintf("/MediaBox[0 0 %s %s]", m[1], m[2]); !bytes.Contains(b, []byte(box)) {
		t.Errorf("the PDF has no %s", box)
	}
	if !bytes.Contains(b, []byte("IBMPlexSans")) {
		t.Error("the PDF embeds no glyphs of IBM Plex Sans")
	}
}
