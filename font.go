package zuzu

import (
	"cmp"
	"io/fs"
	"slices"
	"strings"

	"github.com/xo/zuzu/graph/mermaid"
	"github.com/xo/zuzu/internal/shape"
	"github.com/xo/zuzu/scene"
	"github.com/xo/zuzu/text"
)

// WithFont gives a parse or a render the font of the chart, such as IBM
// Plex Mono of the package text/mono (D35 part 11, D58 part 1):
//
//	font := zuzu.WithFont(mono.Font())
//	c, report, err := zuzu.Parse(src, font)
//	img, report, err := c.Image(ctx, font)
//
// The chart measures each text in the font, with IBM Plex Sans for the
// characters that the font does not have, so the layout makes room for it.
// A font with several faces measures and draws each weight and style in
// its own face. Each text names the family of the font first, before IBM
// Plex Sans, over the font that the spec gives. The SVG embeds the font in
// a rule @font-face (D43), and the PNG of Image draws with it. A program
// that does not import the package of a font does not hold the font. It
// wins over a family of WithFonts and over the font that a scheme names,
// and the fonts of WithFonts draw the characters that it and IBM Plex Sans
// do not have (D62).
//
// In a look drawn by hand, the font of WithLookFont wins over it. A look
// with no font of its own draws in the font of WithFont, and the report
// then gives no ErrNoLookFont.
//
// It is an option of Parse too, as WithLookFont is, because some kinds of
// Mermaid lay out their labels when they compile. The chart keeps the
// font, and each render of it that gives no font uses the font. When both
// give a font, the font of the render wins, and such a kind lays out again
// in it at the render, so that each label fits its box (D62). A nil font
// gives no font.
func WithFont(f *text.Fallback) SharedOption {
	return fontOption{f: f}
}

// fontOption is the option of WithFont.
type fontOption struct {
	f *text.Fallback
}

// applyParse satisfies Option.
func (f fontOption) applyParse(o *options) {
	o.font = f.f
}

// applyRender satisfies RenderOption.
func (f fontOption) applyRender(o *renderOptions) {
	o.font = f.f
}

// font returns the font of WithFont: the font of the render, or else that
// of the parse, or nil.
func (c *Chart) font(o *renderOptions) *text.Fallback {
	if o.font != nil {
		return o.font
	}
	return c.opts.font
}

// useFont gives each text of a mark and of the marks under it a family,
// and cuts the text to its limit in the font that m measures, so that each
// renderer draws the text that the layout measured, as the pass of a look
// drawn by hand does (D40). The scene of a render is its own, so useFont
// changes it in place.
func useFont(mk *scene.Mark, family string, m text.Measurer) {
	for i := range mk.Items {
		it := &mk.Items[i]
		if mk.Type == scene.Text {
			it.Font = family
			shape.Cut(it, m)
		}
		for j := range it.Items {
			useFont(&it.Items[j], family, m)
		}
	}
}

// WithFonts gives a parse or a render a set of font files, such as the
// fonts of a folder or the fonts of the system that system.Fonts of the
// package text/system returns (D62):
//
//	fonts := zuzu.WithFonts(system.Fonts())
//	c, report, err := zuzu.Parse(src, fonts)
//	img, report, err := c.Image(ctx, fonts)
//
// A text whose font names a family of the set, before IBM Plex Sans and
// before a generic family such as serif, draws in that family. The font of
// a text is the property font of its mark, or the font of a guide, such as
// labelFont of an axis. The layout measures the text in the family, the
// SVG names the family first and embeds its files in rules @font-face
// (D43), and the PNG of Image draws with it. A scheme can name a kind of
// font, such as theme.FontMono. A text that names no family of the set, or
// names IBM Plex Sans, draws in that kind when the set has its family.
// Another text draws as before, in IBM Plex Sans. The font of WithFont,
// or of a look drawn by hand, wins over all of these.
//
// The fonts of the set also draw each character that IBM Plex Sans, the
// font of WithFont and the fonts of WithEmoji do not have. Such a character
// draws in the family of the first face of the set that has it, and the
// report no longer names it.
//
// zuzu reads only the files of fsys, and no file of its own (hard rule 7).
// Each call of WithFonts makes a new set, which reads the table that names
// the faces of each file once, on its first use, and reads a whole file
// only when a text needs a family or a character of it. So a caller makes
// the option once and gives the same option to Parse and to each render,
// and the set reads the names once. When two faces have the same family,
// weight, style and width, the first file in the order of fs.WalkDir
// counts, as text.Set says, so the same files give the same output. The
// folders of system.Fonts come in the order of their names, so a font of
// the home folder comes before a font of the system.
//
// The SVG embeds each font of the set that a text draws in as its family.
// A font of the set that draws only a character that the other fonts do
// not have is named in the font of the text, and the SVG embeds it only
// with WithEmbedCoverFonts.
//
// It is an option of Parse too, because some kinds of Mermaid lay out
// their labels when they compile. The chart keeps the set, and each render
// of it that gives no set uses the set. When both give a set, the set of
// the render wins, and such a kind lays out again with it at the render
// (D62). A nil fsys gives no set.
func WithFonts(fsys fs.FS) SharedOption {
	if fsys == nil {
		return fontsOption{}
	}
	return fontsOption{s: text.NewSet(fsys)}
}

// fontsOption is the option of WithFonts.
type fontsOption struct {
	s *text.Set
}

// applyParse satisfies Option.
func (f fontsOption) applyParse(o *options) {
	o.fonts = f.s
}

// applyRender satisfies RenderOption.
func (f fontsOption) applyRender(o *renderOptions) {
	o.fonts = f.s
}

// fontSet returns the set of WithFonts: the set of the render, or else
// that of the parse, or nil.
func (c *Chart) fontSet(o *renderOptions) *text.Set {
	if o.fonts != nil {
		return o.fonts
	}
	return c.opts.fonts
}

// schemeFamily returns the font of the set of WithFonts that has the
// family of the kind of font that the scheme of the render names. It
// returns nil when the scheme names none, or the set does not have it
// (D62).
func (rt *runtime) schemeFamily() *text.Fallback {
	family := rt.schemeFont.Family()
	if family == "" || rt.fonts == nil {
		return nil
	}
	return rt.fonts.Family(family)
}

// useFonts gives each text of a mark and of the marks under it the
// families of the fonts of WithFonts that draw it: the family that the
// text draws in, and the family of each character that no other font of
// the render has (D62). It cuts such a text to its limit first, in the
// font that the layout measured it in, so that each renderer draws the
// text that the layout measured. It keeps each font that a text draws in,
// so that the SVG can embed it and the PNG draws with it.
func (rt *runtime) useFonts(mk *scene.Mark) {
	if rt.fonts == nil {
		return
	}
	for i := range mk.Items {
		it := &mk.Items[i]
		if mk.Type == scene.Text && len(it.Text) > 0 {
			rt.textFonts(it)
		}
		for j := range it.Items {
			rt.useFonts(&it.Items[j])
		}
	}
}

// textFonts gives one text the families of the fonts of WithFonts that
// draw it, as useFonts says.
func (rt *runtime) textFonts(it *scene.Item) {
	var family *text.Fallback
	if rt.font == nil {
		family = rt.measure.Family(it.Font)
	}
	covers := rt.measure.Covering(it.Font, strings.Join(it.Text, "\n"))
	if family == nil && len(covers) == 0 {
		return
	}
	shape.Cut(it, rt.measure)
	styles := textStyles(it, rt.measure)
	list := cmp.Or(it.Font, shape.DefaultFont)
	if family != nil {
		list = "'" + family.Family() + "', " + shape.DefaultFont
		for _, f := range styles {
			rt.familyFonts = rt.useSetFont(rt.familyFonts, family, f.Weight, f.Italic)
		}
	}
	names := make([]string, 0, len(covers))
	for _, f := range covers {
		names = append(names, "'"+f.Family()+"'")
		for _, st := range styles {
			rt.coverFonts = rt.useSetFont(rt.coverFonts, f, st.Weight, st.Italic)
		}
	}
	it.Font = withFamilies(list, names)
}

// textStyles returns a font for each weight and style that a text item draws
// in: that of the item, or those of its runs.
func textStyles(it *scene.Item, m text.Measurer) []text.Font {
	var out []text.Font
	for _, l := range shape.TextOf(it, m).Pieces {
		for _, p := range l {
			if !slices.ContainsFunc(out, func(f text.Font) bool { return f.Weight == p.Font.Weight && f.Italic == p.Font.Italic }) {
				out = append(out, p.Font)
			}
		}
	}
	if out == nil {
		out = []text.Font{{Weight: text.Weight(string(it.FontWeight)), Italic: it.FontStyle == "italic"}}
	}
	return out
}

// useSetFont adds a font of the set that a text draws in to a list of
// fonts, once, and keeps the file of the font that draws the weight and
// the style of the text, once. It returns the list.
func (rt *runtime) useSetFont(list []*text.Fallback, f *text.Fallback, weight int, italic bool) []*text.Fallback {
	if file := f.Face(weight, italic); !slices.Contains(rt.setFiles, file) {
		rt.setFiles = append(rt.setFiles, file)
	}
	if slices.Contains(list, f) {
		return list
	}
	return append(list, f)
}

// WithEmbedCoverFonts says whether the SVG of SVG embeds each font of
// WithFonts that draws only characters that the other fonts of the render
// do not have (D62). By default it does not embed such a font, which can
// be large, such as a font of CJK of 15 MB. Each text still names its
// family, so a viewer that has the font draws the character. With true,
// the SVG embeds the font in a rule @font-face, as it embeds the font of
// WithFont (D43). The PNG of Image draws the character in both cases. A
// family that the font of a text names, and that the set gives, is always
// embedded, as WithFonts says.
func WithEmbedCoverFonts(embed bool) RenderOption {
	return renderFunc(func(o *renderOptions) { o.embedCover = embed })
}

// svgFonts returns the fonts of WithFonts that the SVG of a render embeds:
// each font that a text draws in as its family, and each font that draws
// only a character that the other fonts do not have when the render asks
// for it with WithEmbedCoverFonts (D62).
func (rt *runtime) svgFonts() []*text.Fallback {
	out := slices.Clone(rt.familyFonts)
	if rt.opts.embedCover {
		for _, f := range rt.coverFonts {
			if !slices.Contains(out, f) {
				out = append(out, f)
			}
		}
	}
	return out
}

// withFamilies returns a list of font families with more families before
// its generic family, such as sans-serif, or at its end.
func withFamilies(list string, names []string) string {
	if len(names) == 0 {
		return list
	}
	more := strings.Join(names, ", ")
	i := strings.LastIndexByte(list, ',')
	switch strings.TrimSpace(list[i+1:]) {
	case "serif", "sans-serif", "monospace", "cursive", "fantasy", "system-ui":
		if i < 0 {
			return more + ", " + list
		}
		return list[:i] + ", " + more + list[i:]
	}
	return list + ", " + more
}

// laidOut is what a kind of Mermaid that lays out when it parses, such as
// a sequence or a pie, measured its labels with: the reader of its source, the font that
// measured them, and the set of WithFonts (D62).
type laidOut struct {
	read  func() (*mermaid.Diagram, error)
	font  *text.Fallback
	fonts *text.Set
}

// relayout lays out a kind of Mermaid that laid out its labels when it
// parsed again, when the render draws its text in another font than the
// parse measured it in, so that each label fits its box (D62). The font of
// the render is the font of a look drawn by hand, or of WithFont, or else
// the font that the scheme names and the set of WithFonts gives. A set of
// the render that differs from the set of the parse lays it out again too,
// because the set measures the characters that no other font has. The
// render takes the spec of the new layout, and the chart does not change.
func (rt *runtime) relayout() error {
	laid := rt.chart.laid
	if laid == nil {
		return nil
	}
	font := rt.font
	if font == nil {
		font = rt.schemeFamily()
	}
	if font == laid.font && rt.fonts == laid.fonts {
		return nil
	}
	o := rt.chart.opts
	o.font, o.lookFonts, o.fonts = font, nil, rt.fonts
	c, _, err := readMermaid(laid.read, o)
	if err != nil {
		return err
	}
	next := *rt.chart
	next.spec = c.spec
	rt.chart = &next
	return nil
}
