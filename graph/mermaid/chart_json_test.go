package mermaid

import (
	"errors"
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"
)

// jsRead1 reads a JSON or a YAML diagram and lays it out.
func jsRead1(t *testing.T, src string, strict bool) (*jsLayout, []string, error) {
	t.Helper()
	d, err := Read(src)
	if err != nil {
		t.Fatalf("%q: %v", src, err)
	}
	if _, _, report, err := Chart(d, strict); err != nil {
		return nil, nil, err
	} else if len(report) > 0 {
		out := make([]string, len(report))
		for i, r := range report {
			out[i] = r.Message
		}
		return nil, out, nil
	}
	return jsLay(t, d), nil, nil
}

// jsLay lays out a diagram that Chart accepts.
func jsLay(t *testing.T, d *Diagram) *jsLayout {
	t.Helper()
	c := &chart{d: d}
	j := &jsDiagram{c: c, direction: "LR", classDefs: map[string]map[string]string{}, maxWidth: 300, depth: -1}
	cfg, _ := d.Config["json"].(map[string]any)
	read := j.json
	if strings.HasPrefix(d.Kind, "yaml") {
		read = j.yaml
	}
	for _, err := range []error{j.settings(cfg), read(), j.apply()} {
		if err != nil {
			t.Fatal(err)
		}
	}
	return newJSLayout(j)
}

// dump writes a value on one line, with a letter for the kind of each
// scalar.
func (n *jsNode) dump() string {
	var parts []string
	switch n.kind {
	case jsObject:
		for i, k := range n.keys {
			parts = append(parts, k+"="+n.items[i].dump())
		}
		return "{" + strings.Join(parts, " ") + "}"
	case jsArray:
		for _, it := range n.items {
			parts = append(parts, it.dump())
		}
		return "[" + strings.Join(parts, " ") + "]"
	case jsAlias:
		return "*" + n.text
	}
	return map[jsKind]string{jsNull: "z", jsBool: "b", jsNumber: "n", jsString: "s"}[n.kind] + strconv.Quote(n.text)
}

func TestJSONRead(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, src, exp string
	}{
		{"an object", "json\n{\"a\": 1, \"b\": [true, null, \"x\"]}", `{a=n"1" b=[b"true" z"null" s"x"]}`},
		{"the other header", "json-beta\n[]", `[]`},
		{"a scalar", "json\n\"x\"", `s"x"`},
		{"a number as written", "json\n[1.50, 1E3, -0]", `[n"1.50" n"1E3" n"-0"]`},
		{"a key that repeats", "json\n{\"a\": 1, \"a\": 2}", `{a=n"1" a=n"2"}`},
		{"escapes", "json\n\"a\\nb\\u00e9\\\"\"", `s"a\\nbé\""`},
		{"statements around the value", "json\ndirection TB\n%% c\n{\"a\": \"%% x\"} %% c\n\naccTitle: T\nclassDef x fill:red\nclass a x %% c", `{a=s"%% x"}`},
		{"a value over many lines", "json\n{\n\n  \"a\":\n  1\n}\nstyle a fill:red", `{a=n"1"}`},

		{"a map", "yaml\na: 1\nb: x y\nc:\n  d: true\n", `{a=n"1" b=s"x y" c={d=b"true"}}`},
		{"the other yaml header", "yaml-beta\na: 1", `{a=n"1"}`},
		{"a document mark", "yaml\n---\na: 1\n...\n", `{a=n"1"}`},
		{"a list under its key", "yaml\na:\n- 1\n- 2\nb: 3", `{a=[n"1" n"2"] b=n"3"}`},
		{"a list of maps", "yaml\n- a: 1\n  b: 2\n-\n  c: 3\n- - 4\n  - 5\n-", `[{a=n"1" b=n"2"} {c=n"3"} [n"4" n"5"] z"null"]`},
		{"indented", "yaml\n    a: 1\n    b:\n      c: 2", `{a=n"1" b={c=n"2"}}`},
		{"flow", "yaml\na: [1, {b: x y, c}, 'q', [], {}]\nb: {\n  c: 1, # note\n  \"d\":2,\n}\n", `{a=[n"1" {b=s"x y" c=z"null"} s"q" [] {}] b={c=n"1" d=n"2"}}`},
		{"a pair in a list", "yaml\n[a: 1, b]", `[{a=n"1"} s"b"]`},
		{"comments", "yaml\n# c\na: 1 # c\n# c\nb: x#y\nc: \"# z\" # c", `{a=n"1" b=s"x#y" c=s"# z"}`},
		{"a comment sign of Mermaid", "yaml\na: 5 %% x", `{a=s"5 %% x"}`},
		{"quotes", "yaml\na: 'it''s'\nb: \"x\\ty\\u00e9\"\n'c d': \"1\"\n\"e: f\": ~", `{a=s"it's" b=s"x\\tyé" c d=s"1" e: f=z"null"}`},
		{"a quoted text over lines", "yaml\na: \"x\n  y\n\n  z\"\nb: 1", `{a=s"x y\\nz" b=n"1"}`},
		{"a plain text over lines", "yaml\na: x\n  y\n\n  z\nb: 1", `{a=s"x y\nz" b=n"1"}`},
		{"blocks", "yaml\na: |\n  x\n\n   y\nb: >-\n  x\n  y\nc: |1\n   x\nd: 1", `{a=s"x\n\n y" b=s"x y" c=s"  x" d=n"1"}`},
		{"a block in a list", "yaml\n- |\n  x: 1\n  # y\n- 2", `[s"x: 1\n# y" n"2"]`},
		{"numbers", "yaml\n[1.0, 1e3, 0x1F, 0o7, .inf, -.INF, .nan, +1, 1.2.3, 12-3]", `[n"1.0" n"1e3" n"0x1F" n"0o7" n".inf" n"-.INF" n".nan" n"+1" s"1.2.3" s"12-3"]`},
		{"words", "yaml\n[True, NULL, yes, ~, no]", `[b"true" z"null" s"yes" z"null" s"no"]`},
		{"a url", "yaml\na: http://x/y?z", `{a=s"http://x/y?z"}`},
		{"anchors", "yaml\na: &x\n  b: 1\nc: *x\nd: &y 2\ne: [*y, &z 3, *z]", `{a={b=n"1"} c=*x d=n"2" e=[*y n"3" *z]}`},
		{"an anchor of a list", "yaml\na: &x\n- 1\nb: *x", `{a=[n"1"] b=*x}`},
		{"a cycle", "yaml\n&r\na:\n  b: *r", `{a={b=*r}}`},
		{"a key like a statement", "yaml\nstyle: x\nclass: y\ndirection : z", `{style=s"x" class=s"y" direction=s"z"}`},
		{"a merge key is a key", "yaml\na: &x {b: 1}\nc:\n  <<: *x", `{a={b=n"1"} c={<<=*x}}`},
		{"statements before the document", "yaml\ndirection BT\naccDescr {\n x\n}\nclassDef k fill:red\nclass a k\na: 1", `{a=n"1"}`},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			l, report, err := jsRead1(t, test.src, false)
			if err != nil || report != nil {
				t.Fatalf("%q: %v %v", test.src, report, err)
			}
			if s := l.j.root.dump(); s != test.exp {
				t.Errorf("%q:\nexpected %s\ngot      %s", test.src, test.exp, s)
			}
		})
	}
}

func TestJSONErrors(t *testing.T) {
	t.Parallel()
	tests := []struct {
		src, exp string
	}{
		{"json", "line 1: json with no value"},
		{"json\n{\"a\": 1,}", "line 2: "},
		{"json\n{\n  \"a\": 1\n  \"b\": 2\n}", "line 4: "},
		{"json\n{'a': 1}", "line 2: "},
		{"json\n{\"a\": 1", "line 2: "},
		{"json\n01", "line 2: "},
		{"json\n{} {}", `line 2: "{}" after the value`},
		{"json\n{}\n{}", `line 3: "{}" after the value`},
		{"json x\n{}", `line 1: "x" after json`},
		{"json\ndirection XY\n{}", `line 2: the direction "XY"`},
		{"json\nclass a\n{}", `line 2: the class "a"`},
		{"json\nclassDef a\n{}", `line 2: the classDef "a"`},
		{"json\nstyle a\n{}", `line 2: the style "a"`},
		{"json\na@{ view: x }\n{}", "line 2: the fold"},
		{"json\naccDescr {\nx", "line 2: an accDescr block with no end brace"},
		{"json\n" + strings.Repeat("[", 1100), "line 2: a value deeper than 1000"},

		{"yaml", "line 1: yaml with no value"},
		{"yaml\n# x", "yaml with no value"},
		{"yaml\na: !x 1", "line 2: the tag"},
		{"yaml\n? a\n: b", "line 2: a key of YAML after ?"},
		{"yaml\na: 1\n---\nb: 2", "line 3: a second document"},
		{"yaml\na: 1\n...\nb: 2", `line 4: "b: 2" after the document`},
		{"yaml\na: *x", "line 2: the alias *x"},
		{"yaml\na: 1\n  b: 2", "line 3: a key of YAML in the text"},
		{"yaml\na:\n    b: 1\n  c: 2", `line 4: the indent of "c: 2"`},
		{"yaml\na: b: c", "line 2: a key of YAML in the text"},
		{"yaml\na: 1\nb", `line 3: "b", which is not a key`},
		{"yaml\na: 1\n- b", `line 3: "- b", which is not a key`},
		{"yaml\na: [1, 2\nb: 3", "a list or a map of YAML"},
		{"yaml\na: [1, , 2]", "line 2: a comma"},
		{"yaml\na: [1] x", `line 2: "x" after a value`},
		{"yaml\na: \"x", "line 2: a quoted text of YAML with no end"},
		{"yaml\na: \"\\q\"", "line 2: the escape"},
		{"yaml\na: &x *y", "after an anchor"},
		{"yaml\na: & 1", "an anchor of YAML with no name"},
		{"yaml\n&x a: 1", "the key"},
		{"yaml\na:\n\tb: 1", "line 3: "},
		{"yaml\na: |x\n  b", "line 2: the block"},
		{"yaml\na: @b", "line 2: "},
		{"yaml\n" + strings.Repeat("- ", 1100) + "1", "line 2: a value deeper than 1000"},
		{"yaml\n" + strings.Repeat("[", 1100), "line 2: a value deeper than 1000"},
	}
	for _, test := range tests {
		_, _, err := jsRead1(t, test.src, false)
		if !errors.Is(err, ErrSyntax) || !strings.Contains(fmt.Sprint(err), test.exp) {
			t.Errorf("%.60q: expected %q, got %v", test.src, test.exp, err)
		}
	}
}

func TestJSONIssues(t *testing.T) {
	t.Parallel()
	const def = "json\nclassDef k fill:red\n"
	tests := []struct {
		src, exp string
	}{
		{def + "class b k\n{\"a\": 1}", "the path b, which names no value"},
		{def + "class a[0] k\n{\"a\": 1}", "the path a[0], which names no value"},
		{def + "class a x\n{\"a\": 1}", "the class x, which no classDef names"},
		{"json\n$@{ view: collapsed }\n{\"a\": 1}", "the fold of the whole document"},
		{"json\na@{ view: collapsed }\n{\"a\": 1}", "the fold of a, which has no box"},
		{"json\nstyle a filter:none\n{\"a\": 1}", "the style filter"},
		{"---\nconfig:\n  json:\n    maxValueWidth: 0\n---\njson\n1", "the setting json.maxValueWidth: 0"},
		{"---\nconfig:\n  json:\n    collapseDepth: 1.5\n---\nyaml\n1", "the setting json.collapseDepth: 1.5"},
		{"---\nconfig:\n  json:\n    padding: 3\n---\njson\n1", "the setting json.padding"},
	}
	for _, test := range tests {
		_, report, err := jsRead1(t, test.src, false)
		if err != nil || len(report) != 1 || !strings.Contains(report[0], test.exp) {
			t.Errorf("%q: expected %q, got %v %v", test.src, test.exp, report, err)
		}
		if _, _, err := jsRead1(t, test.src, true); err == nil {
			t.Errorf("%q: expected an error in the strict mode", test.src)
		}
	}
}

func TestJSONPaths(t *testing.T) {
	t.Parallel()
	const doc = `{"a": {"b c": [1, {"$": 2}]}, "a": 9, "x\"y": 3, "z.w": 4}`
	tests := []struct {
		path, exp string
	}{
		{"a", `{b c=[n"1" {$=n"2"}]}`},
		{`a["b c"][0]`, `n"1"`},
		{`.a["b c"][1].$`, `n"2"`},
		{`$.a["b c"][0]`, `n"1"`},
		{`["x\"y"]`, `n"3"`},
		{`["z.w"]`, `n"4"`},
		{"z.w", ""},
		{"a[0]", ""},
		{`a["b c"][2]`, ""},
		{`a["b c"][99999999999999999999]`, ""},
	}
	l, _, err := jsRead1(t, "json\n"+doc, true)
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range tests {
		got := ""
		if n := l.j.find(test.path); n != nil {
			got = n.dump()
		}
		if got != test.exp {
			t.Errorf("%s: expected %s, got %s", test.path, test.exp, got)
		}
	}
}

// heads returns the headers of the boxes in the order of the ranks, with
// the sign + after a folded box, and the keys of the rows that are folded.
func (l *jsLayout) heads() string {
	var out []string
	for _, rank := range l.ranks {
		for _, b := range rank {
			parts := []string{b.head}
			if b.folded {
				parts[0] += "+"
			}
			for _, r := range b.rows {
				if r.mark {
					parts = append(parts, r.key+"+")
				}
			}
			out = append(out, strings.Join(parts, " "))
		}
	}
	return strings.Join(out, "|")
}

func TestJSONFolds(t *testing.T) {
	t.Parallel()
	const doc = `{"a": [{"b": {"c": 1}}, {"b": {"c": 2}}], "d": {"e": {"f": 3}}, "g": [1, [2, 3], {"h": 4}]}`
	depth := func(n int) string {
		return "---\ntitle: T\nconfig:\n  json:\n    collapseDepth: " + strconv.Itoa(n) + "\n---\n"
	}
	tests := []struct {
		name, src, exp string
	}{
		{"all open", "json\n" + doc, "|a[0]|a[1]|d|g|b|b|e|g[1]|g[2]"},
		{"a row", "json\nd.e@{ view: collapsed }\n" + doc, "|a[0]|a[1]|d e+|g|b|b|g[1]|g[2]"},
		{"an item", "json\na[0]@{ view: \"collapsed\" }\n" + doc, "|a[0]+|a[1]|d|g|b|e|g[1]|g[2]"},
		{"an array of boxes", "json\na@{ view: collapsed }\n" + doc, " a+|d|g|e|g[1]|g[2]"},
		{"the last fold wins", "json\nd@{ view: collapsed }\nd@{ view: expanded }\n" + doc, "|a[0]|a[1]|d|g|b|b|e|g[1]|g[2]"},
		{"depth 0", depth(0) + "json\n" + doc, "T a+ d+ g+"},
		{"depth 1", depth(1) + "json\n" + doc, "T|a[0] b+|a[1] b+|d e+|g 1+ 2+"},
		{"depth 1 with a part open", depth(1) + "json\nd@{ view: expanded }\n" + doc, "T|a[0] b+|a[1] b+|d|g 1+ 2+|e"},
		{"depth 0 with an item open", depth(0) + "json\na[1]@{ view: expanded }\n" + doc, "T d+ g+|a[0]+|a[1]|b"},
		{"depth 0 in YAML", depth(0) + "yaml\na:\n  b: 1", "T a+"},
		{"an array at the root", "json\n[[1], [2]]", "|$[0]|$[1]"},
		{"an array in an array of boxes", "json\n{\"a\": [[{\"b\": 1}], [1]]}", "|a[0]|a[1]|0[0]"},
		{"an empty key", "json\n{\"\": {\"a\": 1}}", `|""`},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			l, report, err := jsRead1(t, test.src, true)
			if err != nil || report != nil {
				t.Fatalf("%v %v", report, err)
			}
			if s := l.heads(); s != test.exp {
				t.Errorf("expected %q, got %q", test.exp, s)
			}
		})
	}
}

func TestJSONRows(t *testing.T) {
	t.Parallel()
	l, _, err := jsRead1(t, "yaml\na: &x {b: 1}\nc: *x\nd: &y 5\ne: *y\nf: {}\ng: []\nh: \"#a1b2C3\"\ni: \"#a1b2\"\nj: ~\nk: &z [{b: 1}]\nl: *z", true)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, r := range l.ranks[0][0].rows {
		got = append(got, r.key+" "+strings.Join(r.lines, "/")+" "+r.tone+r.color)
	}
	exp := []string{
		"a {1 key} muted", "c *x muted", "d 5 number", "e 5 (*y) number", "f { } muted", "g [ ] muted",
		"h #a1b2C3 text#a1b2C3", "i #a1b2 text", "j null null", "k [1 item] muted", "l *z muted",
	}
	if !slices.Equal(got, exp) {
		t.Errorf("expected %q\ngot      %q", exp, got)
	}
}

func TestJSONWrap(t *testing.T) {
	t.Parallel()
	m := (&Diagram{Kind: "json"}).estimate()
	for _, s := range []string{
		"", "short", "a long value that wraps between its words, because it is wide", strings.Repeat("W", 90),
		"a " + strings.Repeat("é", 90) + " b", "x\n\ny",
	} {
		lines := jsWrap(s, jsFont, 100, m)
		for _, l := range lines {
			if l == "" || m.Width(jsFont, l) > 100 {
				t.Errorf("%q: the line %q, %g wide", s, l, m.Width(jsFont, l))
			}
		}
		strip := strings.NewReplacer(" ", "", "\n", "", "\u00a0", "")
		if a, b := strip.Replace(strings.Join(lines, "")), strip.Replace(s); a != b {
			t.Errorf("expected the text %q, got %q", b, a)
		}
	}
	if lines := jsWrap("WW", jsFont, 1, m); len(lines) != 2 {
		t.Errorf("expected a character a line, got %q", lines)
	}
}

func TestJSONStyles(t *testing.T) {
	t.Parallel()
	const def = "classDef default stroke-width:2px\nclassDef k fill:#fff5ad,stroke:#ca8a04,stroke-dasharray:4 2\n"
	l, _, err := jsRead1(t, "json\n"+def+"class a,b.c k\nstyle b color:#ff0000,font-weight:bold,font-size:16px\n{\"a\": {\"x\": 1}, \"b\": {\"c\": 2, \"d\": 3}}", true)
	if err != nil {
		t.Fatal(err)
	}
	a, b := l.ranks[1][0], l.ranks[1][1]
	if a.n.paint["fill"] != "#fff5ad" || fmt.Sprint(a.n.paint["strokeDash"]) != "[4 2]" || a.n.paint["strokeWidth"] != 2.0 {
		t.Errorf("the paint of a: %v", a.n.paint)
	}
	if b.font.Size != 16 || b.rows[1].font.Weight != boldWeight || b.rows[0].font.Size != 16 {
		t.Errorf("the fonts of b: %v %v", b.font, b.rows[1].font)
	}
	if n := len(l.rows["rowBoxes"]); n != 1 {
		t.Errorf("expected 1 row with a fill, got %d", n)
	}
	// The color of the box wins over the one that reads on the fill of a
	// row.
	for _, r := range l.rows["numberValues"] {
		if m, _ := r.(map[string]any); m["key"] == "1" && m["textColor"] != "#ff0000" && fmt.Sprint(m["lines"]) != "[1]" {
			t.Errorf("the value %v", m)
		}
	}
}

// jsRandom writes a random document of YAML in braces, with aliases to the
// anchors before them.
func jsRandom(r *rand.Rand, depth int, anchors *int, aliases bool) string {
	n := r.IntN(5)
	if depth == 0 {
		n = 2 + r.IntN(5)
	}
	if depth > 4 {
		n = 0
	}
	open, end, list := "{", "}", r.IntN(3) == 0 && depth > 0
	if list {
		open, end = "[", "]"
	}
	parts := make([]string, 0, n)
	for i := range n {
		v := strconv.Itoa(r.IntN(1000))
		switch k := r.IntN(8); {
		case k < 4:
			name := ""
			if aliases {
				name = "&a" + strconv.Itoa(*anchors) + " "
				*anchors++
			}
			v = name + jsRandom(r, depth+1, anchors, aliases)
		case k == 4 && aliases && *anchors > 0:
			v = "*a" + strconv.Itoa(r.IntN(*anchors))
		}
		if !list {
			v = "k" + strings.Repeat("y", r.IntN(9)) + strconv.Itoa(i) + ": " + v
		}
		parts = append(parts, v)
	}
	return open + strings.Join(parts, ", ") + end
}

// jsSegment is a part of a line, with its low end first.
type jsSegment struct{ a, b jsPoint }

// segments returns the parts of a line.
func (ln jsLine) segments() []jsSegment {
	var out []jsSegment
	for i, p := range ln.pts[1:] {
		q := ln.pts[i]
		out = append(out, jsSegment{
			jsPoint{min(p.along, q.along), min(p.across, q.across)},
			jsPoint{max(p.along, q.along), max(p.across, q.across)},
		})
	}
	return out
}

// touches reports whether two parts of lines meet.
func (s jsSegment) touches(o jsSegment) bool {
	return s.a.along <= o.b.along && o.a.along <= s.b.along && s.a.across <= o.b.across && o.a.across <= s.b.across
}

// TestJSONLayout lays out random documents in each direction. No two boxes
// overlap, no line of a key meets a line of another key, and no line goes
// through a box.
func TestJSONLayout(t *testing.T) {
	t.Parallel()
	const slack = 0.01
	for _, dir := range []string{"LR", "RL", "TB", "BT"} {
		for seed := range uint64(150) {
			r := rand.New(rand.NewPCG(seed, 1))
			anchors := 0
			src := "yaml\ndirection " + dir + "\n" + jsRandom(r, 0, &anchors, seed%2 == 1)
			l, _, err := jsRead1(t, src, true)
			if err != nil {
				t.Fatalf("%s: %v", src, err)
			}
			var boxes []jsSegment
			for d, rank := range l.ranks {
				for _, b := range rank {
					along, across := l.sizes(b)
					boxes = append(boxes, jsSegment{
						jsPoint{l.start[d] + slack, b.at + slack}, jsPoint{l.start[d] + along - slack, b.at + across - slack},
					})
				}
			}
			for i, a := range boxes {
				for _, b := range boxes[:i] {
					if a.touches(b) {
						t.Fatalf("%s: two boxes overlap", src)
					}
				}
			}
			for i, a := range l.lines {
				for _, p := range a.pts {
					if math.IsNaN(p.along) || math.IsInf(p.across, 0) {
						t.Fatalf("%s: the line %v", src, a)
					}
				}
				for _, s := range a.segments() {
					if slices.ContainsFunc(boxes, s.touches) {
						t.Fatalf("%s: the line %v goes through a box", src, a)
					}
					if a.alias {
						continue
					}
					for _, b := range l.lines[:i] {
						if b.alias || b.pts[0] == a.pts[0] {
							continue
						}
						if slices.ContainsFunc(b.segments(), s.touches) {
							t.Fatalf("%s: the lines %v and %v meet", src, a, b)
						}
					}
				}
			}
		}
	}
}

// TestJSONSame checks that a document of YAML and the same document of JSON
// give the same spec.
func TestJSONSame(t *testing.T) {
	t.Parallel()
	specs := make([]string, 0, 2)
	for _, src := range []string{
		"---\ntitle: T\n---\njson\ndirection TB\n{\"a\": {\"b\": [1, \"x\"]}, \"c\": null, \"d\": [{\"e\": true}]}",
		"---\ntitle: T\n---\nyaml\ndirection TB\na:\n  b: [1, x]\nc:\nd:\n  - e: true\n",
	} {
		d, err := Read(src)
		if err != nil {
			t.Fatal(err)
		}
		b, lite, report, err := Chart(d, true)
		if err != nil || lite || len(report) > 0 {
			t.Fatalf("%q: %v %v", src, report, err)
		}
		specs = append(specs, string(b))
	}
	if specs[0] != specs[1] {
		t.Errorf("the specs differ:\n%s\n%s", specs[0], specs[1])
	}
}

// FuzzJSON checks that no source makes the readers or the layout panic.
func FuzzJSON(f *testing.F) {
	for _, s := range []string{
		"json\n{\"a\": [1, {\"b\": null}]}\nclass a[1] k",
		"yaml\na: &x\n  - b: |2\n     c\n  - 'd'\ne: [*x, {f: \"g\\n\"}]\n",
		"yaml\ndirection TB\nstyle a fill:red\n---\na: >-\n  b\n\n  c\n? d",
		"yaml\n&r\na: *r\nb: {c: &q 1, d: *q}",
	} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, src string) {
		if !utf8.ValidString(src) {
			return
		}
		d, err := Read(src)
		if err != nil || charts[d.Kind] == nil || configSection(d.Kind) != "json" {
			return
		}
		if _, _, _, err := Chart(d, false); err != nil && !errors.Is(err, ErrSyntax) {
			t.Errorf("%q: %v", src, err)
		}
	})
}
