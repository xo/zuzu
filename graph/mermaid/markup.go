package mermaid

import (
	"bytes"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"html"
	"io"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/xo/zuzu/graph"
	"github.com/xo/zuzu/internal/shape"
	"github.com/xo/zuzu/scene"
	"github.com/xo/zuzu/text"
	"github.com/xo/zuzu/theme"
)

// runStyle is a set of the styles that a part of a label can have.
type runStyle uint8

// The styles of a part of a label.
const (
	styleBold runStyle = 1 << iota
	styleItalic
	styleUnder
	styleStrike
	styleSub
	styleSup

	styleCount = 6
)

// markBase is the first of the marks that a label carries from its reader
// to the place that draws it. The mark markBase+s starts a part with the
// set of styles s, up to the next mark. The marks are private to this
// package: they are in the last private plane of Unicode, and markup drops
// them from its source.
const markBase = '\U0010FF80'

// isMark reports whether a character is a mark of a label.
func isMark(r rune) bool {
	return r >= markBase && r < markBase+1<<styleCount
}

// styleTag matches a tag that styles a part of a label, or br. Its groups
// are the slash of an end tag and the name. A tag can have attributes, and
// it draws as the same tag with none. Every other tag is text.
var styleTag = regexp.MustCompile(`(?i)^<(/?)(br|b|strong|i|em|u|ins|s|strike|del|sub|sup)(?:\s[^<>]*)?/?>`)

// tagStyles holds the style of each tag of styleTag but br.
var tagStyles = map[string]runStyle{
	"b": styleBold, "strong": styleBold, "i": styleItalic, "em": styleItalic,
	"u": styleUnder, "ins": styleUnder, "s": styleStrike, "strike": styleStrike, "del": styleStrike,
	"sub": styleSub, "sup": styleSup,
}

// entityRE matches an entity at the start of a text, `#quot;`, `#35;`,
// `&amp;` or `&#35;`.
var entityRE = regexp.MustCompile(`^(?:#(\d+|[A-Za-z][A-Za-z0-9]*);|&(?:#[0-9]+|#[xX][0-9a-fA-F]+|[A-Za-z][A-Za-z0-9]*);)`)

// decodeEntity returns the text of an entity that entityRE matched, or the
// entity itself when nothing has its name.
func decodeEntity(m string) string {
	if n, err := strconv.ParseInt(strings.Trim(m, "#;"), 10, 32); err == nil && m[0] == '#' {
		return string(rune(n))
	}
	src := m
	if m[0] == '#' {
		src = "&" + m[1:]
	}
	if s := html.UnescapeString(src); s != src {
		return s
	}
	return m
}

// quotedMarkdown returns the inside of a string of markdown, a text in
// backquotes, with or without double quotes around them, and whether s is
// one.
func quotedMarkdown(s string) (string, bool) {
	t := strings.TrimSpace(s)
	if len(t) >= 4 && strings.HasPrefix(t, "\"`") && strings.HasSuffix(t, "`\"") {
		t = t[1 : len(t)-1]
	}
	if len(t) >= 2 && t[0] == '`' && t[len(t)-1] == '`' {
		return t[1 : len(t)-1], true
	}
	return s, false
}

// markup reads the source of a label as Mermaid 13 does, and returns its
// text with the marks of its styles in it. Each reader of a label calls it
// once. styledRuns, markedRuns and plain read what it returns.
//
// In every label, the tags of styleTag style the text between them, br and
// the two characters \n start a new line, and an entity is its character.
// The marks of markdown style a text in a string of markdown, and in every
// label when always is true. Math between two $$ stays as it is, but for
// br and the entities.
func markup(src string, always bool) string {
	s, quoted := quotedMarkdown(src)
	md := always || quoted
	var b strings.Builder
	var tags, marks, last runStyle
	sync := func() {
		if now := tags | marks; now != last {
			b.WriteRune(markBase + rune(now))
			last = now
		}
	}
	// lit writes text in the current style.
	lit := func(t string) {
		sync()
		b.WriteString(t)
	}
	for i := 0; i < len(s); {
		rest := s[i:]
		c := s[i]
		switch {
		case strings.HasPrefix(rest, "$$") && strings.Contains(rest[2:], "$$"):
			n := 4 + strings.Index(rest[2:], "$$")
			lit(decodeEntities(lineBreak.ReplaceAllString(rest[:n], "\n")))
			i += n
			continue
		case c == '<':
			if m := styleTag.FindStringSubmatch(rest); m != nil {
				switch st := tagStyles[strings.ToLower(m[2])]; {
				case st == 0:
					b.WriteByte('\n')
				case m[1] != "":
					tags &^= st
				default:
					tags |= st
				}
				i += len(m[0])
				continue
			}
		case strings.HasPrefix(rest, `\n`):
			b.WriteByte('\n')
			i += 2
			continue
		case c == '#' || c == '&':
			if m := entityRE.FindString(rest); m != "" {
				lit(decodeEntity(m))
				i += len(m)
				continue
			}
		case !md:
		case c == '\\' && quoted && len(rest) > 1 && strings.IndexByte("\\`*_{}[]()#+-.!|<>~", rest[1]) >= 0:
			lit(rest[1:2])
			i += 2
			continue
		case c == '`' && strings.Contains(rest[1:], "`"):
			// Code draws as it is written, with its backquotes.
			n := 2 + strings.Index(rest[1:], "`")
			lit(decodeEntities(lineBreak.ReplaceAllString(rest[:n], "\n")))
			i += n
			continue
		case (c == '-' || c == '*') && quoted && strings.HasPrefix(rest[1:], " ") && lineStart(s, i):
			lit("•")
			i++
			continue
		case c == '*' || c == '_':
			n := 1
			for n < len(rest) && rest[n] == c {
				n++
			}
			if st := emphasis(s, i, n, marks); st != 0 {
				marks ^= st
			} else {
				lit(rest[:n])
			}
			i += n
			continue
		}
		// The rest of a character of more bytes follows its first byte.
		n := 1
		for i+n < len(s) && s[i+n]&0xC0 == 0x80 {
			n++
		}
		if r := []rune(s[i : i+n]); len(r) != 1 || !isMark(r[0]) {
			lit(s[i : i+n])
		}
		i += n
	}
	return trimMarked(b.String())
}

// emphasis returns the styles that the n equal marks of markdown at the
// byte i of s start or end: italic for one, bold for two and both for
// three. on holds the styles of markdown that are on. It returns 0 for
// marks that are text: more than three, marks with no marks to close them,
// marks with a space on the side of their text, and underscores inside a
// word.
func emphasis(s string, i, n int, on runStyle) runStyle {
	if n > 3 {
		return 0
	}
	st := [4]runStyle{0, styleItalic, styleBold, styleBold | styleItalic}[n]
	space := func(j int) bool { return j < 0 || j >= len(s) || strings.IndexByte(" \t\n", s[j]) >= 0 }
	word := s[i] == '_'
	if on&st == st {
		if space(i-1) || word && wordByte(s, i+n) {
			return 0
		}
		return st
	}
	if on&st != 0 || space(i+n) || word && i > 0 && s[i-1] != '_' && wordByte(s, i-1) || !strings.Contains(s[i+n:], s[i:i+n]) {
		return 0
	}
	return st
}

// lineStart reports whether only spaces stand between the start of a line
// of s and the byte i.
func lineStart(s string, i int) bool {
	t := strings.TrimRight(s[:i], " \t")
	return t == "" || t[len(t)-1] == '\n'
}

// wordByte reports whether the byte i of s is a part of a word.
func wordByte(s string, i int) bool {
	if i < 0 || i >= len(s) {
		return false
	}
	c := s[i]
	return c == '_' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

// trimMarked takes the space off both ends of a text with marks. A mark at
// the start stays. The text ends in the mark of the plain style when its
// last part has a style, so that a text after it starts plain.
func trimMarked(s string) string {
	s = trimMarkedStart(s)
	i := strings.LastIndexFunc(s, isMark)
	if i < 0 {
		return s
	}
	if r, _ := utf8.DecodeRuneInString(s[i:]); r != markBase {
		s += string(markBase)
	}
	return s
}

// trimMarkedStart takes the space off both ends of a text with marks, and
// the marks off its end.
func trimMarkedStart(s string) string {
	s = strings.TrimRightFunc(s, func(r rune) bool { return isMark(r) || strings.ContainsRune(" \t\r\n\u00a0", r) })
	i := strings.IndexFunc(s, func(r rune) bool { return !isMark(r) && !strings.ContainsRune(" \t\r\n\u00a0", r) })
	if i <= 0 {
		return s
	}
	head := []rune(s[:i])
	if j := slices.IndexFunc(head, isMark); j >= 0 {
		k := len(head) - 1
		for !isMark(head[k]) {
			k--
		}
		return string(head[k]) + s[i:]
	}
	return s[i:]
}

// plain returns the text of a label with no marks.
func plain(s string) string {
	if strings.IndexFunc(s, isMark) < 0 {
		return s
	}
	return strings.Map(func(r rune) rune {
		if isMark(r) {
			return -1
		}
		return r
	}, s)
}

// labelMode says which labels of a diagram read the marks of markdown, as
// the setting markdownAlwaysOn of Mermaid 13 says.
type labelMode int8

// The modes of a label. modeKind takes the default of the kind.
const (
	modeKind labelMode = iota
	modeAll
	modeStrings
)

// markdownKey is the setting that reads the marks of markdown in every
// label, or only in the strings of markdown.
const markdownKey = "markdownAlwaysOn"

// labels returns the mode of the labels of a diagram. The setting in the
// section of the kind wins over the one at the top of the config.
func (d *Diagram) labels() labelMode {
	secs := []string{themeSection(d.Kind), configSection(d.Kind), ""}
	if d.Kind == c4bKind {
		// A c4-beta diagram reads the section c4 after its own.
		secs[1] = "c4"
	}
	for _, sec := range secs {
		m := d.Config
		if sec != "" {
			m, _ = d.Config[sec].(map[string]any)
		}
		if on, ok := m[markdownKey].(bool); ok {
			if on {
				return modeAll
			}
			return modeStrings
		}
	}
	return modeKind
}

// markup reads the source of a label as the function markup does. always is
// the default of the kind.
func (m labelMode) markup(src string, always bool) string {
	return markup(src, m == modeAll || always && m == modeKind)
}

// styledLabel reads the source of a label of a chart. The label keeps the
// marks of its styles, which styleSpec writes as the markup of the spec. A
// label with math has none, because the math lays it out.
func (m labelMode) styledLabel(src string) string {
	return mathless(trimMarked(m.markup(src, false)))
}

// styledLine reads the source of a label of one line, as styledLabel does. A
// new line in it is a space.
func (m labelMode) styledLine(src string) string {
	return oneLine(m.styledLabel(src))
}

// mathless takes the marks out of a label with math.
func mathless(s string) string {
	if t := plain(s); t != s && text.HasMath(t) {
		return t
	}
	return s
}

// splitMarked splits a label into its lines, each with its own marks.
func splitMarked(s string) []string {
	return carryMarks(strings.Split(s, "\n"))
}

// carryMarks gives each line of a wrapped label the mark that the line
// before it ends in, and ends each line with a style in the plain mark, so
// that each line reads on its own. It changes the lines in place and
// returns them.
func carryMarks(lines []string) []string {
	last := markBase
	for i, l := range lines {
		start := last
		for _, r := range l {
			if isMark(r) {
				last = r
			}
		}
		if start != markBase {
			l = string(start) + l
		}
		if last != markBase {
			l += string(markBase)
		}
		lines[i] = l
	}
	return lines
}

// labelCount returns the count of the characters of a label that draw.
func labelCount(s string) int {
	return utf8.RuneCountInString(plain(s))
}

// markRuns returns the runs of a line with marks as the scene holds them, or
// nil for a line with no mark.
func markRuns(s string) []scene.Run {
	if strings.IndexFunc(s, isMark) < 0 {
		return nil
	}
	var out []scene.Run
	for _, r := range markedRuns(s) {
		out = append(out, scene.Run{Text: r.text, Bold: r.bold, Italic: r.italic, Underline: r.under, Strike: r.strike, Sub: r.sub, Sup: r.sup})
	}
	return out
}

// styleSpec writes the marks of the labels in the JSON of the spec of a
// chart as the markup of zuzu, and sets the key zuzu.markup that reads it
// (D67). Each other text of the spec keeps its meaning, because what reads as
// markup is escaped. So the values of a field and of a domain still
// match. A spec with no mark does not change.
func styleSpec(spec map[string]any, b []byte) ([]byte, error) {
	if !slices.ContainsFunc([]rune(string(b)), isMark) {
		return b, nil
	}
	cfg, _ := spec["config"].(map[string]any)
	cfg = maps.Clone(cfg)
	if cfg == nil {
		cfg = map[string]any{}
	}
	cfg[theme.Markup] = true
	spec["config"] = cfg
	b, err := json.Marshal(spec, json.Deterministic(true))
	if err != nil {
		return nil, err
	}
	dec := jsontext.NewDecoder(bytes.NewReader(b))
	var out bytes.Buffer
	enc := jsontext.NewEncoder(&out)
	desc := false
	for {
		t, err := dec.ReadToken()
		if errors.Is(err, io.EOF) {
			return bytes.TrimSuffix(out.Bytes(), []byte("\n")), nil
		}
		if err != nil {
			return nil, err
		}
		if t.Kind() == '"' {
			s := t.String()
			if desc {
				// The description is no text of the chart.
				t = jsontext.String(plain(s))
			} else {
				t = jsontext.String(markupOf(s))
			}
			kind, n := dec.StackIndex(dec.StackDepth())
			desc = dec.StackDepth() == 1 && kind == '{' && n%2 == 1 && s == "description"
		} else {
			desc = false
		}
		if err := enc.WriteToken(t); err != nil {
			return nil, err
		}
	}
}

// markupOf writes a text with marks as text with the markup of zuzu.
func markupOf(s string) string {
	lines := splitMarked(s)
	for i, l := range lines {
		if runs := markRuns(l); runs != nil {
			lines[i] = shape.WriteMarkup(runs)
		} else {
			lines[i] = shape.EscapeMarkup(l)
		}
	}
	return strings.Join(lines, "\n")
}

// oneLine returns a text with each new line as a space.
func oneLine(s string) string {
	if !strings.Contains(s, "\n") {
		return s
	}
	return strings.Join(strings.FieldsFunc(s, func(r rune) bool { return r == '\n' }), " ")
}

// titleText reads the source of the title of a chart: a string, or a list
// of its lines when it has more than one.
func (m labelMode) titleText(src string) any {
	return linesOf(m.styledLabel(src))
}

// linesOf returns a text as a string, or as a list of its lines when it
// has more than one.
func linesOf(s string) any {
	if !strings.Contains(s, "\n") {
		return s
	}
	return anyStrings(splitMarked(s))
}

// markedRuns returns the parts of a label that markup read, each in one
// style. A new line is a run of its own, "\n".
func markedRuns(s string) []textRun {
	var out []textRun
	var st runStyle
	start := 0
	flush := func(end int) {
		if end > start {
			out = append(out, st.run(s[start:end]))
		}
	}
	for i, r := range s {
		switch {
		case isMark(r):
			flush(i)
			st, start = runStyle(r&(1<<styleCount-1)), i+len(string(r))
		case r == '\n':
			flush(i)
			out = append(out, textRun{text: "\n"})
			start = i + 1
		}
	}
	flush(len(s))
	return out
}

// run returns a run of a text in a set of styles.
func (st runStyle) run(s string) textRun {
	return textRun{text: s, bold: st&styleBold != 0, italic: st&styleItalic != 0,
		under: st&styleUnder != 0, strike: st&styleStrike != 0, sub: st&styleSub != 0, sup: st&styleSup != 0}
}

// uniform returns a label that markup read, without its marks when all of
// it is in one font, and that font. A label with parts in more than one
// style keeps its marks, and styleLabels makes them its runs.
func uniform(s string) (string, graph.Font) {
	if markdownMixed(s) != nil {
		return s, graph.Font{}
	}
	return markdownFont(s)
}

// graphRuns returns the runs of a label that markup read, or nil for a
// label with no style.
func graphRuns(s string) []graph.Run {
	if strings.IndexFunc(s, isMark) < 0 {
		return nil
	}
	runs := markedRuns(s)
	out := make([]graph.Run, len(runs))
	for i, r := range runs {
		out[i] = graph.Run{Text: r.text, Bold: r.bold, Italic: r.italic, Underline: r.under, Strike: r.strike, Sub: r.sub, Sup: r.sup}
	}
	return out
}

// labelRuns takes the marks out of a label and returns its text and its
// runs. base is the font of the label around them, which each run takes. A
// label that is bold and has no bold run is bold as a whole, and one with
// a bold run keeps the weight of its other runs, so that the bold run
// shows. A label with math draws no runs, because the math lays it out.
func labelRuns(s string, base graph.Font) (string, []graph.Run) {
	t := plain(s)
	if t == s || text.HasMath(t) {
		return t, nil
	}
	runs := graphRuns(s)
	bold := base.Bold && !boldPart(s)
	for i := range runs {
		runs[i].Bold = runs[i].Bold || bold
		runs[i].Italic = runs[i].Italic || base.Italic
		runs[i].Underline = runs[i].Underline || base.Underline
	}
	return t, runs
}

// boldPart reports whether a label that markup read has a bold part.
func boldPart(s string) bool {
	return slices.ContainsFunc(markedRuns(s), func(r textRun) bool { return r.bold })
}

// styleFont returns the font of a style of a node, an edge or a cluster.
func styleFont(st map[string]string) graph.Font {
	w := st["fontWeight"]
	n, err := strconv.Atoi(w)
	return graph.Font{Bold: w == "bold" || w == "bolder" || err == nil && n >= boldWeight, Italic: st["fontStyle"] == "italic"}
}

// styleLabels turns the marks of each label of a graph into its runs. Every
// graph passes through it last, so no label keeps a mark.
func (m labelMode) styleLabels(g *graph.Graph) {
	g.Title = m.styledLabel(g.Title)
	g.TitleRuns = graphRuns(g.Title)
	g.Title = plain(g.Title)
	for _, n := range g.Nodes {
		var runs []graph.Run
		if n.Label, runs = labelRuns(n.Label, styleFont(n.Style)); runs != nil && len(n.Fields) == 0 {
			n.Runs = runs
		}
		n.Tooltip, n.XLabel = plain(n.Tooltip), plain(n.XLabel)
		for i := range n.Fields {
			fieldLabels(&n.Fields[i])
		}
	}
	for _, e := range g.Edges {
		var runs []graph.Run
		if e.Label, runs = labelRuns(e.Label, styleFont(e.Style)); runs != nil {
			e.Runs = runs
		}
		e.HeadLabel, e.HeadRuns = labelRuns(e.HeadLabel, graph.Font{})
		e.TailLabel, e.TailRuns = labelRuns(e.TailLabel, graph.Font{})
		e.XLabel, e.Tooltip = plain(e.XLabel), plain(e.Tooltip)
	}
	for _, c := range g.Clusters {
		// The title of a cluster is bold unless its style says otherwise.
		base := styleFont(c.Style)
		base.Bold = base.Bold || c.Style["fontWeight"] == ""
		c.Label, c.Runs = labelRuns(c.Label, base)
		c.Tooltip = plain(c.Tooltip)
	}
}

// fieldLabels turns the marks of the lines or the cells of a field into
// their runs.
func fieldLabels(f *graph.Field) {
	parts := f.Cells
	if len(parts) == 0 {
		if plain(f.Text) == f.Text {
			return
		}
		// A style goes on over a new line, so each line starts with the
		// mark that the line before it ends in.
		parts = strings.Split(f.Text, "\n")
		last := rune(0)
		for i, p := range parts {
			if last != 0 {
				parts[i] = string(last) + p
			}
			for _, r := range p {
				if isMark(r) {
					last = r
				}
			}
		}
		f.Text = plain(f.Text)
	}
	// The lines of a text with a bold part are one label, so each of them
	// keeps the weight of its other parts.
	light := len(f.Cells) == 0 && slices.ContainsFunc(parts, boldPart)
	for i, p := range parts {
		var base graph.Font
		if i < len(f.Fonts) {
			base = f.Fonts[i]
		}
		if light && base.Bold {
			base.Bold, f.Fonts[i].Bold = false, false
		}
		if plain(p) == p {
			continue
		}
		t, runs := labelRuns(p, base)
		if len(f.Cells) > 0 {
			f.Cells[i] = t
		}
		if runs != nil {
			for len(f.Runs) < len(parts) {
				f.Runs = append(f.Runs, nil)
			}
			f.Runs[i] = runs
		}
	}
}
