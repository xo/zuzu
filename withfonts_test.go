package zuzu

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/xo/zuzu/internal/shape"
	"github.com/xo/zuzu/scene"
	"github.com/xo/zuzu/text"
	"github.com/xo/zuzu/text/excalifont"
	"github.com/xo/zuzu/text/humanist"
	"github.com/xo/zuzu/text/mono"
	"github.com/xo/zuzu/text/rounded"
	"github.com/xo/zuzu/text/serif"
	"github.com/xo/zuzu/theme"
)

// fontsSpec returns a Vega spec with one text in a font, which the chart
// pads to fit, so that the size of the scene follows the width that the
// layout measures. An empty font names none.
func fontsSpec(font, txt string) []byte {
	f := ""
	if font != "" {
		f = `,"font":{"value":"` + font + `"}`
	}
	return []byte(`{"$schema":"https://vega.github.io/schema/vega/v6.json","width":10,"height":10,"autosize":"pad",
"marks":[{"type":"text","encode":{"enter":{"x":{"value":0},"y":{"value":20},"fontSize":{"value":14},
"text":{"value":"` + txt + `"}` + f + `}}}]}`)
}

// fontsOf returns a file system that holds the files of fonts, in their
// own formats, each under the name of its family.
func fontsOf(fonts ...*text.Fallback) fstest.MapFS {
	fsys := fstest.MapFS{}
	for _, f := range fonts {
		fsys["fonts/"+f.Family()+".woff2"] = &fstest.MapFile{Data: f.Source()}
	}
	return fsys
}

// parseFonts parses a spec in the strict mode, with the options of the
// parse.
func parseFonts(t *testing.T, src []byte, opts ...Option) *Chart {
	t.Helper()
	c, report, err := Parse(src, append([]Option{WithStrict(true)}, opts...)...)
	if err != nil {
		t.Fatal(err)
	}
	if len(report) != 0 {
		t.Fatalf("the report of the parse is %v, want none", report)
	}
	return c
}

// renderFonts renders a chart, and returns its scene and its SVG.
func renderFonts(t *testing.T, c *Chart, opts ...RenderOption) (*scene.Scene, string) {
	t.Helper()
	opts = append([]RenderOption{WithLocation(time.UTC)}, opts...)
	s, _, err := c.Render(t.Context(), opts...)
	if err != nil {
		t.Fatal(err)
	}
	var b bytes.Buffer
	if _, err := c.SVG(t.Context(), &b, opts...); err != nil {
		t.Fatal(err)
	}
	return s, b.String()
}

// fontFace returns the start of the rule @font-face of a font in the SVG,
// with the bytes of its file.
func fontFace(f *text.Fallback) string {
	return "@font-face{font-family:'" + f.Family() + "';src:url(data:font/woff2;base64," + base64.StdEncoding.EncodeToString(f.Source())
}

// TestWithFontsDrawsAFamilyOfTheSpec checks that a text whose font names a
// family of WithFonts measures, writes and draws in it, as the same font of
// WithFont does, and that another text draws as before (D62).
func TestWithFontsDrawsAFamilyOfTheSpec(t *testing.T) {
	t.Parallel()
	fonts := WithFonts(fontsOf(mono.Font(), excalifont.Font()))
	c := parseFonts(t, fontsSpec("Georgia, IBM Plex Mono, serif", "Grow 12% each year"))
	got, svg := renderFonts(t, c, fonts)
	want, _ := renderFonts(t, c, WithFont(mono.Font()))
	plain, plainSVG := renderFonts(t, c)
	if got.Width != want.Width || got.Width == plain.Width {
		t.Errorf("the width of the scene is %v, want %v as with WithFont, and %v without the font", got.Width, want.Width, plain.Width)
	}
	family := "'" + mono.Family + "', " + shape.DefaultFont
	if families, _ := textFamilies(got); !families[family] || len(families) != 1 {
		t.Errorf("the families of the texts are %v, want %s", families, family)
	}
	if !strings.Contains(svg, fontFace(mono.Font())) || strings.Contains(svg, "font-family:'Excalifont'") {
		t.Error("the SVG does not embed IBM Plex Mono alone")
	}
	if strings.Contains(plainSVG, "@font-face") {
		t.Error("the SVG without WithFonts embeds a font")
	}
	img, report, err := c.Image(t.Context(), fonts)
	if err != nil || len(report) != 0 {
		t.Fatalf("drawing the image: %v %v", report, err)
	}
	wantImg, _, err := c.Image(t.Context(), WithFont(mono.Font()))
	if err != nil {
		t.Fatal(err)
	}
	plainImg, _, err := c.Image(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(img.Pix, wantImg.Pix) || img.Rect != wantImg.Rect || bytes.Equal(img.Pix, plainImg.Pix) {
		t.Error("the PNG does not draw in IBM Plex Mono as with WithFont")
	}

	// A text that names no family of the set draws as before.
	other := parseFonts(t, fontsSpec("Georgia", "Grow 12% each year"))
	s, svg := renderFonts(t, other, fonts)
	if s.Width != plain.Width || strings.Contains(svg, "@font-face") {
		t.Errorf("a text in Georgia draws in another font: %v, want %v", s.Width, plain.Width)
	}
}

// TestWithFontsDrawsAMissingCharacter checks that a character that no other
// font of the render has draws in the font of WithFonts that has it, and
// that the report no longer names it (D32, D62). The SVG names the family
// of the font, and embeds it only with WithEmbedCoverFonts.
func TestWithFontsDrawsAMissingCharacter(t *testing.T) {
	t.Parallel()
	// In the loose mode, a character that no font has is a line of the
	// report, and not an error.
	c, report, err := Parse(fontsSpec("", "a‖b"))
	if err != nil || len(report) != 0 {
		t.Fatalf("parsing: %v %v", report, err)
	}
	_, report, err = c.Render(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(report) != 1 || !errors.Is(report[0], ErrNoGlyph) {
		t.Fatalf("without WithFonts, the report is %v, want ErrNoGlyph", report)
	}
	fonts := WithFonts(fontsOf(mono.Font(), excalifont.Font()))
	for _, opts := range [][]RenderOption{{fonts}, {fonts, WithFont(serif.Font())}} {
		s, rep, err := c.Render(t.Context(), opts...)
		if err != nil || len(rep) != 0 {
			t.Fatalf("with WithFonts, the report is %v, %v", rep, err)
		}
		families, _ := textFamilies(s)
		var family string
		for f := range families {
			family = f
		}
		if len(families) != 1 || !strings.Contains(family, "'Excalifont', sans-serif") || strings.Contains(family, mono.Family) {
			t.Errorf("the families of the texts are %v", families)
		}
		for _, embed := range []bool{false, true} {
			var b bytes.Buffer
			if _, err := c.SVG(t.Context(), &b, append(opts, WithEmbedCoverFonts(embed))...); err != nil {
				t.Fatal(err)
			}
			svg := b.String()
			if !strings.Contains(svg, "a‖b") || !strings.Contains(svg, "'Excalifont', ") {
				t.Errorf("embed %v: the SVG does not name Excalifont for ‖", embed)
			}
			if got := strings.Contains(svg, fontFace(excalifont.Font())); got != embed {
				t.Errorf("embed %v: the SVG embeds Excalifont: %v", embed, got)
			}
		}
		var b bytes.Buffer
		if _, err := c.SVG(t.Context(), &b, opts...); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(b.String(), "font-family:'Excalifont'") {
			t.Error("by default, the SVG embeds Excalifont for ‖")
		}
	}

	// A font that a text names as its family is embedded, with or
	// without WithEmbedCoverFonts, though it also draws ‖ in another text.
	both, report, err := Parse([]byte(`{"$schema":"https://vega.github.io/schema/vega/v6.json","width":10,"height":10,
"marks":[{"type":"text","encode":{"enter":{"text":{"value":"a‖b"}}}},
{"type":"text","encode":{"enter":{"text":{"value":"Hello"},"font":{"value":"Excalifont"}}}}]}`))
	if err != nil || len(report) != 0 {
		t.Fatalf("parsing: %v %v", report, err)
	}
	var b bytes.Buffer
	if _, err := both.SVG(t.Context(), &b, fonts); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(b.String(), fontFace(excalifont.Font())) {
		t.Error("the SVG does not embed Excalifont, which a text names")
	}
	img, rep, err := c.Image(t.Context(), fonts)
	if err != nil || len(rep) != 0 {
		t.Fatalf("drawing the image: %v %v", rep, err)
	}
	without, _, err := c.Image(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Equal(img.Pix, without.Pix) {
		t.Error("the PNG draws nothing for ‖")
	}
	embedded, _, err := c.Image(t.Context(), fonts, WithEmbedCoverFonts(true))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(img.Pix, embedded.Pix) {
		t.Error("WithEmbedCoverFonts changes the PNG")
	}
}

// TestTheFontsOfARenderWinOverTheFontsOfParse checks that a render with no
// set uses the set of Parse, and that a set of the render wins (D62).
func TestTheFontsOfARenderWinOverTheFontsOfParse(t *testing.T) {
	t.Parallel()
	c := parseFonts(t, fontsSpec("IBM Plex Mono", "Grow 12% each year"), WithFonts(fontsOf(mono.Font())))
	family := "'" + mono.Family + "', " + shape.DefaultFont
	s, svg := renderFonts(t, c)
	if families, _ := textFamilies(s); !families[family] || !strings.Contains(svg, fontFace(mono.Font())) {
		t.Errorf("a render with no set does not draw in the set of Parse: %v", families)
	}
	s, svg = renderFonts(t, c, WithFonts(fontsOf(serif.Font())))
	if families, _ := textFamilies(s); !families["IBM Plex Mono"] || strings.Contains(svg, "@font-face") {
		t.Errorf("the set of the render does not win: %v", families)
	}
	s, _ = renderFonts(t, c, WithFonts(nil))
	if families, _ := textFamilies(s); !families[family] {
		t.Errorf("a nil set of the render takes the place of the set of Parse: %v", families)
	}
}

// TestWithFontsIsDeterministic checks that two files with the same family
// and face give the same SVG on each render, with the file of the first
// path (hard rule 6, D62).
func TestWithFontsIsDeterministic(t *testing.T) {
	t.Parallel()
	ttf := excalifont.Font().Data()
	other := append(slices.Clone(ttf), 0, 0, 0, 0)
	c := parseFonts(t, fontsSpec("Excalifont", "Hello"))
	var first string
	for i := range 3 {
		fsys := fstest.MapFS{"z/excalifont.ttf": {Data: other}, "a/excalifont.ttf": {Data: ttf}}
		_, svg := renderFonts(t, c, WithFonts(fsys))
		if i == 0 {
			first = svg
		}
		if svg != first {
			t.Fatal("two renders give two SVGs")
		}
	}
	if !strings.Contains(first, base64.StdEncoding.EncodeToString(ttf)+")") {
		t.Error("the SVG does not embed the file of the first path")
	}
}

// reweight returns a copy of a TrueType file whose face has another
// weight, in the field usWeightClass of its table OS/2.
func reweight(t *testing.T, ttf []byte, weight uint16) []byte {
	t.Helper()
	b := slices.Clone(ttf)
	n := int(binary.BigEndian.Uint16(b[4:]))
	for i := range n {
		rec := b[12+16*i:]
		if string(rec[:4]) == "OS/2" {
			binary.BigEndian.PutUint16(b[binary.BigEndian.Uint32(rec[8:])+4:], weight)
			return b
		}
	}
	t.Fatal("the font has no table OS/2")
	return nil
}

// TestAFamilyOfSeveralFilesEmbedsTheFilesItDraws checks that a family of
// WithFonts whose weights are in two files measures each weight in its
// file, and that the SVG embeds only the file of each weight that a text
// draws in, with its weight (D62).
func TestAFamilyOfSeveralFilesEmbedsTheFilesItDraws(t *testing.T) {
	t.Parallel()
	regular := excalifont.Font().Data()
	bold := reweight(t, regular, 700)
	fsys := fstest.MapFS{"Excalifont-Bold.ttf": {Data: bold}, "Excalifont-Regular.ttf": {Data: regular}}
	if f := text.NewSet(fsys).Family("Excalifont"); f == nil || len(f.Files()) != 2 {
		t.Fatalf("the family is %v, want two files", f)
	}
	fonts := WithFonts(fsys)
	face := func(b []byte, weight int) string {
		return fmt.Sprintf("@font-face{font-family:'Excalifont';font-weight:%d;src:url(data:font/ttf;base64,%s)", weight, base64.StdEncoding.EncodeToString(b))
	}
	for _, tt := range []struct {
		weight     string
		want, skip []byte
		w          int
	}{{"normal", regular, bold, 400}, {"bold", bold, regular, 700}} {
		src := strings.Replace(string(fontsSpec("Excalifont", "Hello")), `"fontSize"`, `"fontWeight":{"value":"`+tt.weight+`"},"fontSize"`, 1)
		c := parseFonts(t, []byte(src))
		_, svg := renderFonts(t, c, fonts)
		if !strings.Contains(svg, face(tt.want, tt.w)) || strings.Contains(svg, base64.StdEncoding.EncodeToString(tt.skip)) {
			t.Errorf("%s: the SVG does not embed the file of its weight alone", tt.weight)
		}
		if _, _, err := c.Image(t.Context(), fonts); err != nil {
			t.Errorf("%s: drawing the image: %v", tt.weight, err)
		}
	}
}

// TestAMermaidKindLaysOutAgainInTheFontOfTheRender checks that a kind of
// Mermaid that lays out when it parses, a sequence diagram, measures its
// labels in the font that a scheme of the render names, given only at the
// render. IBM Plex Mono is wider than IBM Plex Sans, so a label that the
// parse measured overflows its box without a second layout (D62).
func TestAMermaidKindLaysOutAgainInTheFontOfTheRender(t *testing.T) {
	t.Parallel()
	c := fontChart(t, "sequence.mmd")
	plain, _ := renderFonts(t, c)
	scheme := WithScheme(theme.Harbor.WithFont(theme.FontMono))
	got, svg := renderFonts(t, c, scheme, WithFonts(fontsOf(mono.Font())))
	parsed := fontChart(t, "sequence.mmd", WithFont(mono.Font()))
	want, _ := renderFonts(t, parsed, WithFont(mono.Font()))
	if got.Width == plain.Width || got.Width != want.Width || got.Height != want.Height {
		t.Errorf("the diagram is %gx%g, want %gx%g as when the parse measures in IBM Plex Mono, and not %gx%g",
			got.Width, got.Height, want.Width, want.Height, plain.Width, plain.Height)
	}
	family := "'" + mono.Family + "', " + shape.DefaultFont
	if families, n := textFamilies(got); !families[family] || len(families) != 1 || n == 0 {
		t.Errorf("the families of the texts are %v", families)
	}
	if !strings.Contains(svg, fontFace(mono.Font())) {
		t.Error("the SVG does not embed IBM Plex Mono")
	}
	// The chart does not change: a render without the font lays out as the
	// parse did.
	if again, _ := renderFonts(t, c); again.Width != plain.Width {
		t.Errorf("a later render is %g wide, want %g", again.Width, plain.Width)
	}
	// WithFont of the render lays it out again too.
	if s, _ := renderFonts(t, c, WithFont(mono.Font())); s.Width != want.Width {
		t.Errorf("with WithFont of the render, the diagram is %g wide, want %g", s.Width, want.Width)
	}
}

// TestNoLookFontNamesTheFontOfTheText checks that the warning of a look
// drawn by hand with no font of its own names the font that its text draws
// in: the font of the scheme when the set gives it, and else IBM Plex Sans
// (D40, D62).
func TestNoLookFontNamesTheFontOfTheText(t *testing.T) {
	t.Parallel()
	c := parseFonts(t, fontsSpec("", "Grow"))
	scheme := WithScheme(theme.Harbor.WithFont(theme.FontSerif))
	for _, tt := range []struct {
		opts []RenderOption
		want string
	}{
		{[]RenderOption{scheme, WithFonts(fontsOf(serif.Font()))}, "draws its text in " + serif.Family + ","},
		{[]RenderOption{scheme}, "draws its text in " + text.Family + ","},
		{[]RenderOption{WithFonts(fontsOf(serif.Font()))}, "draws its text in " + text.Family + ","},
	} {
		_, report, err := c.Render(t.Context(), append(tt.opts, WithLook(theme.LookExcalidraw))...)
		if err != nil {
			t.Fatal(err)
		}
		if len(report) != 1 || !errors.Is(report[0], ErrNoLookFont) || !strings.Contains(report[0].Error(), tt.want) {
			t.Errorf("the report is %v, want ErrNoLookFont with %q", report, tt.want)
		}
	}
}

// TestASchemeNamesAKindOfFont checks that a text of a chart in a scheme
// that names each kind of font draws in its font when the caller gives it,
// with WithFonts or WithFont, and in IBM Plex Sans when the caller does not
// (D16, D62).
func TestASchemeNamesAKindOfFont(t *testing.T) {
	t.Parallel()
	all := []*text.Fallback{mono.Font(), humanist.Font(), serif.Font(), rounded.Font()}
	c := parseFonts(t, fontsSpec("", "Grow 12% each year"))
	plain, _ := renderFonts(t, c)
	for i, kind := range []theme.Font{theme.FontMono, theme.FontHumanist, theme.FontSerif, theme.FontRounded} {
		f := all[i]
		if kind.Family() != f.Family() {
			t.Fatalf("the kind %s names %s, and its package %s", kind, kind.Family(), f.Family())
		}
		scheme := WithScheme(theme.Harbor.WithFont(kind))
		family := "'" + f.Family() + "', " + shape.DefaultFont
		want, _ := renderFonts(t, c, WithFont(f))

		s, svg := renderFonts(t, c, scheme, WithFonts(fontsOf(all...)))
		if families, _ := textFamilies(s); !families[family] || len(families) != 1 || s.Width != want.Width {
			t.Errorf("%s with WithFonts: the families are %v and the width %v, want %s and %v", kind, families, s.Width, family, want.Width)
		}
		if !strings.Contains(svg, fontFace(f)) {
			t.Errorf("%s with WithFonts: the SVG does not embed %s", kind, f.Family())
		}

		s, _ = renderFonts(t, c, scheme, WithFont(f))
		if families, _ := textFamilies(s); !families[family] || s.Width != want.Width {
			t.Errorf("%s with WithFont: the families are %v", kind, families)
		}

		// Without the font, or with a set that lacks it, the text draws
		// in IBM Plex Sans.
		others := slices.DeleteFunc(slices.Clone(all), func(o *text.Fallback) bool { return o == f })
		for _, opts := range [][]RenderOption{{scheme}, {scheme, WithFonts(fontsOf(others...))}} {
			s, svg := renderFonts(t, c, opts...)
			if families, _ := textFamilies(s); !families[""] || s.Width != plain.Width || strings.Contains(svg, "@font-face") {
				t.Errorf("%s without its font: the families are %v and the width %v, want %v", kind, families, s.Width, plain.Width)
			}
		}
	}

	// A text whose font names another family of the set keeps it.
	named := parseFonts(t, fontsSpec("Excalifont", "Grow"))
	s, _ := renderFonts(t, named, WithScheme(theme.Harbor.WithFont(theme.FontMono)), WithFonts(fontsOf(mono.Font(), excalifont.Font())))
	if families, _ := textFamilies(s); !families["'Excalifont', "+shape.DefaultFont] {
		t.Errorf("a text in Excalifont draws in the font of the scheme: %v", families)
	}
}
