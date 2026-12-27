package mermaid

import (
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/xo/zuzu/graph"
	"github.com/xo/zuzu/vega"
)

// stateDiagram reads the body of a state diagram, stateDiagram or
// stateDiagram-v2, into a graph. A composite state is a cluster, and each
// region of a concurrent composite state is a cluster inside it.
type stateDiagram struct {
	d      *Diagram
	g      *graph.Graph
	issues *graph.Issues
	// states holds each simple state by its id, and composites each
	// composite state.
	states     map[string]*state
	composites map[string]*graph.Cluster
	// clicks are the statements click, which finish applies.
	clicks []click
	// descs holds the descriptions of each state, simple or composite.
	descs map[string][]string
	notes []*stateNote
	// order holds the ids of the states, the composite states, the
	// regions and the notes in the order in which Mermaid gives them to
	// its layouts: each where a line first names it.
	order []string
	// classes, nodeClasses and nodeStyles are the classes and the styles,
	// as in a flowchart.
	classes     map[string]map[string]string
	nodeClasses map[string][]string
	nodeStyles  map[string]map[string]string
	scopes      []*scope
	regions     int
	line        int
	acc         []string
	// wrap is the width at which the label of a state wraps, and minLabel
	// the least width of the label of a state or a note, or 0 for none,
	// in the pixels of zuzu.
	wrap, minLabel float64
}

// state is a simple state: its node and its kind, which is empty, start,
// end, choice, fork or join.
type state struct {
	node *graph.Node
	kind string
}

// stateNote is a note of a state. edge is the number of the transitions
// before its line, where its edge goes among them, as in Mermaid.
type stateNote struct {
	of, text string
	left     bool
	edge     int
}

// scope is the root, a composite state or a region: each has its own
// start and end.
type scope struct {
	// name names the start, name_start, and the end, name_end.
	name string
	// cluster is the cluster of the states of the scope, or empty for the
	// root.
	cluster string
	// region is true for a region of a concurrent composite state.
	region bool
}

// The patterns of a line that starts with state, after the word state:
// "Text" as id, id <<kind>> or id [[kind]], and id {. stateWords matches
// two words before a brace, which Mermaid does not read. noteRE matches a
// note of a state, and accRE the text of accTitle or accDescr.
var (
	stateDescAs = regexp.MustCompile(`^"([^"]*)"\s+as\s+([^{]*?)(\s*\{)?$`)
	stateKind   = regexp.MustCompile(`^(\S+?)\s*(?:<<(\w+)>>|\[\[(\w+)\]\])$`)
	stateOpen   = regexp.MustCompile(`^(\S+?)\s*\{$`)
	stateWords  = regexp.MustCompile(`^\w+\s+\w+.*?\{`)
	noteRE      = regexp.MustCompile(`^note\s+(left|right)\s+of\s+([^\s:]+)\s*(?::\s*(.*))?$`)
	accRE       = regexp.MustCompile(`^acc(?:Title\s*:|Descr\s*[:{])`)
)

// pseudo is the start or the end of a scope in a transition.
const pseudo = "[*]"

// stateGraph reads a state diagram into a graph.
func stateGraph(d *Diagram, strict bool) (*graph.Graph, vega.Report, error) {
	s := &stateDiagram{
		// Mermaid 12.3 gives TB to each composite state with no direction
		// of its own, which zuzu.dagre reads.
		d: d, g: &graph.Graph{Directed: true, Direction: graph.TB, Title: d.Title, ClusterDirection: graph.TB}, issues: &graph.Issues{Strict: strict},
		states: map[string]*state{}, composites: map[string]*graph.Cluster{}, descs: map[string][]string{},
		classes: map[string]map[string]string{}, nodeClasses: map[string][]string{}, nodeStyles: map[string]map[string]string{},
		scopes: []*scope{{name: "root"}},
	}
	if err := s.config(); err != nil {
		return nil, s.issues.Report, err
	}
	if err := s.parse(); err != nil {
		return nil, s.issues.Report, err
	}
	// Mermaid wraps the label of a state, of a note and of a transition. A
	// state with more descriptions is a record, and does not wrap.
	wrapGraph(d, s.g, s.wrap)
	// A composite state draws with a band for its title, as in Mermaid.
	// In a color theme, each takes the color of the hash of its id (D54,
	// D56).
	var composites []*graph.Cluster
	for _, c := range s.g.Clusters {
		if s.composites[c.ID] == c {
			c.Shape = graph.ClusterState
			composites = append(composites, c)
		}
	}
	if slices.Contains(colorThemes, themeName(d)) {
		panelColors(composites)
	}
	s.pointColors()
	return s.g, s.issues.Report, nil
}

// pointColors gives each start of the diagram the color of the one state
// that it points to, and each end the color of the one state that ends in
// it: the stroke of the style of the state, or else its fill, or else its
// color, which is the color of a composite state. A start that points to
// more than one state, and an end that more than one state ends in, keeps
// the color of a node (D55).
func (s *stateDiagram) pointColors() {
	neighbors := map[*state][]string{}
	for _, e := range s.g.Edges {
		if st, ok := s.states[e.Source]; ok && st.kind == "start" && !slices.Contains(neighbors[st], e.Target) {
			neighbors[st] = append(neighbors[st], e.Target)
		}
		if st, ok := s.states[e.Target]; ok && st.kind == "end" && !slices.Contains(neighbors[st], e.Source) {
			neighbors[st] = append(neighbors[st], e.Source)
		}
	}
	for st, ids := range neighbors {
		if len(ids) != 1 {
			continue
		}
		var style map[string]string
		category := 0
		switch c, n := s.composites[ids[0]], s.states[ids[0]]; {
		case c != nil:
			style, category = c.Style, c.Category
		case n != nil:
			style, category = n.node.Style, n.node.Category
		}
		color := style["stroke"]
		if color == "" {
			color = style["fill"]
		}
		switch {
		case color != "":
			st.node.Style["stroke"] = color
		case category > 0:
			st.node.Category = category
		}
	}
}

func (s *stateDiagram) add(format string, args ...any) error {
	return s.issues.Add(fmt.Sprintf("line %d", s.line), format, args...)
}

func (s *stateDiagram) errorf(format string, args ...any) error {
	return fmt.Errorf("line %d: %s: %w", s.line, fmt.Sprintf(format, args...), ErrSyntax)
}

// config reads the config of the front matter and the directives. The
// settings of the section state set the spacing and the look of Mermaid,
// so each one is an issue, except wrappingWidth, minNodeWidth, nodeSpacing
// and rankSpacing.
func (s *stateDiagram) config() error {
	if err := sectionConfig(s.d, s.issues, "state", "wrappingWidth", "minNodeWidth", "nodeSpacing", "rankSpacing"); err != nil {
		return err
	}
	if err := stateSpacing(s.d, s.g, s.issues); err != nil {
		return err
	}
	var err error
	if s.wrap, err = wrapSetting(s.issues, s.d, nodeWrap, "state", "wrappingWidth"); err != nil {
		return err
	}
	s.minLabel, err = s.minNodeWidth()
	return err
}

// minNodeWidth reads state.minNodeWidth, the least width of the label of a
// state or a note in the pixels of Mermaid, 120 by default, and returns it
// in the pixels of zuzu, scaled as a wrap is. 0 turns it off. A value that
// is not a number of 0 or more is an issue, and the width keeps its
// default.
func (s *stateDiagram) minNodeWidth() (float64, error) {
	m, _ := s.d.Config["state"].(map[string]any)
	v := m["minNodeWidth"]
	if v == nil {
		return scaleWrap(s.d.Kind, "", mermaidMinNodeWidth), nil
	}
	n, isNum := configNumber(map[string]any{"v": v}, "v")
	if !isNum || n < 0 {
		return scaleWrap(s.d.Kind, "", mermaidMinNodeWidth), s.issues.Add("config", "the setting state.minNodeWidth: %v", v)
	}
	return scaleWrap(s.d.Kind, "", n), nil
}

// top returns the scope that holds the current line.
func (s *stateDiagram) top() *scope {
	return s.scopes[len(s.scopes)-1]
}

// dir returns the direction of the current scope: that of the innermost
// composite state with a direction, or else that of the diagram.
func (s *stateDiagram) dir() string {
	for i := len(s.scopes) - 1; i > 0; i-- {
		if c := s.composites[s.scopes[i].name]; c != nil && c.Direction != "" {
			return c.Direction
		}
	}
	return s.g.Direction
}

// parse reads the lines of the body.
func (s *stateDiagram) parse() error {
	lines := braces(s.d.Lines)
	for i := 0; i < len(lines); i++ {
		s.line = lines[i].N
		t := lines[i].Text
		if b := lines[i].block; b != nil {
			if s.ref(b.ID) == nil {
				return s.errorf("the diagram %s and a composite state with the same id", b.ID)
			}
			continue
		}
		if m := stateViewRE.FindStringSubmatch(t); m != nil {
			if err := s.view(m[1], m[2]); err != nil {
				return err
			}
			continue
		}
		switch {
		case accRE.MatchString(t):
			text, n, ok := ganttAccText(lines, i)
			if !ok {
				return s.errorf("an accDescr with no end brace")
			}
			i = n
			s.acc = append(s.acc, text)
			continue
		case strings.HasPrefix(t, "note "):
			n, err := s.note(lines, i)
			if err != nil {
				return err
			}
			i = n
			continue
		}
		if err := s.stmt(t, lines, i); err != nil {
			return err
		}
	}
	if len(s.scopes) > 1 {
		return fmt.Errorf("the composite state %s has no end brace: %w", s.top().name, ErrSyntax)
	}
	return s.finish()
}

// stateViewRE matches id@{ ... }, which folds a diagram in a state.
var stateViewRE = regexp.MustCompile(`^([^\s"@]+)@\{(.*)\}$`)

// view reads id@{ view: collapsed }, which folds the diagram in a state
// (D68). As in Mermaid 13, a state diagram reads no other property and no
// other id.
func (s *stateDiagram) view(id, body string) error {
	i := slices.IndexFunc(s.d.Blocks, func(b *Block) bool { return b.ID == id })
	m := inlineMap(body)
	v, ok := m["view"]
	if i < 0 || !ok || len(m) != 1 {
		return s.errorf("the properties of %s, which can only fold a diagram in a state", id)
	}
	s.d.Blocks[i].Folded = v == "collapsed"
	return nil
}

// braces joins a line that starts with state to a brace at the start of
// the next line, so that state id, and { on the line after it, open a
// composite state, as in Mermaid. A blank line between them is not
// allowed. The text after the brace stays a line of its own.
func braces(lines []Line) []Line {
	var out []Line
	for i := 0; i < len(lines); i++ {
		l := lines[i]
		if i+1 < len(lines) && lines[i+1].N == l.N+1 && strings.HasPrefix(lines[i+1].Text, "{") &&
			strings.HasPrefix(l.Text, "state ") && !strings.HasSuffix(l.Text, "{") && !stateKind.MatchString(strings.TrimSpace(l.Text[6:])) {
			l.Text += " {"
			i++
			if rest := strings.TrimSpace(lines[i].Text[1:]); rest != "" {
				out = append(out, l)
				l = Line{Text: rest, N: lines[i].N, Indent: lines[i].Indent}
			}
		}
		out = append(out, l)
	}
	return out
}

// stmt reads one statement.
func (s *stateDiagram) stmt(t string, lines []Line, i int) error {
	word, rest, _ := strings.Cut(t, " ")
	rest = strings.TrimSpace(rest)
	switch {
	case t == "}":
		return s.close()
	case t == "--":
		return s.region()
	case word == "state":
		return s.declare(rest, lines, i)
	case word == "direction":
		dir, err := direction(rest)
		if err != nil {
			return fmt.Errorf("line %d: %w", s.line, err)
		}
		if len(s.scopes) == 1 {
			s.g.Direction = dir
			return nil
		}
		for j := len(s.scopes) - 1; j > 0; j-- {
			if c := s.composites[s.scopes[j].name]; c != nil {
				c.Direction = dir
				break
			}
		}
		return nil
	case word == "classDef":
		names, def, _ := strings.Cut(rest, " ")
		st, err := css(def, s.add)
		if err != nil {
			return err
		}
		for n := range strings.SplitSeq(names, ",") {
			s.classes[strings.TrimSpace(n)] = st
		}
		return nil
	case word == "class":
		f := strings.Fields(rest)
		if len(f) < 2 {
			return s.errorf("a class with no name")
		}
		// The class goes to the state of each id, by its id, when
		// another line names the state. As in Mermaid, a class makes no
		// state of its own, so class end x draws no state end.
		for id := range strings.SplitSeq(strings.Join(f[:len(f)-1], ""), ",") {
			if id = strings.TrimSpace(id); id != "" {
				s.nodeClasses[id] = append(s.nodeClasses[id], f[len(f)-1])
			}
		}
		return nil
	case word == "style":
		ids, def, _ := strings.Cut(rest, " ")
		st, err := css(def, s.add)
		if err != nil {
			return err
		}
		for id := range strings.SplitSeq(ids, ",") {
			id = strings.TrimSpace(id)
			s.ref(id)
			if s.nodeStyles[id] == nil {
				s.nodeStyles[id] = map[string]string{}
			}
			maps.Copy(s.nodeStyles[id], st)
		}
		return nil
	case t == "hide empty description":
		// Mermaid reads this line of the first version of the state
		// diagram and draws nothing for it.
		return nil
	case word == "scale":
		return s.add("the scale of a state diagram")
	case word == "click":
		c, err := parseClick(s.d.labels(), word, rest, s.line)
		if err != nil {
			return fmt.Errorf("line %d: %w", s.line, err)
		}
		s.clicks = append(s.clicks, c)
		return nil
	}
	if a, b, ok := strings.Cut(t, "-->"); ok {
		return s.transition(a, b)
	}
	id, cls, desc := s.split(t)
	if id == "" || id == pseudo {
		return s.errorf("%q is not a statement", t)
	}
	s.ref(id)
	s.class(id, cls)
	if desc != "" {
		s.descs[id] = append(s.descs[id], s.d.labels().markdownLabel(desc))
	}
	return nil
}

// split reads an id with an optional class and description: id,
// id:::class or id : description.
func (s *stateDiagram) split(t string) (id, cls, desc string) {
	head, desc, _ := strings.Cut(strings.Replace(t, ":::", "\x00", 1), ":")
	head, cls, _ = strings.Cut(head, "\x00")
	id = strings.TrimSpace(head)
	if strings.ContainsAny(id, " \t\"{}<>[]") && id != pseudo {
		return "", "", ""
	}
	return id, strings.TrimSpace(cls), strings.TrimSpace(desc)
}

// class adds a class to a state, for id:::class.
func (s *stateDiagram) class(id, cls string) {
	if cls != "" {
		s.nodeClasses[id] = append(s.nodeClasses[id], cls)
	}
}

// ref returns the state of an id, made in the current scope when it is
// new. A composite state has no state, and ref returns nil for it.
func (s *stateDiagram) ref(id string) *state {
	if _, ok := s.composites[id]; ok {
		return nil
	}
	if st, ok := s.states[id]; ok {
		return st
	}
	n := &graph.Node{ID: id, Label: id, Shape: "rounded", Cluster: s.top().cluster, Style: map[string]string{}}
	st := &state{node: n}
	s.states[id] = st
	s.g.Nodes = append(s.g.Nodes, n)
	s.seen(id)
	return st
}

// seen adds an id to the order of the layout, unless it is there.
func (s *stateDiagram) seen(id string) {
	if !slices.Contains(s.order, id) {
		s.order = append(s.order, id)
	}
}

// end returns the id of the start or the end of the current scope, made
// when it is new: a filled circle and a bullseye of 14 pixels.
func (s *stateDiagram) end(kind string) string {
	sc := s.top()
	id := sc.name + "_" + kind
	if _, ok := s.states[id]; ok {
		return id
	}
	shape := "point"
	if kind == "end" {
		shape = "bullseye"
	}
	n := &graph.Node{ID: id, Shape: shape, Cluster: sc.cluster, Width: 14, Height: 14,
		Solid: true, Style: map[string]string{"strokeWidth": "0"}}
	s.states[id] = &state{node: n, kind: kind}
	s.g.Nodes = append(s.g.Nodes, n)
	s.seen(id)
	return id
}

// transition reads a --> b, with an optional label after a colon.
func (s *stateDiagram) transition(a, b string) error {
	from, fromCls, _ := s.split(strings.TrimSpace(a))
	to, toCls, text := s.split(strings.TrimSpace(b))
	if from == "" || to == "" {
		return s.errorf("the transition %q", a+"-->"+b)
	}
	if from == pseudo {
		from = s.end("start")
	} else {
		s.ref(from)
		s.class(from, fromCls)
	}
	if to == pseudo {
		to = s.end("end")
	} else {
		s.ref(to)
		s.class(to, toCls)
	}
	s.g.Edges = append(s.g.Edges, &graph.Edge{Source: from, Target: to, Label: s.d.labels().markdownLabel(text), Style: map[string]string{}})
	return nil
}

// declare reads a line that starts with state: state "Text" as id, state
// id <<choice>>, state id [[fork]], or state id { to open a composite
// state. In state "Text" as id: more, more is a second description, as in
// Mermaid.
func (s *stateDiagram) declare(rest string, lines []Line, i int) error {
	if m := stateDescAs.FindStringSubmatch(rest); m != nil {
		if m[3] != "" {
			id := strings.TrimSpace(m[2])
			s.descs[id] = append(s.descs[id], s.d.labels().markdownLabel(m[1]))
			return s.open(id, lines, i)
		}
		// A colon after the id starts a second description, up to the
		// next colon, as in Mermaid. The description can be empty, and
		// Mermaid reads id:::class here as an empty description, with no
		// class.
		parts := strings.Split(m[2], ":")
		id := strings.TrimSpace(parts[0])
		if id == "" || strings.ContainsAny(id, " \t\"") {
			return s.errorf("the state %q", rest)
		}
		s.descs[id] = append(s.descs[id], s.d.labels().markdownLabel(m[1]))
		if len(parts) > 1 {
			s.descs[id] = append(s.descs[id], s.d.labels().markdownLabel(parts[1]))
		}
		s.ref(id)
		return nil
	}
	if m := stateKind.FindStringSubmatch(rest); m != nil {
		kind := m[2] + m[3]
		switch kind {
		case "choice", "fork", "join":
		default:
			// Mermaid reads another kind, such as <<history>>, and makes
			// no state for it. The state draws when a transition or
			// another line names it.
			return nil
		}
		st := s.ref(m[1])
		if st == nil {
			return s.errorf("the composite state %s as a %s", m[1], kind)
		}
		// A choice, a fork and a join draw no text.
		st.kind, st.node.Label = kind, ""
		if kind == "choice" {
			st.node.Shape, st.node.Width, st.node.Height = "diamond", 28, 28
			return nil
		}
		st.node.Shape, st.node.Width, st.node.Height = "bar", 70, 10
		if d := s.dir(); d == graph.LR || d == graph.RL {
			st.node.Width, st.node.Height = 10, 70
		}
		st.node.Solid = true
		return nil
	}
	if m := stateOpen.FindStringSubmatch(rest); m != nil {
		return s.open(m[1], lines, i)
	}
	if strings.HasPrefix(rest, `"`) || stateWords.MatchString(rest) || strings.Contains(rest, "{") {
		return s.errorf("the state %q", rest)
	}
	// Mermaid reads the words of state id, with no brace, and draws
	// nothing for them: state id : text adds no description, and
	// state id <<kind>> in HTML entities draws a plain state. The state
	// draws when a transition or another line names it.
	return nil
}

// open opens a composite state at the line i. A state of the same id that
// a line before named becomes the composite state. When a line of two
// hyphens splits its body, each part is a region, a cluster inside it.
func (s *stateDiagram) open(id string, lines []Line, i int) error {
	if _, ok := s.composites[id]; !ok {
		c := &graph.Cluster{ID: id, Label: id, Parent: s.top().cluster, Style: map[string]string{}}
		if st, ok := s.states[id]; ok {
			if st.kind != "" {
				return s.errorf("the %s %s as a composite state", st.kind, id)
			}
			s.g.Nodes = slices.DeleteFunc(s.g.Nodes, func(n *graph.Node) bool { return n == st.node })
			delete(s.states, id)
		}
		s.composites[id] = c
		s.g.Clusters = append(s.g.Clusters, c)
		// A state that a line named before keeps its place in the order.
		s.seen(id)
	}
	s.scopes = append(s.scopes, &scope{name: id, cluster: id})
	if regions(lines, i) {
		s.openRegion(id)
	}
	return nil
}

// regions reports whether a line of two hyphens splits the body of the
// composite state that opens at the line i.
func regions(lines []Line, i int) bool {
	depth := 0
	note := false
	for _, l := range lines[i+1:] {
		t := l.Text
		switch {
		case note:
			note = t != "end note"
		case noteRE.MatchString(t) && !strings.Contains(t, ":"):
			note = true
		case strings.HasPrefix(t, "state ") && strings.HasSuffix(t, "{"):
			depth++
		case t == "}":
			if depth == 0 {
				return false
			}
			depth--
		case t == "--" && depth == 0:
			return true
		}
	}
	return false
}

// openRegion opens a region of a composite state, a cluster with no title
// and a dashed border.
func (s *stateDiagram) openRegion(parent string) {
	s.regions++
	id := fmt.Sprintf("divider-id-%d", s.regions)
	c := &graph.Cluster{ID: id, Parent: parent, Style: map[string]string{"strokeDash": dashed}}
	s.g.Clusters = append(s.g.Clusters, c)
	s.seen(id)
	s.scopes = append(s.scopes, &scope{name: id, cluster: id, region: true})
}

// region reads --, which ends a region of a composite state and opens the
// next.
func (s *stateDiagram) region() error {
	if !s.top().region {
		return s.errorf("-- outside a composite state")
	}
	s.scopes = s.scopes[:len(s.scopes)-1]
	s.openRegion(s.top().name)
	return nil
}

// close reads }, the end of a composite state.
func (s *stateDiagram) close() error {
	if s.top().region {
		s.scopes = s.scopes[:len(s.scopes)-1]
	}
	if len(s.scopes) == 1 {
		return s.errorf("} with no composite state")
	}
	s.scopes = s.scopes[:len(s.scopes)-1]
	return nil
}

// note reads a note at the line i: note right of id : text, or note left
// of id and the lines of its text up to end note. It returns the last line
// that it read.
func (s *stateDiagram) note(lines []Line, i int) (int, error) {
	t := lines[i].Text
	m := noteRE.FindStringSubmatch(t)
	if m == nil {
		// A note with no state, note "text" as id, floats, and Mermaid
		// does not draw it either.
		if strings.HasPrefix(t, `note "`) {
			return i, s.add("a note that floats, with no state")
		}
		return i, s.errorf("the note %q", t)
	}
	text := m[3]
	if !strings.Contains(t, ":") {
		var body []string
		for i++; ; i++ {
			if i >= len(lines) {
				return i, s.errorf("a note with no end note")
			}
			if lines[i].Text == "end note" {
				break
			}
			body = append(body, lines[i].Text)
		}
		text = strings.Join(body, "\n")
	}
	// Mermaid gives the box of the note and the note to its layouts at
	// the line of the note, before the state when the note names it first.
	s.seen(m[2] + "----note")
	if m[2] != pseudo {
		s.ref(m[2])
	}
	// Mermaid keeps one note for each state, the last.
	s.notes = slices.DeleteFunc(s.notes, func(n *stateNote) bool { return n.of == m[2] })
	s.notes = append(s.notes, &stateNote{of: m[2], text: s.d.labels().markdownLabel(text), left: m[1] == "left", edge: len(s.g.Edges)})
	return i, nil
}

// finish sets the labels from the descriptions, adds the notes, and applies
// the classes and the styles.
func (s *stateDiagram) finish() error {
	err := applyClicks(s.issues, s.clicks, func(id string) *graph.Node {
		if st, ok := s.states[id]; ok {
			return st.node
		}
		return nil
	})
	if err != nil {
		return err
	}
	for _, n := range s.g.Nodes {
		d := s.descs[n.ID]
		switch {
		case len(d) == 1:
			n.Label = d[0]
		case len(d) > 1:
			// A state with more descriptions draws the first as a title,
			// over a line and the rest.
			n.Label = strings.Join(d, "\n")
			n.Shape = "rounded"
			n.Fields = []graph.Field{{Text: d[0]}, {Text: strings.Join(d[1:], "\n")}}
			n.Stack = true
		}
	}
	for _, b := range s.d.Blocks {
		st := s.states[b.ID]
		if st == nil || st.kind != "" {
			return fmt.Errorf("line %d: the diagram %s and another state with the same id: %w", b.N, b.ID, ErrSyntax)
		}
		if err := b.draw(st.node, "rounded"); err != nil {
			return err
		}
	}
	for _, c := range s.g.Clusters {
		if d := s.descs[c.ID]; len(d) > 0 {
			c.Label = strings.Join(d, "\n")
		}
	}
	if err := s.addNotes(); err != nil {
		return err
	}
	for _, n := range s.g.Nodes {
		n.Style = classStyle(s.classes, s.nodeClasses[n.ID], s.nodeStyles[n.ID], n.Style)
		// The label of a state or a note is at least state.minNodeWidth
		// wide, as in Mermaid 12.3. A start, an end, a choice, a fork and
		// a join have a size of their own, and a state with more
		// descriptions keeps the width of its fields.
		if !(n.Width > 0) && len(n.Fields) == 0 && n.Media == nil {
			n.MinLabelWidth = s.minLabel
		}
	}
	for _, c := range s.g.Clusters {
		c.Style = classStyle(s.classes, s.nodeClasses[c.ID], s.nodeStyles[c.ID], c.Style)
	}
	s.g.Description = describe(s.d, s.acc...)
	return nil
}

// addNotes adds each note as a node of the shape note, with a dotted line
// to its state. As in Mermaid, the line goes from the state to a note on
// the right, and from a note on the left to the state, so a note on the
// right comes in the rank after its state, and a note on the left in the
// rank before it. The note keeps a neighbor in the layout, which holds it
// close to its state. The line goes among the transitions where the note
// is in the source, and the note lies in a box of its own for ELK, as
// Mermaid gives them to its layouts.
func (s *stateDiagram) addNotes() error {
	var edges []*graph.Edge
	next := 0
	for _, nt := range s.notes {
		id := nt.of + "----note"
		var of *graph.Node
		var cluster string
		switch st, c := s.states[nt.of], s.composites[nt.of]; {
		case st != nil:
			of, cluster = st.node, st.node.Cluster
		case c != nil:
			cluster = c.Parent
		default:
			return fmt.Errorf("a note of %s, which is not a state: %w", nt.of, ErrSyntax)
		}
		n := &graph.Node{ID: id, Label: nt.text, Shape: "note", Note: true, Boxed: true, Cluster: cluster, Style: map[string]string{}}
		e := &graph.Edge{Source: nt.of, Target: id, Head: "none", Style: map[string]string{"strokeDash": "2,3"}}
		if nt.left {
			e.Source, e.Target = id, nt.of
		}
		at := len(s.g.Nodes)
		if of != nil {
			at = slices.Index(s.g.Nodes, of)
			if !nt.left {
				at++
			}
		}
		s.g.Nodes = slices.Insert(s.g.Nodes, at, n)
		// Mermaid keeps the last note of a state, so the notes are not
		// always in the order of their lines.
		edge := max(nt.edge, next)
		edges = append(edges, s.g.Edges[next:edge]...)
		edges = append(edges, e)
		next = edge
	}
	s.g.Edges = append(edges, s.g.Edges[next:]...)
	s.g.Order = s.order
	return nil
}
