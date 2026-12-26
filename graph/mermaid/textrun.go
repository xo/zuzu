package mermaid

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/xo/zuzu/internal/shape"
	"github.com/xo/zuzu/text"
)

// textRun is a part of a line of a label in one style: plain, bold or
// italic, with a line under it or through it, or below or above the line.
// x is its offset from the start of its line, and w its width. space says
// that a space comes before it in its line.
type textRun struct {
	text          string
	bold, italic  bool
	under, strike bool
	sub, sup      bool
	space         bool
	x, w          float64
}

// textLine is a line of a label: its runs and its width.
type textLine struct {
	runs []textRun
	w    float64
}

// String returns the text of a line, with a space between its words.
func (l textLine) String() string {
	var b strings.Builder
	for _, r := range l.runs {
		if r.space {
			b.WriteString(" ")
		}
		b.WriteString(r.text)
	}
	return b.String()
}

// marked returns the text of a line with the marks of its styles.
func (l textLine) marked() string {
	if !slices.ContainsFunc(l.runs, textRun.styled) {
		return l.String()
	}
	var b strings.Builder
	for _, r := range l.runs {
		if r.space {
			b.WriteString(string(markBase) + " ")
		}
		b.WriteRune(markBase + rune(r.styles()))
		b.WriteString(r.text)
	}
	return b.String() + string(markBase)
}

// styles returns the set of the styles of a run.
func (r textRun) styles() runStyle {
	var st runStyle
	for i, on := range []bool{r.bold, r.italic, r.under, r.strike, r.sub, r.sup} {
		if on {
			st |= 1 << i
		}
	}
	return st
}

// styled reports whether a run has a style.
func (r textRun) styled() bool {
	return r.styles() != 0
}

// boldWeight is the weight of a bold run. The bundled IBM Plex Sans has no
// weight above 600 (D16).
const boldWeight = 600

// keepSpaces returns a text with each space of a run of two spaces or
// more turned into a space that does not break, so that the run keeps its
// width in SVG and in the image, where a run of spaces collapses into one.
// It is for a text that Mermaid draws with its spaces, in white-space pre
// or with xml:space preserve.
func keepSpaces(s string) string {
	if !strings.Contains(s, "  ") {
		return s
	}
	b := []rune(s)
	for i, r := range b {
		if r == ' ' && (i > 0 && (b[i-1] == ' ' || b[i-1] == '\u00a0') || i+1 < len(b) && b[i+1] == ' ') {
			b[i] = '\u00a0'
		}
	}
	return string(b)
}

// lineBreak matches the tag br of a label.
var lineBreak = regexp.MustCompile(`(?i)<br\s*/?>`)

// decodeEntities reads the entities of a label, such as `#quot;` and
// `#35;`, as their characters.
func decodeEntities(s string) string {
	return entities.ReplaceAllStringFunc(s, func(m string) string {
		name := m[1 : len(m)-1]
		switch name {
		case "quot":
			return `"`
		case "amp":
			return "&"
		case "lt":
			return "<"
		case "gt":
			return ">"
		}
		if n, err := strconv.ParseInt(name, 10, 32); err == nil && n >= 0 {
			return string(rune(n))
		}
		return decodeEntity(m)
	})
}

// quotedTag matches a tag of HTML with an attribute.
var quotedTag = regexp.MustCompile(`^<[A-Za-z][\w-]*(?:\s+[\w:-]+\s*=\s*(?:"[^"<>]*"|'[^'<>]*'|[^\s"'<>]+))+\s*/?>`)

// tagQuotes writes each double quote around an attribute of a tag inside
// a text in double quotes as the entity `#quot;`, so that it does not end the
// text: A["<b class="k">x</b>"]. Mermaid reads such a text to its own end.
func tagQuotes(s string) string {
	if !strings.Contains(s, `="`) {
		return s
	}
	var b strings.Builder
	quoted := false
	for i := 0; i < len(s); {
		if s[i] == '"' {
			quoted = !quoted
		}
		if quoted && s[i] == '<' {
			if m := quotedTag.FindString(s[i:]); m != "" {
				b.WriteString(strings.ReplaceAll(m, `"`, "#quot;"))
				i += len(m)
				continue
			}
		}
		b.WriteByte(s[i])
		i++
	}
	return b.String()
}

// tagQuotesIn applies tagQuotes to each line.
func tagQuotesIn(lines []Line) []Line {
	out := slices.Clone(lines)
	for i := range out {
		out[i].Text = tagQuotes(out[i].Text)
	}
	return out
}

// textFont returns the font of a run of a label of a size and a weight.
func textFont(size float64, weight int, r textRun) text.Font {
	if r.bold {
		weight = max(weight, boldWeight)
	}
	if r.sub || r.sup {
		size *= shape.ScriptSize
	}
	return text.Font{Family: text.Family, Size: size, Weight: weight, Italic: r.italic}
}

// wrapRuns lays the runs of a label out in lines no wider than limit, at
// the spaces between words, or with no limit for 0. A word wider than the
// limit has a line of its own. Each run of a line has its offset and its
// width, measured with the bundled font, as the render measures text.
func wrapRuns(runs []textRun, size float64, weight int, limit float64, m text.Measurer) []textLine {
	if weight >= boldWeight && slices.ContainsFunc(runs, func(r textRun) bool { return r.bold }) {
		// The render draws the runs that are not bold light, so that the
		// bold ones show.
		weight = 400
	}
	// piece is a part of a word in one font, and whether a space comes
	// before it.
	type piece struct {
		run   textRun
		space bool
	}
	var words [][]piece
	var hard []bool
	space, br := false, false
	for _, r := range runs {
		if r.text == "\n" {
			br, space = true, false
			continue
		}
		parts := strings.Split(r.text, " ")
		for i, p := range parts {
			if i > 0 {
				space = true
			}
			if p == "" {
				continue
			}
			pc := r
			pc.text, pc.space = p, false
			pc.w = m.Width(textFont(size, weight, pc), p)
			if space || br || len(words) == 0 {
				words = append(words, []piece{{pc, space}})
				hard = append(hard, br)
			} else {
				words[len(words)-1] = append(words[len(words)-1], piece{pc, false})
			}
			space, br = false, false
		}
	}
	spaceW := m.Width(text.Font{Family: text.Family, Size: size, Weight: weight}, " ")
	var lines []textLine
	var cur textLine
	push := func() {
		lines = append(lines, cur)
		cur = textLine{}
	}
	for i, w := range words {
		ww := 0.0
		for _, p := range w {
			ww += p.run.w
		}
		if len(cur.runs) > 0 && (hard[i] || limit > 0 && cur.w+spaceW+ww > limit) {
			push()
		}
		x := cur.w
		if len(cur.runs) > 0 {
			x += spaceW
		}
		for j, p := range w {
			r := p.run
			r.x = x
			x += r.w
			if n := len(cur.runs); n > 0 && cur.runs[n-1].styles() == r.styles() {
				last := &cur.runs[n-1]
				if j == 0 {
					last.text += " "
				}
				last.text += r.text
				last.w = x - last.x
				continue
			}
			r.space = j == 0 && len(cur.runs) > 0
			cur.runs = append(cur.runs, r)
		}
		cur.w = x
	}
	if len(cur.runs) > 0 || len(lines) == 0 {
		push()
	}
	return lines
}

// breakRuns breaks each word of runs that is wider than limit into parts no
// wider than limit, with a new line between them, as Mermaid breaks a word
// of a label that it draws in SVG. A part holds one character at least.
func breakRuns(runs []textRun, size float64, weight int, limit float64, m text.Measurer) []textRun {
	var out []textRun
	for _, r := range runs {
		if r.text == "\n" {
			out = append(out, r)
			continue
		}
		font := textFont(size, weight, r)
		words := strings.Split(r.text, " ")
		for i, w := range words {
			if m.Width(font, w) <= limit {
				continue
			}
			var parts []string
			start := 0
			for j, c := range w {
				if j > start && m.Width(font, w[start:j+utf8.RuneLen(c)]) > limit {
					parts = append(parts, w[start:j])
					start = j
				}
			}
			words[i] = strings.Join(append(parts, w[start:]), "\n")
		}
		for i, l := range strings.Split(strings.Join(words, " "), "\n") {
			if i > 0 {
				out = append(out, textRun{text: "\n"})
			}
			part := r
			part.text = l
			out = append(out, part)
		}
	}
	return out
}

// plainLines lays a label out in lines no wider than limit,
// and returns the lines, with their marks, and the width of the widest.
func plainLines(s string, size float64, weight int, limit float64, m text.Measurer) ([]string, float64) {
	var runs []textRun
	if strings.IndexFunc(s, isMark) >= 0 {
		runs = markedRuns(s)
	} else {
		for i, l := range strings.Split(s, "\n") {
			if i > 0 {
				runs = append(runs, textRun{text: "\n"})
			}
			runs = append(runs, textRun{text: l})
		}
	}
	var out []string
	w := 0.0
	for _, l := range wrapRuns(runs, size, weight, limit, m) {
		out = append(out, l.marked())
		w = max(w, l.w)
	}
	return out, w
}
