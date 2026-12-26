package mermaid

import (
	"encoding/json/jsontext"
	"errors"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"

	"github.com/xo/zuzu/graph"
)

// jsKind is the kind of a value of a JSON or a YAML diagram.
type jsKind int

// The kinds of a value.
const (
	jsNull jsKind = iota
	jsBool
	jsNumber
	jsString
	jsObject
	jsArray
	// jsAlias is an alias of YAML, *name, to the value in target.
	jsAlias
)

// jsMaxDepth is the depth at which a document is too deep to read.
const jsMaxDepth = 1000

// jsNode is a value of a document.
type jsNode struct {
	kind jsKind
	// text is a scalar as it draws, or the name of an alias.
	text string
	// keys are the keys of an object, in order, with each key that
	// repeats, and items the values of an object or an array.
	keys  []string
	items []*jsNode
	// target is the value that an alias names.
	target *jsNode

	// folded and open say what the last fold of the value gives it:
	// view: collapsed or view: expanded.
	folded, open bool
	classes      []string
	own          map[string]string
	// paint is the style of the source in the fields of a row of a spec,
	// as graph.StyleRow writes them.
	paint map[string]any
	// colored reports whether the style names the color of the text.
	colored bool
}

// holds reports whether a value is an object or an array with a value in
// it, which has a box of its own.
func (n *jsNode) holds() bool {
	return (n.kind == jsObject || n.kind == jsArray) && len(n.items) > 0
}

// fans reports whether a value is an array of only objects and arrays with
// a value in them. Such an array under a key has no box, and its row leads
// to the box of each item.
func (n *jsNode) fans() bool {
	if n.kind != jsArray || len(n.items) == 0 {
		return false
	}
	for _, it := range n.items {
		if !it.holds() {
			return false
		}
	}
	return true
}

// summary returns the text of the row of an object or an array: the
// number of its keys or of its items.
func (n *jsNode) summary() string {
	unit, before, after := "item", "[", "]"
	if n.kind == jsObject {
		unit, before, after = "key", "{", "}"
	}
	switch len(n.items) {
	case 0:
		return before + " " + after
	case 1:
		return before + "1 " + unit + after
	}
	return before + strconv.Itoa(len(n.items)) + " " + unit + "s" + after
}

// The statements of a JSON and a YAML diagram.
var (
	jsPathRE     = regexp.MustCompile(`^\.?(?:[A-Za-z_$][\w$]*|\[(?:\d+|"(?:[^"\\]|\\.)*")\])(?:\.[A-Za-z_$][\w$]*|\[(?:\d+|"(?:[^"\\]|\\.)*")\])*`)
	jsPartRE     = regexp.MustCompile(`^\.?(?:([A-Za-z_$][\w$]*)|\[(\d+)\]|\[("(?:[^"\\]|\\.)*")\])`)
	jsFoldRE     = regexp.MustCompile(`^@\{\s*view\s*:\s*(collapsed|expanded|"collapsed"|"expanded")\s*,?\s*\}$`)
	jsClassDefRE = regexp.MustCompile(`^([A-Za-z_][\w-]*(?:,[A-Za-z_][\w-]*)*)\s+(\S.*)$`)
	jsClassRE    = regexp.MustCompile(`^[A-Za-z_][\w-]*$`)
	// jsWordRE matches the keyword of a statement. A colon or a # after it
	// makes the line a line of YAML.
	jsWordRE = regexp.MustCompile(`^(direction|classDef|class|style)(?:$|\s+(?:[^\s:#]|$))`)
)

// jsStatement is a class, a style or a fold of a JSON diagram, which
// applies when the document is read.
type jsStatement struct {
	line  int
	paths []string
	// class is the name of a class, own a style, and view the view of a
	// fold. Only one of them is set.
	class string
	own   map[string]string
	view  string
}

// jsDiagram is a JSON or a YAML diagram as the compiler reads it.
type jsDiagram struct {
	c         *chart
	root      *jsNode
	direction string
	classDefs map[string]map[string]string
	after     []jsStatement
	// maxWidth is json.maxValueWidth in the pixels of Mermaid, and depth
	// is json.collapseDepth, or -1 for none.
	maxWidth float64
	depth    int
}

// jsonChart compiles a JSON diagram or a YAML diagram of Mermaid 13 into a
// spec of Vega. Both draw one document as boxes of rows. The statements
// of a JSON diagram go before and after the document, and those of a YAML
// diagram only before it.
func jsonChart(c *chart) (map[string]any, bool, error) {
	j := &jsDiagram{c: c, direction: "LR", classDefs: map[string]map[string]string{}, maxWidth: 300, depth: -1}
	cfg, err := c.settings("json", []string{"maxValueWidth", "collapseDepth"})
	if err != nil {
		return nil, false, err
	}
	if err := j.settings(cfg); err != nil {
		return nil, false, err
	}
	c.line = c.d.N
	if c.d.Header != "" {
		return nil, false, c.errorf("%q after %s", c.d.Header, c.d.Kind)
	}
	read := j.json
	if strings.HasPrefix(c.d.Kind, "yaml") {
		read = j.yaml
	}
	if err := read(); err != nil {
		return nil, false, err
	}
	if err := j.apply(); err != nil {
		return nil, false, err
	}
	return newJSLayout(j).spec(), false, nil
}

// settings reads the settings of the section json.
func (j *jsDiagram) settings(cfg map[string]any) error {
	if v, ok := cfg["maxValueWidth"]; ok {
		if f, ok := v.(float64); ok && f > 0 && !math.IsInf(f, 0) {
			j.maxWidth = f
		} else if err := j.c.add("the setting json.maxValueWidth: %v", v); err != nil {
			return err
		}
	}
	if v, ok := cfg["collapseDepth"]; ok {
		if f, ok := v.(float64); ok && f >= 0 && f == math.Trunc(f) {
			j.depth = int(min(f, jsMaxDepth*2))
		} else if err := j.c.add("the setting json.collapseDepth: %v", v); err != nil {
			return err
		}
	}
	return nil
}

// statements reads the statements from the line i of the body on, and
// returns the first line that is not a statement, a comment or blank.
func (j *jsDiagram) statements(i int) (int, error) {
	c := j.c
	lines := make([]Line, len(c.d.body))
	for k, l := range c.d.body {
		lines[k] = Line{Text: jsUncomment(l), N: c.d.N + k}
	}
	for ; i < len(lines); i++ {
		t := lines[i].Text
		c.line = lines[i].N
		if t == "" {
			continue
		}
		n, ok, err := c.accessibility(lines, i)
		if err != nil {
			return i, err
		}
		if ok {
			i = n
			continue
		}
		if m := jsPathRE.FindString(t); m != "" && strings.HasPrefix(t[len(m):], "@{") {
			v := jsFoldRE.FindStringSubmatch(t[len(m):])
			if v == nil {
				return i, c.errorf("the fold %q", t)
			}
			j.after = append(j.after, jsStatement{line: c.line, paths: []string{m}, view: strings.Trim(v[1], `"`)})
			continue
		}
		m := jsWordRE.FindStringSubmatch(t)
		if m == nil {
			return i, nil
		}
		if err := j.statement(m[1], strings.TrimSpace(t[len(m[1]):])); err != nil {
			return i, err
		}
	}
	return i, nil
}

// jsUncomment returns a line of a statement with no comment and no space
// around it. A comment starts at a %% out of double quotes.
func jsUncomment(l string) string {
	if c := strings.Index(l, "%%"); c >= 0 && !inQuotes(l, c) {
		l = l[:c]
	}
	return strings.TrimSpace(l)
}

// statement reads a direction, a classDef, a class or a style.
func (j *jsDiagram) statement(word, rest string) error {
	c := j.c
	switch word {
	case "direction":
		switch rest {
		case "LR", "RL", "TB", "BT":
			j.direction = rest
		case "TD":
			j.direction = "TB"
		default:
			return c.errorf("the direction %q", rest)
		}
	case "classDef":
		m := jsClassDefRE.FindStringSubmatch(rest)
		if m == nil {
			return c.errorf("the classDef %q", rest)
		}
		st, err := css(m[2], c.add)
		if err != nil {
			return err
		}
		for name := range strings.SplitSeq(m[1], ",") {
			j.classDefs[name] = classStyle(nil, nil, j.classDefs[name], st)
		}
	case "class":
		paths, name, ok := jsPaths(rest)
		if !ok || !jsClassRE.MatchString(name) {
			return c.errorf("the class %q", rest)
		}
		j.after = append(j.after, jsStatement{line: c.line, paths: paths, class: name})
	case "style":
		path := jsPathRE.FindString(rest)
		css1 := strings.TrimSpace(rest[len(path):])
		if path == "" || css1 == "" || css1 == rest[len(path):] {
			return c.errorf("the style %q", rest)
		}
		st, err := css(css1, c.add)
		if err != nil {
			return err
		}
		j.after = append(j.after, jsStatement{line: c.line, paths: []string{path}, own: st})
	}
	return nil
}

// jsPaths reads the paths of a class, joined by commas, and returns them
// with the text after them.
func jsPaths(s string) ([]string, string, bool) {
	var paths []string
	for {
		m := jsPathRE.FindString(s)
		if m == "" {
			return nil, "", false
		}
		paths = append(paths, m)
		s = s[len(m):]
		rest, ok := strings.CutPrefix(s, ",")
		if !ok {
			t := strings.TrimSpace(s)
			return paths, t, t != s
		}
		s = rest
	}
}

// find returns the value at a path, or nil. A path through a key that
// repeats takes the first one, and it does not go through an alias.
func (j *jsDiagram) find(path string) *jsNode {
	n := j.root
	for first := true; path != ""; first = false {
		m := jsPartRE.FindStringSubmatch(path)
		if m == nil {
			return nil
		}
		path = path[len(m[0]):]
		if first && m[1] == "$" {
			continue
		}
		at := -1
		if m[2] != "" {
			if i, err := strconv.Atoi(m[2]); err == nil && n.kind == jsArray && i < len(n.items) {
				at = i
			}
		} else {
			key := m[1]
			if m[3] != "" {
				b, err := jsontext.AppendUnquote(nil, m[3])
				if err != nil {
					return nil
				}
				key = string(b)
			}
			for i, k := range n.keys {
				if k == key {
					at = i
					break
				}
			}
		}
		if at < 0 {
			return nil
		}
		n = n.items[at]
	}
	return n
}

// apply applies the classes, the styles and the folds to the document.
func (j *jsDiagram) apply() error {
	c := j.c
	for _, st := range j.after {
		c.line = st.line
		if st.class != "" && j.classDefs[st.class] == nil {
			if err := c.add("the class %s, which no classDef names", st.class); err != nil {
				return err
			}
			continue
		}
		for _, p := range st.paths {
			n := j.find(p)
			var err error
			switch {
			case n == nil:
				err = c.add("the path %s, which names no value", p)
			case st.class != "":
				n.classes = append(n.classes, st.class)
			case st.own != nil:
				n.own = classStyle(nil, nil, n.own, st.own)
			case n == j.root:
				err = c.add("the fold of the whole document")
			case !n.holds():
				err = c.add("the fold of %s, which has no box", p)
			default:
				n.folded, n.open = st.view == "collapsed", st.view == "expanded"
			}
			if err != nil {
				return err
			}
		}
	}
	j.styles(j.root)
	return nil
}

// styles gives each value the style of the class default, then of its
// classes, in order, and then its own style.
func (j *jsDiagram) styles(n *jsNode) {
	n.paint = map[string]any{}
	st := classStyle(j.classDefs, n.classes, n.own)
	graph.StyleRow(n.paint, st)
	n.colored = st["color"] != ""
	for _, it := range n.items {
		j.styles(it)
	}
}

// json reads the statements and the one value of a JSON diagram.
func (j *jsDiagram) json() error {
	c := j.c
	start, err := j.statements(1)
	if err != nil {
		return err
	}
	if start >= len(c.d.body) {
		c.line = c.d.N
		return c.errorf("%s with no value", c.d.Kind)
	}
	src := strings.Join(c.d.body[start:], "\n")
	lineAt := func(off int64) int {
		return c.d.N + start + strings.Count(src[:min(int(off), len(src))], "\n")
	}
	dec := jsontext.NewDecoder(strings.NewReader(src), jsontext.AllowDuplicateNames(true))
	j.root, err = jsRead(dec, 0)
	if err != nil {
		off := dec.InputOffset()
		what := err.Error()
		if syn, ok := errors.AsType[*jsontext.SyntacticError](err); ok {
			off, what = syn.ByteOffset, "invalid JSON"
			if syn.Err != nil {
				what += ": " + strings.TrimPrefix(syn.Err.Error(), "jsontext: ")
			}
		}
		c.line = lineAt(off)
		return c.errorf("%s", what)
	}
	end := dec.InputOffset()
	line := strings.Count(src[:end], "\n")
	rest, _, _ := strings.Cut(src[end:], "\n")
	c.line = lineAt(end)
	if t := jsUncomment(rest); t != "" {
		return c.errorf("%q after the value", t)
	}
	next, err := j.statements(start + line + 1)
	if err != nil {
		return err
	}
	if next < len(c.d.body) {
		return c.errorf("%q after the value", strings.TrimSpace(c.d.body[next]))
	}
	return nil
}

// jsRead reads one value of JSON.
func jsRead(dec *jsontext.Decoder, depth int) (*jsNode, error) {
	if depth > jsMaxDepth {
		return nil, fmt.Errorf("a value deeper than %d: %w", jsMaxDepth, ErrSyntax)
	}
	tok, err := dec.ReadToken()
	if err != nil {
		return nil, err
	}
	n := &jsNode{}
	switch k := tok.Kind(); k {
	case 'n':
		n.kind, n.text = jsNull, "null"
	case 't', 'f':
		n.kind, n.text = jsBool, tok.String()
	case '0':
		n.kind, n.text = jsNumber, tok.String()
	case '"':
		n.kind, n.text = jsString, jsOneLine(tok.String())
	case '{', '[':
		n.kind = jsArray
		if k == '{' {
			n.kind = jsObject
		}
		for {
			next := dec.PeekKind()
			if next == '}' || next == ']' {
				_, err := dec.ReadToken()
				return n, err
			}
			if k == '{' {
				key, err := dec.ReadToken()
				if err != nil {
					return nil, err
				}
				n.keys = append(n.keys, key.String())
			}
			it, err := jsRead(dec, depth+1)
			if err != nil {
				return nil, err
			}
			n.items = append(n.items, it)
		}
	}
	return n, nil
}

// jsOneLine returns a string of JSON on one line, with each control
// character as its escape, as Mermaid 13 draws it.
func jsOneLine(s string) string {
	if strings.IndexFunc(s, func(r rune) bool { return r < ' ' }) < 0 {
		return s
	}
	var b strings.Builder
	for _, r := range s {
		if r >= ' ' {
			b.WriteRune(r)
			continue
		}
		q := strconv.Quote(string(r))
		b.WriteString(q[1 : len(q)-1])
	}
	return b.String()
}
