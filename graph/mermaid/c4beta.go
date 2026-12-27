package mermaid

import (
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/xo/zuzu/graph"
	"github.com/xo/zuzu/internal/color"
	"github.com/xo/zuzu/text"
	"github.com/xo/zuzu/vega"
)

// c4bKind is the keyword of the C4 diagram in the new syntax of Mermaid 13.
const c4bKind = "c4-beta"

// The kinds of the elements of a c4-beta diagram that differ from the
// others in how they draw.
const (
	c4bPerson    = "person"
	c4bSystem    = "softwareSystem"
	c4bGroup     = "group"
	c4bNode      = "deploymentNode"
	c4bExternal  = "external"
	c4bLegend    = "legend"
	c4bStyle     = "style"
	c4bDirection = "direction"
)

// c4bColors are the kinds of elements, and the place of the color of each in
// the category scheme, so that the legend tells the kinds apart. A kind that
// draws as a boundary has no color.
var c4bColors = map[string]int{
	c4bPerson: 1, c4bSystem: 2, "container": 3, "component": 4, "infrastructureNode": 5, c4bGroup: 0, c4bNode: 0,
}

// c4bCapital matches a capital in the keyword of a kind of element.
var c4bCapital = regexp.MustCompile(`[A-Z]`)

// c4bName returns the name of a kind of element, as a type line and the
// legend draw it, such as Software System for softwareSystem.
func c4bName(kind string) string {
	s := c4bCapital.ReplaceAllString(kind, " $0")
	return strings.ToUpper(s[:1]) + s[1:]
}

// c4bViews are the kinds of the diagram after the keyword.
var c4bViews = []string{"context", "container", "component", "dynamic", "deployment"}

// The arrows of a relation.
const (
	c4bRight = "-->"
	c4bLeft  = "<--"
	c4bBoth  = "<-->"
	c4bLine  = "---"
)

// c4bTokenRE matches a token at the start of a text: a string, an arrow, a
// tag, a color, a word or a mark. A word is letters, digits and _ with
// single hyphens in it.
var c4bTokenRE = regexp.MustCompile(`^(?:("(?:[^"\\]|\\.)*"|'(?:[^'\\]|\\.)*')|(<-->|-->|<--|---)|(:::\w+(?:-\w+)*)|(#\w+|(?:rgba?|hsla?)\([^()]*\))|(\w+(?:-\w+)*)|([:,{}]))`)

// The types of a token, the groups of c4bTokenRE.
const (
	c4bString = iota + 1
	c4bArrow
	c4bTag
	c4bColor
	c4bWord
	c4bMark
)

// c4bToken is a token of a line of a c4-beta diagram.
type c4bToken struct {
	typ  int
	text string
}

// c4bElement is an element of a c4-beta diagram. An element with elements
// in it, a group and a deployment node draw as a boundary.
type c4bElement struct {
	kind, id, name, descr, tech, instances string
	tags                                   []string
	parent                                 *c4bElement
	children                               int
	line                                   int
}

// boundary reports whether an element draws as a box around others.
func (e *c4bElement) boundary() bool {
	return e.children > 0 || e.kind == c4bGroup || e.kind == c4bNode
}

// external reports whether an element has the tag external, which draws it
// gray.
func (e *c4bElement) external() bool {
	return slices.Contains(e.tags, c4bExternal)
}

// c4bRelation is a relation of a c4-beta diagram.
type c4bRelation struct {
	from, to, arrow, step, descr, tech string
	tags                               []string
	line                               int
}

// c4bReader reads a c4-beta diagram.
type c4bReader struct {
	d      *Diagram
	issues *graph.Issues
	line   int

	view, title string
	direction   string
	legend      bool
	acc         []string
	elems       []*c4bElement
	byID        map[string]*c4bElement
	stack       []*c4bElement
	rels        []*c4bRelation
	// styles holds the style of each tag and of each kind, and shapes the
	// targets that draw as a cylinder.
	styles map[string]map[string]string
	shapes map[string]string
	order  []string

	// The settings of the section c4beta.
	hidden      []string
	types       bool
	wrap, pwrap float64
	m           faceMeasurer
}

// c4betaGraph reads a c4-beta diagram of Mermaid 13 into a graph.
func c4betaGraph(d *Diagram, strict bool) (*graph.Graph, vega.Report, error) {
	r := &c4bReader{
		d: d, issues: &graph.Issues{Strict: strict}, direction: graph.TB, legend: true, title: d.Title, types: true,
		byID: map[string]*c4bElement{}, styles: map[string]map[string]string{}, shapes: map[string]string{}, m: d.estimate(),
	}
	g := &graph.Graph{Directed: true}
	err := r.config(g)
	if err == nil {
		err = r.parse()
	}
	if err == nil {
		err = r.build(g)
	}
	return g, r.issues.Report, err
}

func (r *c4bReader) add(format string, args ...any) error {
	return r.issues.Add(fmt.Sprintf("line %d", r.line), format, args...)
}

func (r *c4bReader) errorf(format string, args ...any) error {
	return fmt.Errorf("line %d: %s: %w", r.line, fmt.Sprintf(format, args...), ErrSyntax)
}

// c4bSettings are the settings of the section c4beta that zuzu reads, and
// c4bShared those that c4-beta reads from the section c4.
var (
	c4bSettings = []string{"diagramPadding", "showStereotypes", "hideStereotypes", "personWrappingWidth"}
	c4bShared   = []string{"width", "c4ShapePadding", "wrap"}
)

// config reads the settings. Every other setting of the section c4 is for
// the old syntax, and changes nothing here.
func (r *c4bReader) config(g *graph.Graph) error {
	cfg := r.d.Config
	sec, _ := cfg["c4beta"].(map[string]any)
	old, _ := cfg["c4"].(map[string]any)
	for _, k := range slices.Sorted(maps.Keys(cfg)) {
		if topSpacing(k) || k == "c4" {
			continue
		}
		if ok, err := lookSetting(r.issues, r.d.Kind, k, cfg[k]); ok || err != nil {
			if err != nil {
				return err
			}
			continue
		}
		var read []string
		if k == "c4beta" {
			read = c4bSettings
		}
		if err := graphSection(r.issues, r.d.Kind, k, cfg[k], read...); err != nil {
			return err
		}
	}
	// number reads a setting of the section c4beta or c4.
	number := func(m map[string]any, section, key string, def, least float64) (float64, error) {
		if m[key] == nil {
			return def, nil
		}
		if n, ok := configNumber(m, key); ok && n >= 0 {
			return max(n, least), nil
		}
		return def, r.issues.Add("config", "the setting %s.%s: %v", section, key, m[key])
	}
	width, err := number(old, "c4", c4bShared[0], 216, 0)
	if err != nil {
		return err
	}
	pad, err := number(old, "c4", c4bShared[1], 20, 0)
	if err != nil {
		return err
	}
	r.wrap = max(width-2*pad, 32)
	if r.pwrap, err = number(sec, "c4beta", "personWrappingWidth", r.wrap, 32); err != nil {
		return err
	}
	if cfg["wrap"] == false || old[c4bShared[2]] == false {
		r.wrap, r.pwrap = 0, 0
	}
	if sec["diagramPadding"] != nil {
		p, err := number(sec, "c4beta", "diagramPadding", 8, 0)
		if err != nil {
			return err
		}
		g.Padding = &p
	}
	if v := sec["showStereotypes"]; v != nil {
		on, ok := v.(bool)
		if !ok {
			if err := r.issues.Add("config", "the setting c4beta.showStereotypes: %v", v); err != nil {
				return err
			}
		}
		r.types = on || !ok
	}
	if v := sec["hideStereotypes"]; v != nil {
		list, ok := v.([]any)
		if !ok {
			return r.issues.Add("config", "the setting c4beta.hideStereotypes: %v", v)
		}
		for _, k := range list {
			if s, ok := k.(string); ok {
				r.hidden = append(r.hidden, s)
			}
		}
	}
	return nil
}

// tokens splits a line into its tokens. A comment ends the line.
func (r *c4bReader) tokens(s string) ([]c4bToken, error) {
	var out []c4bToken
	for {
		s = strings.TrimLeft(s, " \t")
		if s == "" || strings.HasPrefix(s, "%%") {
			return out, nil
		}
		m := c4bTokenRE.FindStringSubmatchIndex(s)
		if m == nil {
			return nil, r.errorf("%q in a c4-beta diagram", s)
		}
		for typ := c4bString; typ <= c4bMark; typ++ {
			if m[2*typ] >= 0 {
				out = append(out, c4bToken{typ, s[:m[1]]})
			}
		}
		s = s[m[1]:]
	}
}

// c4bEscapeRE matches a character after a backslash in a string.
var c4bEscapeRE = regexp.MustCompile(`\\.`)

// c4bText returns the text of a string as the source of a label. A
// backslash keeps the next character, and \n starts a new line.
func c4bText(s string) string {
	return c4bEscapeRE.ReplaceAllStringFunc(s[1:len(s)-1], func(e string) string {
		switch e[1] {
		case 'n':
			return "\n"
		case '\\':
			return "&#92;"
		}
		return e[1:]
	})
}

// c4bWordAt returns the first word of a line, for the statements that run
// to the end of the line.
var c4bWordAt = regexp.MustCompile(`^\w+(?:-\w+)*`)

// parse reads the lines of the body. A statement stands on one line.
func (r *c4bReader) parse() error {
	r.line = r.d.N
	head, err := r.tokens(r.d.Header)
	if err != nil {
		return err
	}
	r.view = c4bViews[0]
	if len(head) > 0 {
		r.view = head[0].text
	}
	if len(head) > 1 || !slices.Contains(c4bViews, r.view) {
		return r.errorf("the kind %q of a c4-beta diagram, which is not %s", r.d.Header, strings.Join(c4bViews, ", "))
	}
	lines := r.d.Lines
	for i := 0; i < len(lines); i++ {
		r.line = lines[i].N
		t := lines[i].Text
		if accRE.MatchString(t) {
			s, n, ok := ganttAccText(lines, i)
			if !ok {
				return r.errorf("an accDescr with no end brace")
			}
			s, _, _ = strings.Cut(s, "%%")
			r.acc, i = append(r.acc, strings.TrimSpace(s)), n
			continue
		}
		if c4bWordAt.FindString(t) == "title" {
			if len(r.stack) > 0 {
				return r.errorf("a title in the element %s", r.stack[len(r.stack)-1].id)
			}
			t, _, _ = strings.Cut(t[len("title"):], "%%")
			r.title = strings.TrimSpace(t)
			continue
		}
		toks, err := r.tokens(t)
		if err != nil {
			if c4bWordAt.FindString(t) == c4bStyle {
				// As in Mermaid, a style with a value that does not read
				// draws nothing.
				if err := r.add("the statement %q", t); err != nil {
					return err
				}
				continue
			}
			return err
		}
		if err := r.stmt(t, toks); err != nil {
			return err
		}
	}
	if n := len(r.stack); n > 0 {
		r.line = r.stack[n-1].line
		return r.errorf("the element %s has no end brace", r.stack[n-1].id)
	}
	return nil
}

// stmt reads a statement from its tokens.
func (r *c4bReader) stmt(src string, t []c4bToken) error {
	is := func(i, typ int) bool { return i < len(t) && t[i].typ == typ }
	bad := func() error { return r.errorf("the statement %q", src) }
	if t[0].text == "}" {
		if len(t) > 1 || len(r.stack) == 0 {
			return bad()
		}
		r.stack = r.stack[:len(r.stack)-1]
		return nil
	}
	word := t[0].text
	if !is(0, c4bWord) {
		return bad()
	}
	step := is(1, c4bMark) && t[1].text == ":" && strings.Trim(word, "0123456789") == ""
	if len(r.stack) == 0 && (step || is(1, c4bArrow)) {
		return r.relation(t, step, bad)
	}
	if len(r.stack) == 0 {
		switch word {
		case c4bDirection:
			if len(t) != 2 || !slices.Contains([]string{graph.TB, graph.BT, graph.LR, graph.RL}, t[1].text) {
				return bad()
			}
			r.direction = t[1].text
			return nil
		case c4bLegend:
			if len(t) != 2 || t[1].text != "on" && t[1].text != "off" {
				return bad()
			}
			r.legend = t[1].text == "on"
			return nil
		case c4bStyle:
			return r.style(src, t)
		}
	}
	if _, ok := c4bColors[word]; !ok {
		return bad()
	}
	return r.element(t, bad)
}

// reserved reports whether a word is a keyword that cannot be an id.
func (r *c4bReader) reserved(word string) bool {
	switch word {
	case "title", "accTitle", "accDescr", c4bDirection, c4bLegend, c4bStyle:
		return true
	}
	return false
}

// element reads an element: its kind, its id, its name, its description,
// its technology, its instances, its tags and the brace of its body.
func (r *c4bReader) element(t []c4bToken, bad func() error) error {
	e := &c4bElement{kind: t[0].text, line: r.line}
	i := 1
	is := func(typ int) bool { return i < len(t) && t[i].typ == typ }
	if !is(c4bWord) || r.reserved(t[i].text) {
		return bad()
	}
	e.id = t[i].text
	i++
	if !is(c4bString) {
		return bad()
	}
	for _, dst := range []*string{&e.name, &e.descr, &e.tech} {
		if is(c4bString) {
			*dst = c4bText(t[i].text)
			i++
		}
	}
	if is(c4bWord) && t[i].text == "instances" {
		if i++; !is(c4bString) {
			return bad()
		}
		e.instances = c4bText(t[i].text)
		i++
	}
	for ; is(c4bTag); i++ {
		e.tags = append(e.tags, t[i].text[3:])
	}
	open, closed := false, false
	if is(c4bMark) && t[i].text == "{" {
		i, open = i+1, true
		if is(c4bMark) && t[i].text == "}" {
			i, closed = i+1, true
		}
	}
	if i != len(t) {
		return bad()
	}
	if o := r.byID[e.id]; o != nil {
		return r.errorf("the id %s, which line %d gives to another element", e.id, o.line)
	}
	if e.tech != "" && (e.kind == c4bPerson || e.kind == c4bSystem) {
		if err := r.add("the technology of %s, which is a %s", e.id, e.kind); err != nil {
			return err
		}
		e.tech = ""
	}
	if e.instances != "" && e.kind != c4bNode {
		if err := r.add("the instances of %s, which is not a deploymentNode", e.id); err != nil {
			return err
		}
		e.instances = ""
	}
	if n := len(r.stack); n > 0 {
		e.parent = r.stack[n-1]
		e.parent.children++
	}
	r.elems, r.byID[e.id] = append(r.elems, e), e
	if open && !closed {
		r.stack = append(r.stack, e)
	}
	return nil
}

// relation reads a relation: its step, its two ends, its description, its
// technology and its tags.
func (r *c4bReader) relation(t []c4bToken, step bool, bad func() error) error {
	l := &c4bRelation{line: r.line}
	if step {
		if r.view == "dynamic" {
			l.step = t[0].text
		} else if err := r.add("the step %s outside a dynamic diagram", t[0].text); err != nil {
			return err
		}
		t = t[2:]
	}
	if len(t) < 3 || t[0].typ != c4bWord || t[1].typ != c4bArrow || t[2].typ != c4bWord || r.reserved(t[0].text) || r.reserved(t[2].text) {
		return bad()
	}
	l.from, l.arrow, l.to = t[0].text, t[1].text, t[2].text
	i := 3
	is := func(typ int) bool { return i < len(t) && t[i].typ == typ }
	if is(c4bMark) && t[i].text == ":" {
		if i++; !is(c4bString) {
			return bad()
		}
		for _, dst := range []*string{&l.descr, &l.tech} {
			if is(c4bString) {
				*dst = c4bText(t[i].text)
				i++
			}
		}
	}
	for ; is(c4bTag); i++ {
		l.tags = append(l.tags, t[i].text[3:])
	}
	if i != len(t) {
		return bad()
	}
	r.rels = append(r.rels, l)
	return nil
}

// style reads the style of a tag or of a kind of element.
func (r *c4bReader) style(src string, t []c4bToken) error {
	if len(t) < 5 || t[1].typ != c4bWord || r.reserved(t[1].text) {
		return r.errorf("the statement %q", src)
	}
	target := t[1].text
	st := r.styles[target]
	if st == nil {
		st = map[string]string{}
		r.styles[target] = st
		r.order = append(r.order, target)
	}
	for i := 2; i < len(t); i += 4 {
		if i+2 >= len(t) || t[i].typ != c4bWord || t[i+1].text != ":" || t[i+2].typ != c4bWord && t[i+2].typ != c4bColor ||
			i+3 < len(t) && (t[i+3].text != "," || i+4 >= len(t)) {
			return r.errorf("the statement %q", src)
		}
		k, v := t[i].text, t[i+2].text
		ok := false
		switch k {
		case "fill", "stroke", "color":
			if v == "currentColor" {
				// The color of the text around it is the color of the
				// theme here.
				ok = true
				break
			}
			var c color.RGBA
			if c, ok = color.Parse(v); ok {
				st[k] = c.String()
				if k == "fill" {
					st["fillOpacity"] = "1"
				}
			}
		case "line":
			dash, found := map[string]string{"solid": "", "dashed": dashed, "dotted": "1.5,3"}[v]
			if ok = found; ok {
				st["strokeDash"] = dash
			}
		case "shape":
			if ok = v == "cylinder"; ok {
				r.shapes[target] = v
			}
		}
		if !ok {
			if err := r.add("the style %s:%s", k, v); err != nil {
				return err
			}
		}
	}
	return nil
}

// styleOf returns the style of an element or a relation: the style of its
// kind, then the style of each of its tags in their order, and its shape.
func (r *c4bReader) styleOf(kind string, tags []string) (map[string]string, string) {
	st, shape := map[string]string{}, ""
	for _, t := range append([]string{kind}, tags...) {
		maps.Copy(st, r.styles[t])
		if s := r.shapes[t]; s != "" {
			shape = s
		}
	}
	return st, shape
}

// withStyle returns a label that markup reads, with a style over all of it.
func (m labelMode) withStyle(src string, st runStyle) string {
	var b strings.Builder
	b.WriteRune(markBase + rune(st))
	for _, c := range m.markup(src, false) {
		if isMark(c) {
			c |= rune(st)
		}
		b.WriteRune(c)
	}
	b.WriteRune(markBase)
	return b.String()
}

// typeLine returns the line of the type of an element, such as
// [Container: Go], or empty when the config hides it and the element has no
// technology.
func (r *c4bReader) typeLine(e *c4bElement) string {
	name := c4bName(e.kind)
	if !r.types || slices.Contains(r.hidden, e.kind) || e.boundary() {
		name = ""
	}
	tech := r.d.labels().withStyle(e.tech, 0)
	var s string
	switch {
	case name != "" && e.tech != "":
		s = "[" + name + ": " + tech + "]"
	case name != "":
		s = "[" + name + "]"
	case e.tech != "":
		s = "[" + tech + "]"
	}
	if e.instances != "" {
		s = strings.TrimSpace(s + " x" + r.d.labels().withStyle(e.instances, 0))
	}
	return s
}

// label returns the label of an element: its name in bold, its type and its
// description.
func (r *c4bReader) label(e *c4bElement) string {
	parts := []string{r.d.labels().withStyle(e.name, styleBold)}
	if t := r.typeLine(e); t != "" {
		parts = append(parts, t)
	}
	if e.descr != "" {
		parts = append(parts, r.d.labels().withStyle(e.descr, 0))
	}
	return strings.Join(parts, "\n")
}

// wrapTitle breaks each line of the title of a boundary at its spaces, to
// lines that are not wider than limit. The title of a cluster does not wrap
// in the layout.
func (r *c4bReader) wrapTitle(s string, limit float64) string {
	if !(limit > 0) {
		return s
	}
	var out []string
	for l := range strings.SplitSeq(s, "\n") {
		cur := ""
		for w := range strings.SplitSeq(l, " ") {
			next := w
			if cur != "" {
				next = cur + " " + w
			}
			if cur != "" && r.m.Width(text.Font{Size: wrapSize, Weight: boldWeight}, next) > limit {
				out, cur = append(out, cur), w
				continue
			}
			cur = next
		}
		out = append(out, cur)
	}
	return strings.Join(out, "\n")
}

// build makes the graph.
func (r *c4bReader) build(g *graph.Graph) error {
	g.Direction, g.Title, g.Description = r.direction, r.title, describe(r.d, r.acc...)
	for _, e := range r.elems {
		parent := ""
		if e.parent != nil {
			parent = e.parent.id
		}
		st, shape := r.styleOf(e.kind, e.tags)
		if e.boundary() {
			c := &graph.Cluster{ID: e.id, Label: r.wrapTitle(r.label(e), scaleWrap(c4bKind, "", max(r.wrap, 0)*1.5)), Parent: parent, Style: st}
			if _, ok := st["strokeDash"]; !ok && e.kind != c4bNode {
				st["strokeDash"] = dashed
			}
			// Only the name is bold.
			st["fontWeight"] = "normal"
			g.Clusters = append(g.Clusters, c)
			if e.children == 0 {
				// A node that draws nothing holds an empty boundary open.
				g.Nodes = append(g.Nodes, &graph.Node{
					ID: e.id + "\x00", Cluster: e.id, NoLabel: true, Shape: "rect", Width: 80, Height: 16,
					Style: map[string]string{"fill": "transparent", "stroke": "transparent"},
				})
			}
			continue
		}
		n := &graph.Node{ID: e.id, Label: r.label(e), Shape: "rounded", Cluster: parent, Style: st, Wrap: scaleWrap(c4bKind, "", r.wrap)}
		n.MinLabelWidth = scaleWrap(c4bKind, "", mermaidMinNodeWidth)
		if e.kind == c4bPerson {
			n.Shape, n.Wrap = "person", scaleWrap(c4bKind, "", r.pwrap)
		}
		if shape != "" {
			n.Shape = shape
		}
		if n.Muted = e.external(); !n.Muted {
			n.Category = c4bColors[e.kind]
		}
		g.Nodes = append(g.Nodes, n)
	}
	for _, l := range r.rels {
		r.line = l.line
		for _, id := range []string{l.from, l.to} {
			if r.byID[id] == nil {
				return r.errorf("the relation names %s, which is not an element", id)
			}
		}
		e := &graph.Edge{Source: l.from, Target: l.to, Wrap: scaleWrap(c4bKind, "", edgeWrap)}
		e.Style, _ = r.styleOf("", l.tags)
		delete(e.Style, "fill")
		delete(e.Style, "fillOpacity")
		switch l.arrow {
		case c4bLeft:
			e.Source, e.Target = l.to, l.from
		case c4bBoth:
			e.Tail = "normal"
		case c4bLine:
			e.Head = "none"
		}
		var parts []string
		if l.descr != "" {
			parts = append(parts, r.d.labels().withStyle(l.descr, 0))
		}
		if l.step != "" {
			parts = []string{strings.TrimSpace(l.step + ". " + strings.Join(parts, ""))}
		}
		if l.tech != "" {
			parts = append(parts, string(markBase+rune(styleItalic))+"["+r.d.labels().withStyle(l.tech, styleItalic)+string(markBase+rune(styleItalic))+"]"+string(markBase))
		}
		e.Label = strings.Join(parts, "\n")
		g.Edges = append(g.Edges, e)
	}
	if r.legend {
		g.Legend = r.legendRows()
	}
	return nil
}

// legendRows returns the rows of the legend: each kind of element that
// draws as a shape, in the order in which each first appears, and each tag
// that an element or a relation has and whose style has a color.
func (r *c4bReader) legendRows() []graph.LegendRow {
	var rows []graph.LegendRow
	seen, used := map[string]bool{}, map[string]bool{}
	for _, e := range r.elems {
		for _, t := range e.tags {
			used[t] = true
		}
		if e.boundary() {
			continue
		}
		row := graph.LegendRow{Label: c4bName(e.kind), Category: c4bColors[e.kind], Style: r.styles[e.kind]}
		if e.external() {
			row.Label, row.Muted, row.Category = "External "+row.Label, true, 0
		}
		if !seen[row.Label] {
			seen[row.Label] = true
			rows = append(rows, row)
		}
	}
	for _, l := range r.rels {
		for _, t := range l.tags {
			used[t] = true
		}
	}
	for _, t := range r.order {
		st := r.styles[t]
		if _, kind := c4bColors[t]; kind || !used[t] || st["fill"] == "" && st["stroke"] == "" {
			continue
		}
		rows = append(rows, graph.LegendRow{Label: t, Style: st})
	}
	return rows
}
