package zuzu

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/xo/zuzu/graph"
	"github.com/xo/zuzu/graph/mermaid"
	"github.com/xo/zuzu/icon"
	"github.com/xo/zuzu/icons/fa"
	"github.com/xo/zuzu/layout"
	"github.com/xo/zuzu/scene"
	"github.com/xo/zuzu/text"
	"github.com/xo/zuzu/theme"
)

func TestSniffDiagram(t *testing.T) {
	t.Parallel()
	tests := []struct {
		src string
		exp Dialect
	}{
		{"digraph { a -> b }", DOT},
		{"strict graph { a -- b }", DOT},
		{"graph {\n a -- b }", DOT},
		{"graph G { a -- b }", DOT},
		{"graph grid\n{\n a -- b }", DOT},
		{"graph \"\"\n\n{ a -- b }", DOT},
		{"graph\n{ a -- b }", DOT},
		{"digraph{a->b}", DOT},
		{"graph{a--b}", DOT},
		{"strict\ndigraph{a}", DOT},
		{"DiGraph{a->b}", DOT},
		{`digraph"x"{a->b}`, DOT},
		{"digraph_x{a}", 0},
		{"graphs{a}", 0},
		{"graph\n A --> B", Mermaid},
		{"graph td;\n A --> B", Mermaid},
		{"// comment\ndigraph { a }", DOT},
		{"/* c */ digraph { a }", DOT},
		{"graph TD\n A --> B", Mermaid},
		{"flowchart LR\n A --> B", Mermaid},
		{"%% comment\nflowchart LR\n A", Mermaid},
		{"---\ntitle: x\n---\nflowchart LR\n A", Mermaid},
		{"pie\n \"a\": 1", Mermaid},
		{`{"$schema": "x"}`, 0},
		{"hello", 0},
	}
	for _, test := range tests {
		if d := sniffDiagram([]byte(test.src)); d != test.exp {
			t.Errorf("%q: expected %v, got %v", test.src, test.exp, d)
		}
	}
}

func TestSniff(t *testing.T) {
	t.Parallel()
	long := "---\ntitle: " + strings.Repeat("x", 600) + "\n---\nflowchart LR\n A"
	tests := []struct {
		src string
		exp Dialect
		ok  bool
	}{
		{"digraph { a -> b }", DOT, true},
		{"flowchart LR\n A --> B", Mermaid, true},
		{long[:512], Mermaid, true},
		{`{"$schema": "https://vega.github.io/schema/vega/v5.json", "marks": []}`, Vega, true},
		{`{"$schema":"https://vega.github.io/schema/vega-lite/v6.json"}`, VegaLite, true},
		{`{"$schema": "https://example.com/other.json"}`, 0, false},
		{`{"data": []}`, 0, false},
		{"/* an open comment", 0, false},
		{"hello world", 0, false},
		{"", 0, false},
	}
	for _, test := range tests {
		if d, ok := Sniff([]byte(test.src)); d != test.exp || ok != test.ok {
			t.Errorf("%.40q: expected %v %t, got %v %t", test.src, test.exp, test.ok, d, ok)
		}
	}
}

func TestBackground(t *testing.T) {
	t.Parallel()
	src := "digraph { a -> b }"
	bg := func(s string) bool { return strings.Contains(s, `<rect width=`) }
	s, _, err := svgOf(t, src, true)
	if err != nil || !bg(s) || !strings.Contains(s, `fill="#ffffff"`) {
		t.Fatalf("expected the white background of the light theme, got %v", err)
	}
	s, _, err = svgOf(t, src, true, WithBackground(color.NRGBA{}))
	if err != nil || bg(s) {
		t.Errorf("expected no background, got %v", err)
	}
	s, _, err = svgOf(t, src, true, WithBackground(color.NRGBA{R: 0x12, G: 0x34, B: 0x56, A: 255}))
	if err != nil || !strings.Contains(s, `fill="#123456"`) {
		t.Errorf("expected the background #123456, got %v", err)
	}
	s, _, err = svgOf(t, src, true, WithBackground(nil))
	if err != nil || !strings.Contains(s, `fill="#ffffff"`) {
		t.Errorf("expected nil to keep the theme, got %v", err)
	}
	c, _, err := Parse([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	img, _, err := c.Image(t.Context(), WithBackground(color.NRGBA{}))
	if err != nil {
		t.Fatal(err)
	}
	if a := img.RGBAAt(0, 0).A; a != 0 {
		t.Errorf("expected a transparent corner, got an alpha of %d", a)
	}
}

// TestDiagramLinks draws the links and the tooltips of a diagram: on the
// whole diagram, on a node and its label, on an edge and its label, on a
// cluster and its title, and on a label of HTML.
func TestDiagramLinks(t *testing.T) {
	t.Parallel()
	src := `digraph { URL="https://example.com/g"; tooltip="all"
	subgraph cluster_x { label="Box"; URL="https://example.com/c"; b }
	a [label="First" URL="https://example.com/a" tooltip="node a"]
	h [label=<<b>Bold</b>> href="https://example.com/h"]
	a -> b [label="goes" tooltip="edge"]
	b -> h }`
	s, report, err := svgOf(t, src, true)
	if err != nil {
		t.Fatalf("%v (%v)", err, report)
	}
	for _, want := range []string{
		`<a href="https://example.com/g"><g transform`, `<title>all</title>`,
		`<a href="https://example.com/a"><path`, `<a href="https://example.com/a"><text`, `<title>node a</title>First</text>`,
		`<title>edge</title>goes</text>`,
		`<a href="https://example.com/c"><rect`, `<title>edge</title></path>`,
		`<a href="https://example.com/h"><text`,
	} {
		if !strings.Contains(s, want) {
			t.Errorf("the SVG has no %s:\n%s", want, s)
		}
	}
}

// TestHTMLCellLinks checks that a table and a cell of a label of HTML draw
// their links and their tooltips, in the strict mode, with no issue (D32).
func TestHTMLCellLinks(t *testing.T) {
	t.Parallel()
	src := `digraph { a [shape=none, label=<<table href="https://example.com/t"><tr><td>one</td><td href="https://example.com/c" tooltip="cell">two</td></tr></table>>] }`
	s, report, err := svgOf(t, src, true)
	if err != nil {
		t.Fatalf("%v (%v)", err, report)
	}
	for _, want := range []string{
		`<a href="https://example.com/t"><text`, `<a href="https://example.com/c"><text`, `<title>cell</title>two</text>`,
	} {
		if !strings.Contains(s, want) {
			t.Errorf("the SVG has no %s:\n%s", want, s)
		}
	}
}

// svgOf parses a source and renders it as SVG.
func svgOf(t *testing.T, src string, strict bool, opts ...RenderOption) (string, Report, error) {
	t.Helper()
	c, _, err := Parse([]byte(src), WithStrict(strict))
	if err != nil {
		t.Fatal(err)
	}
	var b bytes.Buffer
	report, err := c.SVG(t.Context(), &b, append([]RenderOption{WithLocation(time.UTC)}, opts...)...)
	return b.String(), report, err
}

func TestDiagrams(t *testing.T) {
	t.Parallel()
	for _, src := range []string{
		"digraph { a [label=\"First\"]; a -> b [label=\"goes\"]; subgraph cluster_x { label=\"Box\"; b } }",
		"flowchart LR\n  a[First] -->|goes| b\n  subgraph x [Box]\n    b\n  end",
	} {
		s, report, err := svgOf(t, src, true)
		if err != nil {
			t.Fatalf("%q: %v (%v)", src, err, report)
		}
		for _, want := range []string{">First<", ">goes<", ">Box<", ">b<"} {
			if !strings.Contains(s, want) {
				t.Errorf("%q: the SVG has no %s", src, want)
			}
		}
	}
}

func TestSubgraphTitle(t *testing.T) {
	t.Parallel()
	// Each line of the title of a subgraph draws on its own line, as in
	// Mermaid 12.3, and the title takes the space of its lines.
	box := regexp.MustCompile(`<rect x="0" y="0" width="[\d.]+" height="([\d.]+)"`)
	heights := map[string]float64{}
	for _, title := range []string{"t", "t<br>u"} {
		s, report, err := svgOf(t, "flowchart TB\n  subgraph s [\""+title+"\"]\n    a\n  end", true)
		if err != nil {
			t.Fatalf("%q: %v (%v)", title, err, report)
		}
		m := box.FindStringSubmatch(s)
		if m == nil {
			t.Fatalf("%q: the SVG has no box of the subgraph", title)
		}
		heights[title], _ = strconv.ParseFloat(m[1], 64)
		if title == "t" {
			continue
		}
		if !strings.Contains(s, `<tspan x="0" dy="0">t</tspan><tspan x="0" dy="11">u</tspan>`) {
			t.Errorf("%q: the title does not draw on two lines", title)
		}
	}
	if d := heights["t<br>u"] - heights["t"]; d != 11 {
		t.Errorf("expected the title of two lines to be 11 higher, got %g", d)
	}
	// A style and a class on the id of a subgraph style its box and its
	// title. A class that sets only the fill leaves the outline in the
	// color of the hash of the id of the subgraph, the tenth (D55, D56).
	s, report, err := svgOf(t, `flowchart LR
  classDef hot fill:#f96,color:#300
  subgraph sub [Styled]
    a
  end
  subgraph cls [Classed]
    b
  end
  style sub fill:#fee,stroke:#c00,stroke-width:3px,stroke-dasharray:5 5,color:#900
  class cls hot`, true)
	if err != nil {
		t.Fatalf("%v (%v)", err, report)
	}
	for _, want := range []string{
		`fill="#fee" stroke="#c00" stroke-width="3" stroke-dasharray="5 5" fill-opacity="1"`,
		`fill="#900">Styled<`,
		`fill="#f96" stroke="` + theme.New(theme.Light, theme.Zuzu).Category[9] + `" stroke-width="1.25" fill-opacity="1"`,
		`fill="#300">Classed<`,
	} {
		if !strings.Contains(s, want) {
			t.Errorf("the SVG has no %s", want)
		}
	}
}

func TestClassAndERDiagrams(t *testing.T) {
	t.Parallel()
	class := `classDiagram
  class Shape{
    <<interface>>
    +area()$ double
    +draw()*
  }
  Shape <|-- Square
  Square "1" --> "*" Side : has`
	s, report, err := svgOf(t, class, true)
	if err != nil {
		t.Fatalf("%v (%v)", err, report)
	}
	for _, want := range []string{">«interface»<", ">Shape<", ">+area() : double<", ">+draw()<", `font-style="italic"`, `font-weight="600"`, ">1<", ">*<", ">has<"} {
		if !strings.Contains(s, want) {
			t.Errorf("the class diagram has no %s", want)
		}
	}
	// The line under the static method is a thin box under it.
	if !strings.Contains(s, `height="1"`) {
		t.Error("the class diagram has no line under its static method")
	}
	er := `erDiagram
  CUSTOMER ||--o{ ORDER : places
  CUSTOMER {
    string name PK "the name"
    int age
  }`
	// The circle of the arrowhead crowodot draws at 1.05 times its size: a
	// radius of 0.4 of theme.ArrowLength, 8, times 1.05, the size that it
	// had before the arrowheads grew (D32).
	s, report, err = svgOf(t, er, true)
	if err != nil {
		t.Fatalf("%v (%v)", err, report)
	}
	for _, want := range []string{">CUSTOMER<", ">string<", ">name<", ">PK<", ">the name<", ">int<", ">age<", ">places<", "A3.36 3.36"} {
		if !strings.Contains(s, want) {
			t.Errorf("the ER diagram has no %s", want)
		}
	}
	// A cell with a part in italic draws each part in its own font.
	s, report, err = svgOf(t, "erDiagram\n  p {\n    string *first*Name\n  }", true)
	if err != nil {
		t.Fatalf("%v (%v)", err, report)
	}
	for _, want := range []string{`font-style="italic"[^>]*>first<`, `font-style="normal"[^>]*>Name<`} {
		if !regexp.MustCompile(want).MatchString(s) {
			t.Errorf("the ER diagram has no %s", want)
		}
	}
}

func TestRequirementDiagram(t *testing.T) {
	t.Parallel()
	src := `requirementDiagram
  requirement test_req {
    id: 1
    text: the test text.
    risk: high
    verifymethod: test
  }
  element test_entity {
    type: simulation
  }
  test_entity - satisfies -> test_req
  test_req - contains -> test_entity`
	s, report, err := svgOf(t, src, true)
	if err != nil {
		t.Fatalf("%v (%v)", err, report)
	}
	for _, want := range []string{">«Requirement»<", ">test_req<", ">ID: 1<", ">Text: the test text.<", ">Risk: High<",
		">Verification: Test<", ">«Element»<", ">Type: simulation<", ">«satisfies»<", ">«contains»<", `font-weight="600"`} {
		if !strings.Contains(s, want) {
			t.Errorf("the requirement diagram has no %s", want)
		}
	}
}

func TestAgentflowDiagram(t *testing.T) {
	t.Parallel()
	src := `agentflow-beta TB
  connector llm["LLM API"]
  flow triage["Triage Agent"]
    ticket["ticket"]@{ shape: input, value: "INC-4417" }
    classify["classify_intent"]@{ shape: tool, connectorRef: "llm.chat" }
    severity["Severity?"]@{ shape: decision }
    ticket --> classify --> severity
  end
  flow audit["Audit"]
    record["record_outcome"]
  end
  audit@{ view: "collapsed" }
  severity -->|"high"| audit
  severity --x record`
	if d := sniffDiagram([]byte(src)); d != Mermaid {
		t.Fatalf("expected Mermaid, got %v", d)
	}
	s, report, err := svgOf(t, src, true)
	if err != nil {
		t.Fatalf("%v (%v)", err, report)
	}
	for _, want := range []string{">LLM API<", ">Triage Agent<", ">ticket<", ">classify_intent<", ">Severity?<", ">Audit<", ">high<"} {
		if !strings.Contains(s, want) {
			t.Errorf("the agentflow diagram has no %s", want)
		}
	}
	if strings.Contains(s, ">record_outcome<") {
		t.Error("the collapsed flow draws its node record_outcome")
	}
}

func TestHTMLLabels(t *testing.T) {
	t.Parallel()
	src := `digraph {
	rankdir=LR
	node [shape=none, margin=0]
	books [label=<<table border="0" cellborder="1" cellspacing="0" cellpadding="4">
		<tr><td bgcolor="lightblue">books</td></tr>
		<tr><td align="left" port="id">id: integer</td></tr>
		<tr><td align="left" port="author">author_id: integer</td></tr>
	</table>>]
	authors [label=<<table border="0" cellborder="1" cellspacing="0"><tr><td port="id">id</td></tr></table>>]
	books:author:e -> authors:id:w
}`
	s, report, err := svgOf(t, src, true)
	if err != nil {
		t.Fatalf("%v (%v)", err, report)
	}
	for _, want := range []string{">author_id: integer<", ">books<", `fill="lightblue"`} {
		if !strings.Contains(s, want) {
			t.Errorf("the SVG has no %s", want)
		}
	}
	if strings.Contains(s, ">books\nid") || strings.Contains(s, "<table") {
		t.Error("the SVG draws the label as plain text")
	}
	c, _, err := Parse([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	v, _, err := c.NewView(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	rows, err := v.Data("layout")
	if err != nil {
		t.Fatal(err)
	}
	var books, edge map[string]any
	for _, r := range rows {
		switch {
		case r["kind"] == "node" && r["key"] == "books":
			books = r
		case r["kind"] == "edge":
			edge = r
		}
	}
	if books == nil || edge == nil {
		t.Fatal("the layout has no node books or no edge")
	}
	// The edge starts on the east side of the books node, below its
	// center, where the row of author_id is.
	pts, ok := edge["points"].([]any)
	if !ok || len(pts) == 0 {
		t.Fatalf("the edge has no points: %v", edge["points"])
	}
	start, ok := pts[0].([]any)
	if !ok || len(start) != 2 {
		t.Fatalf("the first point is %v", pts[0])
	}
	num := func(v any) float64 {
		f, _ := v.(float64)
		return f
	}
	x, y := num(start[0]), num(start[1])
	bx, by, bw := num(books["x"]), num(books["y"]), num(books["width"])
	if math.Abs(x-(bx+bw/2)) > 0.01 || y <= by {
		t.Errorf("the edge starts at %v, %v, not on the east side of books at %v, %v", x, y, bx+bw/2, by)
	}
}

func TestEndLabelsAndHTML(t *testing.T) {
	t.Parallel()
	src := `digraph {
	label=<<b>Shop</b> plan>
	subgraph cluster_a { label=<<i>Store</i>>; a; b }
	a [xlabel="outer"]
	a -> b [dir=both, arrowtail=teetee, arrowhead=crowodot, headlabel="0..*", taillabel="1", xlabel="sells", labelfontcolor=red]
	b -> c [label=<<table><tr><td>fk</td><td bgcolor="yellow">id</td></tr></table>>, headlabel=<<b>N</b>>]
}`
	s, report, err := svgOf(t, src, true)
	if err != nil {
		t.Fatalf("%v (%v)", err, report)
	}
	for _, want := range []string{">0..*<", ">1<", ">sells<", ">outer<", ">Shop<", "plan<", ">Store<", ">fk<", ">id<", ">N<", `fill="yellow"`, `fill="red"`} {
		if !strings.Contains(s, want) {
			t.Errorf("the SVG has no %s", want)
		}
	}
	for _, not := range []string{"&lt;b&gt;", "&lt;table", "&lt;i&gt;"} {
		if strings.Contains(s, not) {
			t.Errorf("the SVG draws %s as plain text", not)
		}
	}
	// The circle of the arrowhead crowodot, 0.8 of the length of the shape
	// normal across: a radius of 0.4 of theme.ArrowLength, 8.
	if !strings.Contains(s, "A3.2 3.2") {
		t.Error("the SVG has no circle of the arrowhead crowodot")
	}
}

func TestIcons(t *testing.T) {
	t.Parallel()
	src := "flowchart LR\n  a@{ icon: \"fa:user\", label: \"User\" } --> b@{ icon: \"database\", form: square } --> c[fa:fa-gear Gear]"
	s, report, err := svgOf(t, src, true, WithIcons("fa", fa.Pack()))
	if err != nil {
		t.Fatalf("%v (%v)", err, report)
	}
	if !strings.Contains(s, "<metadata>Icons: Font Awesome Free") {
		t.Error("the SVG names no credit of Font Awesome")
	}
	// The icon of a pack draws as a path, and the label of the inline icon
	// stays.
	if !strings.Contains(s, ">Gear<") || strings.Contains(s, "fa-gear") {
		t.Error("the inline icon is not drawn apart from its label")
	}
	// Without the pack, the icon is missing: an error in the strict mode,
	// and a line of the report in the loose mode.
	if _, _, err := svgOf(t, src, true); !errors.Is(err, icon.ErrMissing) {
		t.Errorf("expected ErrMissing in the strict mode, got %v", err)
	}
	_, report, err = svgOf(t, src, false)
	if err != nil || len(report) != 2 {
		t.Errorf("expected 2 lines in the report, got %v, %v", report, err)
	}
}

func TestIconLoader(t *testing.T) {
	t.Parallel()
	calls := 0
	loader := IconLoaderFunc(func(_ context.Context, req IconRequest) (io.ReadCloser, error) {
		calls++
		if req.Prefix != "aws" || req.Name != "lambda" {
			return nil, icon.ErrMissing
		}
		svg := `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 10 10" onload="x()"><script>x()</script>` +
			`<rect width="10" height="10" fill="#f80"/><image href="https://example.com/a.png"/></svg>`
		return io.NopCloser(strings.NewReader(svg)), nil
	})
	src := "flowchart LR\n  a@{ icon: \"aws:lambda\" } --> b@{ icon: \"aws:lambda\" }"
	s, report, err := svgOf(t, src, true, WithIconLoader(loader))
	if err != nil {
		t.Fatalf("%v (%v)", err, report)
	}
	if calls != 1 {
		t.Errorf("expected 1 call of the loader, got %d", calls)
	}
	// The icon of several colors draws as an image, written once in the
	// definitions and used twice.
	if n := strings.Count(s, "<use "); n != 2 || strings.Count(s, "data:image/svg+xml") != 1 {
		t.Errorf("expected 2 uses of 1 image, got %d uses", n)
	}
	if strings.Contains(s, "example.com") {
		t.Error("the SVG holds a URL from outside")
	}
	// FSIconLoader reads an SVG, and else a pack.
	fsys := fstest.MapFS{
		"k/one.svg": {Data: []byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 4 4"><path fill="currentColor" d="M0 0h4v4z"/></svg>`)},
		"p.json":    {Data: []byte(`{"prefix":"p","icons":{"two":{"body":"<path fill=\"currentColor\" d=\"M0 0h1v1z\"/>"}}}`)},
	}
	src = "flowchart LR\n  a@{ icon: \"k:one\" } --> b@{ icon: \"p:two\" }"
	if _, report, err := svgOf(t, src, true, WithIconLoader(FSIconLoader(fsys))); err != nil {
		t.Errorf("%v (%v)", err, report)
	}
}

func TestImageNode(t *testing.T) {
	t.Parallel()
	img := image.NewNRGBA(image.Rect(0, 0, 4, 2))
	for x := range 4 {
		img.Set(x, 0, color.NRGBA{R: 255, A: 255})
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	fsys := fstest.MapFS{"a.png": {Data: b.Bytes()}}
	src := "flowchart LR\n  a@{ img: \"a.png\", label: \"Pic\", w: 40, constraint: on } --> b"
	s, report, err := svgOf(t, src, true, WithLoader(FSLoader(fsys)))
	if err != nil {
		t.Fatalf("%v (%v)", err, report)
	}
	if !strings.Contains(s, `width="40" height="20" href="data:image/png;base64,`) {
		t.Error("the image does not draw at 40 by 20")
	}
	// With no loader, the node draws a box with a question mark.
	if _, report, err := svgOf(t, src, false); err != nil || len(report) != 1 {
		t.Errorf("expected 1 line in the report, got %v, %v", report, err)
	}
}

func TestScale(t *testing.T) {
	t.Parallel()
	src := `{"$schema": "https://vega.github.io/schema/vega/v5.json", "width": 40, "height": 20, "padding": 0,
		"marks": [{"type": "rect", "encode": {"enter": {"x": {"value": 10}, "y": {"value": 5}, "width": {"value": 20}, "height": {"value": 10}, "fill": {"value": "#ff0000"}}}}]}`
	c, _, err := Parse([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	one, _, err := c.Image(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	two, _, err := c.Image(t.Context(), WithScale(2))
	if err != nil {
		t.Fatal(err)
	}
	if b1, b2 := one.Bounds(), two.Bounds(); b2.Dx() != 2*b1.Dx() || b2.Dy() != 2*b1.Dy() {
		t.Fatalf("expected twice %v, got %v", b1.Size(), b2.Size())
	}
	// The rect covers 10 to 30 and 5 to 15, so 20 to 60 and 10 to 30 at
	// the scale 2.
	for _, p := range []struct {
		x, y int
		red  bool
	}{{21, 11, true}, {58, 28, true}, {18, 11, false}, {21, 31, false}} {
		if got := two.RGBAAt(p.x, p.y).R == 255 && two.RGBAAt(p.x, p.y).G == 0; got != p.red {
			t.Errorf("at %d,%d: expected red %t, got %v", p.x, p.y, p.red, two.RGBAAt(p.x, p.y))
		}
	}
	for _, s := range []float64{0, -1, math.Inf(1), math.NaN()} {
		if _, _, err := c.Image(t.Context(), WithScale(s)); err == nil {
			t.Errorf("expected an error of the scale %v", s)
		}
	}
}

func TestFillContrast(t *testing.T) {
	t.Parallel()
	src := "flowchart LR\n A[Light] --> B[Dark] --> C[Own]\n style A fill:#99ccff\n style B fill:#123456\n style C fill:#99ccff,color:#ff0000"
	label := regexp.MustCompile(`<text[^>]* fill="([^"]+)"[^>]*>(Light|Dark|Own)<`)
	for _, mode := range []theme.Mode{theme.Light, theme.Dark} {
		s, _, err := svgOf(t, src, true, WithMode(mode))
		if err != nil {
			t.Fatal(err)
		}
		got := map[string]string{}
		for _, m := range label.FindAllStringSubmatch(s, -1) {
			got[m[2]] = m[1]
		}
		exp := map[string]string{
			"Light": theme.New(theme.Light, theme.Zuzu).Text,
			"Dark":  theme.New(theme.Dark, theme.Zuzu).Text,
			"Own":   "#ff0000",
		}
		for k, v := range exp {
			if got[k] != v {
				t.Errorf("mode %v: expected the label %s in %s, got %q", mode, k, v, got[k])
			}
		}
	}
}

func TestDOTNodeSize(t *testing.T) {
	t.Parallel()
	src := `digraph {
		node [fontsize=24 shape=box]
		a [label="a fairly long label"]
		b [label="short" width=2.2 height=1]
		c [label="fixed" width=0.3 height=0.3 fixedsize=true]
		d [label="wide margin" fontsize=11 margin="0.5,0.25"]
		e [label="thick" style="filled,setlinewidth(5)"]
		a -> b -> c -> d -> e
	}`
	c, _, err := Parse([]byte(src), WithStrict(true))
	if err != nil {
		t.Fatal(err)
	}
	v, _, err := c.NewView(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	rows, err := v.Data("layout")
	if err != nil {
		t.Fatal(err)
	}
	size := map[string][2]float64{}
	stroke := map[string]float64{}
	for _, r := range rows {
		if r["kind"] != "node" {
			continue
		}
		k, _ := r["key"].(string)
		w, _ := r["width"].(float64)
		h, _ := r["height"].(float64)
		size[k] = [2]float64{w, h}
		stroke[k], _ = r["strokeWidth"].(float64)
	}
	// The label of a is about 200 wide at 24 px, so the box is wider.
	if size["a"][0] < 190 {
		t.Errorf("expected the box of a to fit its label at 24 px, got %v", size["a"])
	}
	if size["b"][0] < 2.2*72 || size["b"][1] < 72 {
		t.Errorf("expected b to be at least 158 by 72, got %v", size["b"])
	}
	if math.Abs(size["c"][0]-21.6) > 1e-9 || math.Abs(size["c"][1]-21.6) > 1e-9 {
		t.Errorf("expected c to keep its fixed size, got %v", size["c"])
	}
	if size["d"][1] < 36+11 {
		t.Errorf("expected the margin of d to add 36 to its height, got %v", size["d"])
	}
	if stroke["e"] != 5 {
		t.Errorf("expected setlinewidth(5) to give a stroke of 5, got %v", stroke["e"])
	}
}

// layoutRows draws a diagram and returns the rows of its layout by their
// kind and their key.
func layoutRows(t *testing.T, src string) map[string]map[string]any {
	t.Helper()
	c, _, err := Parse([]byte(src), WithStrict(true))
	if err != nil {
		t.Fatal(err)
	}
	v, _, err := c.NewView(t.Context(), WithIcons("fa", fa.Pack()))
	if err != nil {
		t.Fatal(err)
	}
	rows, err := v.Data("layout")
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]map[string]any{}
	for _, r := range rows {
		kind, _ := r["kind"].(string)
		key, _ := r["key"].(string)
		out[kind+" "+key] = r
	}
	return out
}

func TestWrap(t *testing.T) {
	t.Parallel()
	const long = "This is a rather long label of a node that goes on and on"
	src := "flowchart LR\n" +
		"  A[" + long + "] -->|an edge label that is also rather long and goes on and on| B[Supercalifragilisticexpialidocious_with_no_spaces]\n" +
		"  B --> C[fa:fa-gear Shared Business Logic] --> D[Shared Business Logic]\n" +
		"  subgraph S [A subgraph title that is rather long and goes on and on and on]\n    C\n  end"
	m := text.NewEstimate()
	font := text.Font{Family: text.Family, Size: 11, Weight: 400}
	linesOf := func(r map[string]any) []string {
		var out []string
		ls, _ := r["lines"].([]any)
		for _, l := range ls {
			s, _ := l.(string)
			out = append(out, s)
		}
		return out
	}
	check := func(name string, lines []string, limit float64, n int) {
		t.Helper()
		if len(lines) != n {
			t.Errorf("%s: expected %d lines, got %q", name, n, lines)
		}
		for _, l := range lines {
			if w := m.Width(font, l); w > limit {
				t.Errorf("%s: the line %q is %g wide, wider than %g", name, l, w, limit)
			}
		}
	}
	// zuzu wraps at the widths of Mermaid, 120 for a node and 200 for an
	// edge, scaled by 11/14, the size of a label of zuzu over that of
	// Mermaid.
	node, edge := 120.0*11/14, 200.0*11/14
	rows := layoutRows(t, src)
	check("A", linesOf(rows["node A"]), node, 4)
	if got := strings.Join(linesOf(rows["node A"]), " "); got != long {
		t.Errorf("A: expected the words of the label, got %q", got)
	}
	check("the edge", linesOf(rows["edge 0"]), edge, 2)
	// A word wider than the width keeps a line of its own.
	check("B", linesOf(rows["node B"]), 1000, 1)
	// The icon in the line takes 18 of the width.
	check("C", linesOf(rows["node C"]), node-18, 2)
	check("D", linesOf(rows["node D"]), node, 2)
	if l, _ := rows["cluster S"]["label"].(string); strings.Contains(l, "\n") {
		t.Errorf("expected the title of the subgraph on one line, got %q", l)
	}
	// SVG labels break the word, and DOT does not wrap.
	rows = layoutRows(t, "---\nconfig:\n  htmlLabels: false\n---\n"+src)
	check("B in SVG", linesOf(rows["node B"]), node, 3)
	rows = layoutRows(t, `digraph { a [label="`+long+`"] }`)
	check("DOT", linesOf(rows["node a"]), 1000, 1)
}

// TestHTMLLaneTitle checks that the title of a lane that holds HTML turns
// by -90 degrees when the ranks run from the left to the right, as a plain
// title turns (D60). The reader of Mermaid gives a lane no title of HTML,
// so the test sets one on the graph of a swimlane diagram. Each run of
// text takes the angle, and each box, rule and line under a run turns in
// the layout, around the place of the title, so that the title reads from
// the bottom to the top in the band at the left of the lane. The gradient
// of a box turns with it, a run keeps the link of its cell, and the look
// drawn by hand, the SVG writer and the raster renderer keep the turn.
func TestHTMLLaneTitle(t *testing.T) {
	t.Parallel()
	const src = "swimlane-beta LR\n  subgraph L[Lane]\n    a[A]\n  end\n  subgraph M[Plain]\n    b[B]\n  end\n  a --> b\n"
	md, err := mermaid.Read(src)
	if err != nil {
		t.Fatal(err)
	}
	g, report, err := mermaid.Graph(md, true)
	if err != nil {
		t.Fatalf("%v (%v)", err, report)
	}
	i := slices.IndexFunc(g.Clusters, func(c *graph.Cluster) bool { return c.ID == "L" })
	g.Clusters[i].HTML = `<TABLE BORDER="1" BGCOLOR="yellow:white"><TR><TD><B>Bold</B><BR/>two</TD></TR><HR/><TR><TD HREF="https://example.com/"><U>under</U></TD></TR></TABLE>`
	spec, err := graph.Compile(g)
	if err != nil {
		t.Fatal(err)
	}
	c, report, err := FromVega(spec, WithStrict(true))
	if err != nil {
		t.Fatalf("%v (%v)", err, report)
	}
	for _, look := range []theme.Look{theme.LookStandard, theme.LookExcalidraw} {
		s, more, err := c.Render(t.Context(), WithLocation(time.UTC), WithLook(look), lookFont)
		if err != nil || len(more) > 0 {
			t.Fatalf("%s: %v (%v)", look, err, more)
		}
		var lane map[string]any
		var plain *scene.Item
		type part struct {
			typ string
			it  *scene.Item
		}
		var parts []part
		var walk func(m *scene.Mark)
		walk = func(m *scene.Mark) {
			for i := range m.Items {
				it := &m.Items[i]
				d, _ := it.Datum.(map[string]any)
				kind, _ := d["kind"].(string)
				switch {
				case kind == "cluster" && d["key"] == "L" && lane == nil:
					lane = d
				case kind == "cluster" && d["key"] == "M" && m.Type == scene.Text:
					plain = it
				case d["key"] == "L" && strings.HasPrefix(kind, "html"):
					parts = append(parts, part{m.Type, it})
				}
				for j := range it.Items {
					walk(&it.Items[j])
				}
			}
		}
		walk(&s.Root)
		if lane == nil || plain == nil {
			t.Fatalf("%s: expected the lanes, got %v and %v", look, lane, plain)
		}
		if plain.Angle != -90 || lane["titleAngle"] != -90.0 {
			t.Errorf("%s: expected the titles turned by -90 degrees, got %v and %v", look, plain.Angle, lane["titleAngle"])
		}
		num := func(k string) float64 { f, _ := lane[k].(float64); return f }
		x, y, w, h := num("titleX"), num("titleY"), num("titleWidth"), num("titleHeight")
		// along is the place of a point along the title, from its start at
		// the bottom, and across is its place across the title, from its
		// left, as the point lay before it turned.
		along := func(py float64) float64 { return y - py }
		across := func(px float64) float64 { return px - x }
		// The look drawn by hand moves the lines of a shape a little.
		slack := 1.0
		if look.HandDrawn() {
			slack = 4
		}
		kinds := map[string]int{}
		var runs []*scene.Item
		var under, deco *scene.Item
		for _, p := range parts {
			d, _ := p.it.Datum.(map[string]any)
			kind, _ := d["kind"].(string)
			kinds[kind]++
			if p.typ == scene.Text {
				runs = append(runs, p.it)
				if p.it.Angle != -90 {
					t.Errorf("%s: expected the run %q turned by -90 degrees, got %v", look, p.it.Text, p.it.Angle)
				}
				if a, b := along(p.it.Y), across(p.it.X); a < 0 || a > w || b < 0 || b > h {
					t.Errorf("%s: the run %q is %v along and %v across the title, want in %v by %v", look, p.it.Text, a, b, w, h)
				}
				if slices.Equal(p.it.Text, []string{"under"}) {
					under = p.it
				}
				continue
			}
			if kind == "htmlDeco" {
				deco = p.it
			}
			b := layout.Style{}.ItemBounds(p.typ, p.it)
			if b.X1 < x-slack || b.X2 > x+h+slack || b.Y1 < y-w-slack || b.Y2 > y+slack {
				t.Errorf("%s: the part %s has the bounds %v, want in the band from %v,%v to %v,%v", look, kind, b, x, y-w, x+h, y)
			}
		}
		for _, k := range []string{"htmlBox", "htmlRule", "htmlRun", "htmlDeco"} {
			if kinds[k] == 0 {
				t.Errorf("%s: expected a part %s, got %v", look, k, kinds)
			}
		}
		if len(runs) != 3 || under == nil || deco == nil {
			t.Fatalf("%s: expected three runs, the run under and its line, got %d runs, %v and %v", look, len(runs), under, deco)
		}
		// Bold and two lie on two lines of the first cell, and under in the
		// second row. A line below another lies to its right once it turns.
		i = slices.IndexFunc(runs, func(it *scene.Item) bool { return slices.Equal(it.Text, []string{"Bold"}) })
		j := slices.IndexFunc(runs, func(it *scene.Item) bool { return slices.Equal(it.Text, []string{"two"}) })
		if i < 0 || j < 0 || runs[i].FontWeight != "bold" {
			t.Fatalf("%s: expected the runs Bold in bold and two, got %d and %d", look, i, j)
		}
		bold, two := runs[i], runs[j]
		if across(bold.X) >= across(two.X) || across(two.X) >= across(under.X) {
			t.Errorf("%s: expected Bold, two and under from the left to the right, got %v, %v and %v", look, across(bold.X), across(two.X), across(under.X))
		}
		if under.Href != "https://example.com/" {
			t.Errorf("%s: expected the run under to keep the link of its cell, got %q", look, under.Href)
		}
		// The line under the run lies below it, which is to its right once
		// it turns.
		typ := scene.Rect
		if look.HandDrawn() {
			typ = scene.Path
		}
		if b := (layout.Style{}).ItemBounds(typ, deco); b.X1 <= under.X {
			t.Errorf("%s: expected the line under the run to its right, at %v, got the run at %v", look, b.X1, under.X)
		}
		if look.HandDrawn() {
			continue
		}
		// The rule between the two rows turns from across the title to
		// along it, and the box of the table turns with its gradient, from
		// the start of the title to its end.
		for _, p := range parts {
			d, _ := p.it.Datum.(map[string]any)
			switch {
			case d["kind"] == "htmlRule" && p.it.X != p.it.X2:
				t.Errorf("the rule from %v,%v to %v,%v does not run along the title", p.it.X, p.it.Y, p.it.X2, p.it.Y2)
			case d["kind"] == "htmlBox" && p.it.Fill.Gradient != nil:
				gr := p.it.Fill.Gradient
				if gr.X1 != 0.5 || gr.Y1 != 1 || gr.X2 != 0.5 || gr.Y2 != 0 {
					t.Errorf("expected the gradient from the bottom to the top, got %+v", gr)
				}
				if math.Abs(p.it.Height-w) > 1 || math.Abs(p.it.Width-h) > 1 {
					t.Errorf("expected the table %v by %v, got %v by %v", h, w, p.it.Width, p.it.Height)
				}
			}
		}
		var buf bytes.Buffer
		if _, err := c.SVG(t.Context(), &buf, WithLocation(time.UTC)); err != nil {
			t.Fatal(err)
		}
		if n := strings.Count(buf.String(), "rotate(-90"); n < 4 {
			t.Errorf("expected the SVG to turn the plain title and the three runs, got %d turns", n)
		}
		img, _, err := c.Image(t.Context(), WithLocation(time.UTC))
		if err != nil {
			t.Fatal(err)
		}
		// The raster draws the gradient of the table in the band.
		if p := img.RGBAAt(int(x+h/2), int(y-w/2)); p.R < 200 || p.G < 200 || p.B > 240 {
			t.Errorf("expected the yellow of the table at the middle of the band, got %v", p)
		}
	}
}

func TestWithSizeFitsADiagram(t *testing.T) {
	t.Parallel()
	// WithSize scales the drawing of a diagram to fit in the size, in the
	// middle of a canvas of that size, and a width or a height of 0
	// follows the other at the ratio of the drawing (D63).
	for _, src := range []string{"digraph { a -> b }", "flowchart LR\n  a --> b"} {
		c, _, err := Parse([]byte(src))
		if err != nil {
			t.Fatal(err)
		}
		own, _, err := c.Render(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		if own.Scale != 0 {
			t.Errorf("%q: expected no scale without WithSize, got %v", src, own.Scale)
		}
		for _, tt := range []struct {
			w, h, wantW, wantH float64
		}{
			{800, 600, 800, 600},
			{800, 0, 800, own.Height * 800 / own.Width},
			{0, 600, own.Width * 600 / own.Height, 600},
		} {
			s, _, err := c.Render(t.Context(), WithSize(tt.w, tt.h))
			if err != nil {
				t.Fatal(err)
			}
			k := math.Min(tt.wantW/own.Width, tt.wantH/own.Height)
			if math.Abs(s.Width-tt.wantW) > 1e-9 || math.Abs(s.Height-tt.wantH) > 1e-9 || math.Abs(s.Scale-k) > 1e-9 {
				t.Errorf("%q, WithSize(%v, %v): expected %vx%v at the scale %v, got %vx%v at %v", src, tt.w, tt.h, tt.wantW, tt.wantH, k, s.Width, s.Height, s.Scale)
			}
			// The drawing sits in the middle of the canvas.
			dx := s.Root.Items[0].X - own.Root.Items[0].X
			dy := s.Root.Items[0].Y - own.Root.Items[0].Y
			if math.Abs(dx-(tt.wantW/k-own.Width)/2) > 1e-9 || math.Abs(dy-(tt.wantH/k-own.Height)/2) > 1e-9 {
				t.Errorf("%q, WithSize(%v, %v): the drawing moved %v, %v", src, tt.w, tt.h, dx, dy)
			}
		}
		img, _, err := c.Image(t.Context(), WithSize(800, 600))
		if err != nil {
			t.Fatal(err)
		}
		if got := img.Bounds().Size(); got != image.Pt(800, 600) {
			t.Errorf("%q: expected an image of 800x600, got %v", src, got)
		}
		// The drawing fills the canvas along one side, and sits in its
		// middle along the other.
		b := inked(img)
		if b.Dx() < 700 && b.Dy() < 500 {
			t.Errorf("%q: expected the drawing to fill the canvas, got %v", src, b)
		}
		if mx, my := b.Min.X+b.Max.X, b.Min.Y+b.Max.Y; math.Abs(float64(mx-800)) > 4 || math.Abs(float64(my-600)) > 4 {
			t.Errorf("%q: expected the drawing in the middle, got %v", src, b)
		}
		var buf bytes.Buffer
		if _, err := c.SVG(t.Context(), &buf, WithSize(800, 600)); err != nil {
			t.Fatal(err)
		}
		s, _, err := c.Render(t.Context(), WithSize(800, 600))
		if err != nil {
			t.Fatal(err)
		}
		head := `width="800" height="600" viewBox="0 0 ` + svgNum(800/s.Scale) + " " + svgNum(600/s.Scale) + `"`
		if !strings.Contains(buf.String(), head) {
			t.Errorf("%q: the SVG has no %s: %.200s", src, head, buf.String())
		}
	}
}

// inked returns the box of the pixels of an image that are not white and
// not clear.
func inked(img *image.RGBA) image.Rectangle {
	var b image.Rectangle
	for y := img.Rect.Min.Y; y < img.Rect.Max.Y; y++ {
		for x := img.Rect.Min.X; x < img.Rect.Max.X; x++ {
			c := img.RGBAAt(x, y)
			if c.A == 0 || (c.R > 0xf0 && c.G > 0xf0 && c.B > 0xf0) {
				continue
			}
			b = b.Union(image.Rect(x, y, x+1, y+1))
		}
	}
	return b
}

// svgNum writes a number as the SVG writer writes it, with at most three
// decimals.
func svgNum(v float64) string {
	return strconv.FormatFloat(math.Round(v*1000)/1000, 'f', -1, 64)
}

// TestWithPack checks that WithPack packs the connected parts of a diagram
// close to 4:3, or to the ratio of WithSize, and that it wins over the
// source (D64).
func TestWithPack(t *testing.T) {
	t.Parallel()
	var er, dot strings.Builder
	er.WriteString("erDiagram\n")
	dot.WriteString("graph { pack=true; node [shape=box]\n")
	for i := range 24 {
		fmt.Fprintf(&er, "  t%02d {\n    int id PK\n    text name\n  }\n", i)
		fmt.Fprintf(&dot, "  t%02d\n", i)
	}
	dot.WriteString("}")
	ratio := func(src string, opts ...RenderOption) float64 {
		t.Helper()
		c, _, err := Parse([]byte(src))
		if err != nil {
			t.Fatal(err)
		}
		s, _, err := c.Render(t.Context(), opts...)
		if err != nil {
			t.Fatal(err)
		}
		return s.Width / s.Height
	}
	packed := "---\nconfig:\n  zuzu.pack: true\n---\n" + er.String()
	for _, tt := range []struct {
		name     string
		src      string
		opts     []RenderOption
		min, max float64
	}{
		{"no packing", er.String(), nil, 10, math.Inf(1)},
		{"WithPack", er.String(), []RenderOption{WithPack(true)}, 1, 1.8},
		{"zuzu.pack", packed, nil, 1, 1.8},
		{"WithPack(false) over zuzu.pack", packed, []RenderOption{WithPack(false)}, 10, math.Inf(1)},
		{"pack of DOT", dot.String(), nil, 1, 1.8},
	} {
		if r := ratio(tt.src, tt.opts...); r < tt.min || r > tt.max {
			t.Errorf("%s: expected a ratio from %v to %v, got %v", tt.name, tt.min, tt.max, r)
		}
	}
	// WithSize fits the drawing in the size, so a packing at the ratio of
	// the size draws it larger.
	c, _, err := Parse([]byte(er.String()))
	if err != nil {
		t.Fatal(err)
	}
	wide, _, err := c.Render(t.Context(), WithPack(true), WithSize(1600, 400))
	if err != nil {
		t.Fatal(err)
	}
	square, _, err := c.Render(t.Context(), WithPack(true))
	if err != nil {
		t.Fatal(err)
	}
	if k := math.Min(1600/square.Width, 400/square.Height); wide.Scale <= k*1.2 {
		t.Errorf("expected the packing at 4:1 to draw larger than %v, got %v", k, wide.Scale)
	}
}
