package mermaid

import (
	"errors"
	"slices"
	"testing"

	"github.com/xo/zuzu/graph"
)

func TestERAttributes(t *testing.T) {
	t.Parallel()
	g := classOf(t, `erDiagram
  CUSTOMER ||--o{ ORDER : places
  CUSTOMER {
    string name PK "the name"
    string id PK, FK
    string(99) note "a #quot;quoted#quot; comment"
    int age
  }
  p[Person] {
    string firstName
  }
  a["Customer Account"]
  "Entity with space" ||--|| p : names
  ITEM { string sku }`)
	c := node(t, g, "CUSTOMER")
	if c.Shape != "rect" || !c.Stack || len(c.Fields) != 5 {
		t.Fatalf("expected a stacked rect of 5 fields, got %q %v %d", c.Shape, c.Stack, len(c.Fields))
	}
	if f := c.Fields[0]; f.Text != "CUSTOMER" || len(f.Fonts) != 1 || !f.Fonts[0].Bold {
		t.Errorf("expected the bold name, got %v", f)
	}
	rows := [][]string{
		{"string", "name", "PK", "the name"},
		{"string", "id", "PK, FK", ""},
		{"string(99)", "note", "", `a "quoted" comment`},
		{"int", "age", "", ""},
	}
	for i, want := range rows {
		f := c.Fields[i+1]
		if !slices.Equal(f.Cells, want) || f.Port != want[1] {
			t.Errorf("row %d: expected %q, got %q with the port %q", i, want, f.Cells, f.Port)
		}
	}
	if n := node(t, g, "ORDER"); len(n.Fields) != 0 || n.Label != "ORDER" {
		t.Errorf("expected ORDER with no fields, got %v", n.Fields)
	}
	if n := node(t, g, "p"); n.Label != "Person" || n.Fields[0].Text != "Person" {
		t.Errorf("expected the alias Person, got %q", n.Label)
	}
	if n := node(t, g, "a"); n.Label != "Customer Account" {
		t.Errorf("expected the alias Customer Account, got %q", n.Label)
	}
	if n := node(t, g, "Entity with space"); n.Label != "Entity with space" {
		t.Errorf("unexpected label %q", n.Label)
	}
	if n := node(t, g, "ITEM"); len(n.Fields) != 2 || n.Fields[1].Cells[1] != "sku" {
		t.Errorf("expected ITEM with the attribute sku, got %v", n.Fields)
	}
}

func TestERRelationships(t *testing.T) {
	t.Parallel()
	g := classOf(t, `erDiagram
  A |o--o| B : "zero or one"
  A ||--|| C : one
  A }o--o{ D : many
  A }|--|{ E : more
  F |o..o{ G : dashed
  M only one to zero or more C : makes
  C one or more optionally to one or zero D : has
  D 1+ to 0+ E : holds
  E many(1) optionally to only one F : by
  F 1 to many(0) G : in
  G one or many to zero or many H : ""
  H |o.-|| I : posts
  I }|-.o{ J : on
  J o{--|| K : flipped
  K 1--1 L
  P u--o{ Q : parent
  A ||--|| u : named`)
	tests := []struct {
		source, target, tail, head string
		dashed                     bool
	}{
		{"A", "B", "teeodot", "teeodot", false},
		{"A", "C", "teetee", "teetee", false},
		{"A", "D", "crowodot", "crowodot", false},
		{"A", "E", "crowtee", "crowtee", false},
		{"F", "G", "teeodot", "crowodot", true},
		{"M", "C", "teetee", "crowodot", false},
		{"C", "D", "crowtee", "teeodot", true},
		{"D", "E", "crowtee", "crowodot", false},
		{"E", "F", "crowtee", "teetee", true},
		{"F", "G", "teetee", "crowodot", false},
		{"G", "H", "crowtee", "crowodot", false},
		{"H", "I", "teeodot", "teetee", true},
		{"I", "J", "crowtee", "crowodot", true},
		{"J", "K", "crowodot", "teetee", false},
		{"K", "L", "teetee", "teetee", false},
		{"P", "Q", "none", "crowodot", false},
		{"A", "u", "teetee", "teetee", false},
	}
	if len(g.Edges) != len(tests) {
		t.Fatalf("expected %d edges, got %d", len(tests), len(g.Edges))
	}
	for i, test := range tests {
		e := g.Edges[i]
		if e.Source != test.source || e.Target != test.target || e.Tail != test.tail || e.Head != test.head {
			t.Errorf("edge %d: expected %s %s %s %s, got %s %s %s %s", i, test.source, test.target, test.tail, test.head,
				e.Source, e.Target, e.Tail, e.Head)
		}
		if dashed := e.Style["strokeDash"] != ""; dashed != test.dashed {
			t.Errorf("edge %d: expected dashed %v", i, test.dashed)
		}
	}
	for i, want := range map[int]string{0: "zero or one", 5: "makes", 10: "", 14: ""} {
		if g.Edges[i].Label != want {
			t.Errorf("edge %d: expected the label %q, got %q", i, want, g.Edges[i].Label)
		}
	}
}

func TestERMarkdown(t *testing.T) {
	t.Parallel()
	g := classOf(t, `erDiagram
  p["*Person*"] {
    string *first*Name
    **string** last_name
    int _**age**_ "in *years*"
  }
  a["__Account__"]
  b
  style b font-style:normal
  b["*Plain*"]
  p ||--o{ a : "**owns**"`)
	p := node(t, g, "p")
	if f := p.Fields[0]; f.Text != "Person" || f.Fonts[0] != (graph.Font{Bold: true, Italic: true}) {
		t.Errorf("expected the bold italic name Person, got %q %v", f.Text, f.Fonts)
	}
	if f := p.Fields[0]; f.Runs != nil {
		t.Errorf("expected the name Person in one font, got the runs %v", f.Runs)
	}
	rows := []struct {
		cells []string
		fonts []graph.Font
		runs  [][]graph.Run
	}{
		// A part of a cell that is italic alone draws its runs.
		{[]string{"string", "firstName", "", ""}, nil, [][]graph.Run{nil, {{Text: "first", Italic: true}, {Text: "Name"}}, nil, nil}},
		{[]string{"string", "last_name", "", ""}, []graph.Font{{Bold: true}, {}, {}, {}}, nil},
		{[]string{"int", "age", "", "in years"}, []graph.Font{{}, {Bold: true, Italic: true}, {}, {}}, [][]graph.Run{nil, nil, nil, {{Text: "in "}, {Text: "years", Italic: true}}}},
	}
	for i, want := range rows {
		f := p.Fields[i+1]
		if !slices.Equal(f.Cells, want.cells) || !slices.Equal(f.Fonts, want.fonts) ||
			!slices.EqualFunc(f.Runs, want.runs, slices.Equal) {
			t.Errorf("row %d: expected %q %v %v, got %q %v %v", i, want.cells, want.fonts, want.runs, f.Cells, f.Fonts, f.Runs)
		}
	}
	if a := node(t, g, "a"); a.Label != "Account" || a.Style["fontWeight"] != graph.BoldWeight {
		t.Errorf("expected the bold name Account, got %q %v", a.Label, a.Style)
	}
	// A style wins over the markdown.
	if b := node(t, g, "b"); b.Label != "Plain" || b.Style["fontStyle"] != "normal" {
		t.Errorf("expected the name Plain in the style normal, got %q %v", b.Label, b.Style)
	}
	if e := g.Edges[0]; e.Label != "owns" || e.Style["fontWeight"] != graph.BoldWeight || e.Runs != nil {
		t.Errorf("expected the bold label owns in one font, got %q %v %v", e.Label, e.Style, e.Runs)
	}
	// A label and a name with no attributes draw a part in its own font.
	g = classOf(t, "erDiagram\n  a[\"*first*Name\"]\n  a ||--o{ b : \"is **very** big\"")
	want := []graph.Run{{Text: "first", Italic: true}, {Text: "Name"}}
	if a := node(t, g, "a"); a.Label != "firstName" || !slices.Equal(a.Runs, want) {
		t.Errorf("expected the runs %v of firstName, got %q %v", want, a.Label, a.Runs)
	}
	want = []graph.Run{{Text: "is "}, {Text: "very", Bold: true}, {Text: " big"}}
	if e := g.Edges[0]; e.Label != "is very big" || !slices.Equal(e.Runs, want) {
		t.Errorf("expected the runs %v of is very big, got %q %v", want, e.Label, e.Runs)
	}
	// The name of an entity with attributes is bold, and a part of it in
	// italic draws its runs. A part in bold alone draws as the rest.
	g = classOf(t, "erDiagram\n  a[\"*first*Name\"] {\n    int x\n  }\n  b[\"**first**Name\"] {\n    int x\n  }")
	want = []graph.Run{{Text: "first", Bold: true, Italic: true}, {Text: "Name", Bold: true}}
	if f := node(t, g, "a").Fields[0]; len(f.Runs) != 1 || !slices.Equal(f.Runs[0], want) {
		t.Errorf("expected the runs %v of the name firstName, got %v", want, f.Runs)
	}
	if f := node(t, g, "b").Fields[0]; f.Runs != nil || f.Fonts[0] != (graph.Font{Bold: true}) {
		t.Errorf("expected the bold name firstName in one font, got %v %v", f.Fonts, f.Runs)
	}
}

func TestERSubgraphsAndStyles(t *testing.T) {
	t.Parallel()
	g := classOf(t, `erDiagram
  direction LR
  PRODUCT ||--o{ domain : links
  subgraph domain["The domain"]
    direction TB
    CUSTOMER:::hot
    subgraph details
      ORDER
    end
  end
  CUSTOMER ||--o{ ORDER : places
  classDef hot fill:#f96
  classDef cool fill:#9cf
  class ORDER,PRODUCT cool
  style PRODUCT stroke:#333
  accDescr {
    Orders
    of products
  }`)
	if g.Direction != graph.LR {
		t.Errorf("expected LR, got %s", g.Direction)
	}
	if got := summary(g); got != "PRODUCT:rect:PRODUCT CUSTOMER:rect:CUSTOMER@domain ORDER:rect:ORDER@details "+
		"[domain:The domain] [details:details@domain] PRODUCT>domain:links CUSTOMER>ORDER:places" {
		t.Errorf("unexpected graph %s", got)
	}
	if g.Clusters[0].Direction != graph.TB {
		t.Errorf("expected the subgraph to run TB, got %q", g.Clusters[0].Direction)
	}
	// Mermaid gives the subgraphs to its layouts in reverse, as those of
	// a flowchart.
	if !g.ReverseClusters {
		t.Error("expected the subgraphs in reverse for the layouts")
	}
	if n := node(t, g, "CUSTOMER"); n.Style["fill"] != "#f96" {
		t.Errorf("CUSTOMER: unexpected style %v", n.Style)
	}
	if n := node(t, g, "PRODUCT"); n.Style["fill"] != "#9cf" || n.Style["stroke"] != "#333" {
		t.Errorf("PRODUCT: unexpected style %v", n.Style)
	}
	if g.Description != "Orders of products" {
		t.Errorf("unexpected description %q", g.Description)
	}
}

func TestERErrors(t *testing.T) {
	t.Parallel()
	for _, src := range []string{
		"erDiagram LR\n  A",
		"erDiagram\n  A {\n  string x",
		"erDiagram\n  A {\n  string\n  }",
		"erDiagram\n  A ||--o{ B places",
		"erDiagram\n  A <> B",
		"erDiagram\n  A ||~~o{ B : x",
		"erDiagram\n  subgraph S\n  A",
		"erDiagram\n  subgraph S\n  end\n  A ||--|| S : x",
		"erDiagram\n  \"A",
	} {
		d, err := Read(src)
		if err == nil {
			_, _, err = Graph(d, false)
		}
		if !errors.Is(err, ErrSyntax) {
			t.Errorf("%q: expected ErrSyntax, got %v", src, err)
		}
	}
	d, _ := Read("---\nconfig:\n  er:\n    layoutDirection: LR\n---\nerDiagram\n  A")
	if _, _, err := Graph(d, true); err == nil {
		t.Error("expected an error in the strict mode")
	}
}

// TestERPack checks that the setting zuzu.pack of the config packs the
// graph, and that a value that is not a boolean is an issue (D64).
func TestERPack(t *testing.T) {
	t.Parallel()
	g := classOf(t, "---\nconfig:\n  zuzu.pack: true\n---\nerDiagram\n  A {\n    int id\n  }\n  B {\n    int id\n  }")
	if g.Pack == nil || *g.Pack != (graph.Pack{}) {
		t.Errorf("expected the default packing, got %+v", g.Pack)
	}
	if g := classOf(t, "erDiagram\n  A\n  B"); g.Pack != nil {
		t.Errorf("expected no packing by default, got %+v", g.Pack)
	}
	g, report := stateOf(t, "---\nconfig:\n  zuzu.pack: grid\n---\nflowchart LR\n  a\n  b")
	if g.Pack != nil || len(report) != 1 {
		t.Errorf("expected no packing and one issue, got %+v and %v", g.Pack, report)
	}
}

// TestERAttributeKeys checks that an attribute takes only the keys PK, FK
// and UK, as in Mermaid. Another word after the name, such as the second
// word of a type with a space, is an error.
func TestERAttributeKeys(t *testing.T) {
	t.Parallel()
	g := classOf(t, "erDiagram\n  T {\n    int a PK, FK\n    int b PK,UK\n    int c UK \"the c\"\n  }")
	n := node(t, g, "T")
	for i, want := range []string{"PK, FK", "PK, UK", "UK"} {
		if got := n.Fields[i+1].Cells[2]; got != want {
			t.Errorf("attribute %d: expected the keys %q, got %q", i, want, got)
		}
	}
	for _, line := range []string{"character varying(40) a", `"double precision" x`, "int x pk", "int x PK, NN"} {
		d, err := Read("erDiagram\n  T {\n    " + line + "\n  }")
		if err == nil {
			_, _, err = Graph(d, false)
		}
		if !errors.Is(err, ErrSyntax) {
			t.Errorf("%s: expected a syntax error, got %v", line, err)
		}
	}
}

// TestEREntityCodes checks that the name and the alias of an entity read
// the entity codes of Mermaid, such as `#quot;`, as their characters.
func TestEREntityCodes(t *testing.T) {
	t.Parallel()
	g := classOf(t, "erDiagram\n  a[\"the #quot;a#quot; table\"]\n  \"b#35;1\" ||--o{ a : has")
	for id, want := range map[string]string{"a": `the "a" table`, "b#35;1": "b#1"} {
		if got := node(t, g, id).Label; got != want {
			t.Errorf("%s: expected the label %q, got %q", id, want, got)
		}
	}
}
