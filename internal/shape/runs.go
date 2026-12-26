package shape

import (
	"html"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/xo/zuzu/scene"
	"github.com/xo/zuzu/text"
)

// The measures of a run below or above the line, as fractions of the size
// of the text around it: its size, and how far its baseline moves. They are
// those of the labels of HTML of okage, which draw the runs of a graph.
const (
	ScriptSize = 5.0 / 6

	subDrop = 0.2
	supRise = 1.0 / 3
)

// The weights of a text with a bold run. The bundled IBM Plex Sans has no
// weight above 600 (D16).
const (
	boldRun  = 600
	lightRun = 400
)

// runTags are the tags that a line of text with markup can hold, in the
// order that AppendMarkup writes them (D67).
var runTags = []struct {
	name string
	on   func(*scene.Run) *bool
}{
	{"b", func(r *scene.Run) *bool { return &r.Bold }},
	{"i", func(r *scene.Run) *bool { return &r.Italic }},
	{"u", func(r *scene.Run) *bool { return &r.Underline }},
	{"s", func(r *scene.Run) *bool { return &r.Strike }},
	{"sub", func(r *scene.Run) *bool { return &r.Sub }},
	{"sup", func(r *scene.Run) *bool { return &r.Sup }},
}

var (
	// markupRE matches a tag of runTags, or an entity that writes a
	// character of one.
	markupRE = regexp.MustCompile(`<(/?)(b|i|u|s|sub|sup)>|&(?:lt|gt|amp);`)
	// escapeRE matches the first character of what markupRE matches.
	escapeRE = regexp.MustCompile(`<(/?(?:b|i|u|s|sub|sup)>)|&((?:lt|gt|amp);)`)
)

// ReadMarkup reads a line of text with markup: its text with no tags, and
// its runs, or nil when no tag styles a part of it. A tag holds to its end
// tag, or to the end of the line. An end tag with no start draws nothing.
// `&lt;`, `&gt;` and `&amp;` are the characters that they name, and every
// other tag and entity is text (D67).
func ReadMarkup(line string) (string, []scene.Run) {
	if !strings.ContainsAny(line, "<&") {
		return line, nil
	}
	var runs []scene.Run
	var cur scene.Run
	add := func(s string) {
		if s == "" {
			return
		}
		r := cur
		r.Text = s
		if n := len(runs); n > 0 && sameStyle(runs[n-1], r) {
			runs[n-1].Text += s
			return
		}
		runs = append(runs, r)
	}
	at := 0
	for _, m := range markupRE.FindAllStringSubmatchIndex(line, -1) {
		add(line[at:m[0]])
		at = m[1]
		if m[4] < 0 {
			add(html.UnescapeString(line[m[0]:m[1]]))
			continue
		}
		for _, t := range runTags {
			if t.name == line[m[4]:m[5]] {
				*t.on(&cur) = m[2] == m[3]
			}
		}
	}
	add(line[at:])
	var b strings.Builder
	styled := false
	for _, r := range runs {
		b.WriteString(r.Text)
		styled = styled || !sameStyle(r, scene.Run{})
	}
	if !styled {
		return b.String(), nil
	}
	return b.String(), runs
}

// EscapeMarkup writes a text so that ReadMarkup reads it as it is.
func EscapeMarkup(s string) string {
	if !strings.ContainsAny(s, "<&") {
		return s
	}
	return escapeRE.ReplaceAllStringFunc(s, func(m string) string {
		if m[0] == '<' {
			return "&lt;" + m[1:]
		}
		return "&amp;" + m[1:]
	})
}

// WriteMarkup writes the runs of a line as a text that ReadMarkup reads.
func WriteMarkup(runs []scene.Run) string {
	var b strings.Builder
	for _, r := range runs {
		var ends []string
		for _, t := range runTags {
			if *t.on(&r) {
				b.WriteString("<" + t.name + ">")
				ends = append(ends, "</"+t.name+">")
			}
		}
		b.WriteString(EscapeMarkup(r.Text))
		slices.Reverse(ends)
		b.WriteString(strings.Join(ends, ""))
	}
	return b.String()
}

// PlainMarkup returns a text of one line or more with no tags.
func PlainMarkup(s string) string {
	if !strings.ContainsAny(s, "<&") {
		return s
	}
	lines := strings.Split(s, "\n")
	for i, l := range lines {
		lines[i], _ = ReadMarkup(l)
	}
	return strings.Join(lines, "\n")
}

// SetMarkup reads the lines of a text item as text with markup. The item
// gets their plain text, and their runs when a line has a style.
func SetMarkup(it *scene.Item) {
	it.Runs = nil
	lines, runs, styled := make(scene.Lines, len(it.Text)), make([][]scene.Run, len(it.Text)), false
	for i, l := range it.Text {
		lines[i], runs[i] = ReadMarkup(l)
		if runs[i] != nil {
			styled = true
		} else if lines[i] != "" {
			runs[i] = []scene.Run{{Text: lines[i]}}
		}
	}
	if len(lines) > 0 {
		it.Text = lines
	}
	if styled {
		it.Runs = runs
	}
}

// sameStyle reports whether two runs have the same styles.
func sameStyle(a, b scene.Run) bool {
	a.Text, b.Text = "", ""
	return a == b
}

// Piece is a run of a line as it draws: its text, its font, and its offset
// from the start of its line. Y is the offset of its baseline, down.
type Piece struct {
	Text              string
	Font              text.Font
	X, Y, W           float64
	Underline, Strike bool
}

// LayRuns lays out the runs of a line in the font of its text. bold says
// that a run of the text is bold, on this line or on another. The runs that
// are not bold are then light in a text whose own font is bold, so that the
// bold run shows. The spaces collapse as SVG collapses them.
func LayRuns(runs []scene.Run, f text.Font, bold bool, m text.Measurer) []Piece {
	out := make([]Piece, 0, len(runs))
	x, space := 0.0, true
	for i, r := range runs {
		s := collapse(r.Text, space)
		if i == len(runs)-1 {
			s = strings.TrimRight(s, " ")
		}
		if s == "" {
			continue
		}
		space = strings.HasSuffix(s, " ")
		p := Piece{Text: s, Font: runFont(r, f, bold), X: x, Underline: r.Underline, Strike: r.Strike}
		switch {
		case r.Sub:
			p.Y = subDrop * f.Size
		case r.Sup:
			p.Y = -supRise * f.Size
		}
		p.W = m.Width(p.Font, s)
		x += p.W
		out = append(out, p)
	}
	return out
}

// runFont returns the font of a run in a text of a font.
func runFont(r scene.Run, f text.Font, bold bool) text.Font {
	switch {
	case r.Bold:
		f.Weight = max(f.Weight, boldRun)
	case bold && f.Weight >= boldRun:
		f.Weight = lightRun
	}
	f.Italic = f.Italic || r.Italic
	if r.Sub || r.Sup {
		f.Size *= ScriptSize
	}
	return f
}

// collapse collapses the white space of a run as SVG collapses it. after
// says that the run follows a space, or that it starts its line.
func collapse(s string, after bool) string {
	var b strings.Builder
	for _, r := range s {
		if r == ' ' || r == '\t' || r == '\n' || r == '\r' {
			if !after {
				b.WriteByte(' ')
			}
			after = true
			continue
		}
		b.WriteRune(r)
		after = false
	}
	return b.String()
}

// HasBold reports whether a line of runs has a bold run.
func HasBold(lines [][]scene.Run) bool {
	return slices.ContainsFunc(lines, func(l []scene.Run) bool {
		return slices.ContainsFunc(l, func(r scene.Run) bool { return r.Bold })
	})
}

// RunsWidth returns the width of a line of runs in the font of its text.
func RunsWidth(runs []scene.Run, f text.Font, bold bool, m text.Measurer) float64 {
	p := LayRuns(runs, f, bold, m)
	if len(p) == 0 {
		return 0
	}
	return p[len(p)-1].X + p[len(p)-1].W
}

// cutRuns cuts a line of runs to a limit, as text.Truncate cuts a string,
// with the ellipsis in the style of the run that it cuts. With rtl, the
// line loses its start.
func cutRuns(runs []scene.Run, f text.Font, bold, rtl bool, limit float64, ellipsis string, m text.Measurer) []scene.Run {
	if RunsWidth(runs, f, bold, m) <= limit {
		return runs
	}
	n := 0
	for _, r := range runs {
		n += utf8.RuneCountInString(r.Text)
	}
	lo, hi := -1, n
	for lo < hi {
		mid := (lo + hi + 1) / 2
		if RunsWidth(keepRuns(runs, mid, rtl, text.Ellipsis), f, bold, m) <= limit {
			lo = mid
		} else {
			hi = mid - 1
		}
	}
	if lo < 0 {
		return nil
	}
	return keepRuns(runs, lo, rtl, ellipsis)
}

// keepRuns returns the first n characters of a line of runs and an
// ellipsis, or with rtl an ellipsis and the last n.
func keepRuns(runs []scene.Run, n int, rtl bool, ellipsis string) []scene.Run {
	var out []scene.Run
	order := slices.Clone(runs)
	if rtl {
		slices.Reverse(order)
	}
	for _, r := range order {
		c := []rune(r.Text)
		k := min(n, len(c))
		n -= k
		full := k == len(c)
		switch {
		case rtl && full:
		case rtl:
			r.Text = ellipsis + strings.TrimLeft(string(c[len(c)-k:]), " ")
		case !full:
			r.Text = strings.TrimRight(string(c[:k]), " ") + ellipsis
		}
		out = append(out, r)
		if !full {
			break
		}
	}
	if rtl {
		slices.Reverse(out)
	}
	return out
}

// Cut cuts a text item to its limit in the font that m measures, so that
// each renderer draws the text that the layout measured.
func Cut(it *scene.Item, m text.Measurer) {
	if it.Limit <= 0 {
		return
	}
	it.Text, it.Runs = limit(it, itemFont(it), m)
	it.Limit = 0
}

// itemFont returns the font of a text item.
func itemFont(it *scene.Item) text.Font {
	size := it.FontSize
	if size == 0 {
		size = 11
	}
	return text.Font{Family: it.Font, Size: size, Weight: text.Weight(string(it.FontWeight)), Italic: it.FontStyle == "italic"}
}
