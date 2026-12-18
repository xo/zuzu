package zuzu

import (
	"context"
	"fmt"
	"io"

	"github.com/xo/okage/pdf"
	"github.com/xo/okage/pdfsvg"
	okagesvg "github.com/xo/okage/svg"
)

// ErrEmptyPDF is the error of PDF for a chart with no width or no height,
// which gives no page.
const ErrEmptyPDF Error = "the chart has no size, so it gives no page of PDF"

// PDF renders the chart and writes it to w as a PDF of one page, at the
// size of the chart, with one point of the page for each pixel of the
// SVG (D65). The package pdf of okage draws the SVG of SVG with the fonts
// that Image draws with, and embeds the glyphs that a text uses, so the
// text of the PDF can be selected and searched. WithScale changes nothing,
// because a PDF has no pixels.
func (c *Chart) PDF(ctx context.Context, w io.Writer, opts ...RenderOption) (Report, error) {
	v, report, err := c.NewView(ctx, opts...)
	if err != nil {
		return report, err
	}
	var o renderOptions
	for _, opt := range opts {
		opt.applyRender(&o)
	}
	b, err := c.writeSVG(v, &o)
	if err != nil {
		return report, err
	}
	fopts, _ := c.okageFonts(v, &o)
	// The parser of okage reads no font option. A renderer loads the fonts
	// of the options, and its parse draws the text with them.
	doc, err := okagesvg.New(fopts...).Parse(b)
	if err != nil {
		return report, fmt.Errorf("reading the SVG of the chart: %w", err)
	}
	tree := doc.Tree()
	size := tree.Size()
	ps, ok := pdf.PageSettingsFromWH(size.Width(), size.Height())
	if !ok {
		return report, ErrEmptyPDF
	}
	d := pdf.NewDocument(pdf.WithSVGGlyphs(pdfsvg.RenderGlyph))
	page := d.StartPage(ps)
	if !pdfsvg.Draw(page.Surface(), tree, size) {
		return report, ErrEmptyPDF
	}
	page.Finish()
	if err := d.Finish(w); err != nil {
		return report, fmt.Errorf("writing the PDF: %w", err)
	}
	return report, nil
}
