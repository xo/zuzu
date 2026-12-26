package mermaid_test

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/xo/zuzu"
	"github.com/xo/zuzu/graph/mermaid"
	"github.com/xo/zuzu/icons/mdi"
)

// svgOf draws a source as SVG in the strict mode.
func svgOf(t *testing.T, src string) string {
	t.Helper()
	c, report, err := zuzu.Parse([]byte(src), zuzu.WithStrict(true))
	if err != nil {
		t.Fatalf("%q: the report %v and the error %v", src, report, err)
	}
	var b bytes.Buffer
	if _, err := c.SVG(t.Context(), &b, zuzu.WithIcons("mdi", mdi.Pack())); err != nil {
		t.Fatalf("%q: %v", src, err)
	}
	return b.String()
}

// TestMermaid13Forms checks each form that Mermaid 13 reads against an
// older form of the same diagram. The two must draw the same.
func TestMermaid13Forms(t *testing.T) {
	t.Parallel()
	tests := []struct{ name, src, want string }{
		{
			"comment before the front matter",
			"%% a comment\n---\ntitle: T\n---\npie\n\"a\": 1\n",
			"---\ntitle: T\n---\npie\n\"a\": 1\n",
		},
		{
			"directive before the front matter",
			"\n%%{init: {\n'theme': 'forest'}}%%\n---\nconfig:\n  theme: dark\n---\npie\n\"a\": 1\n",
			"---\nconfig:\n  theme: forest\n---\npie\n\"a\": 1\n",
		},
		{
			"mark of a document in the front matter",
			"---\n---\ntitle: T\n---\npie\n\"a\": 1\n",
			"---\ntitle: T\n---\npie\n\"a\": 1\n",
		},
		{"empty front matter", "---\n---\npie\n\"a\": 1\n", "pie\n\"a\": 1\n"},
		{
			"architecture, a statement on the first line",
			"architecture-beta service a(server)[A]\nservice b(disk)[B]\na:R -- L:b\n",
			"architecture-beta\nservice a(server)[A]\nservice b(disk)[B]\na:R -- L:b\n",
		},
		{"mindmap, the root on the first line", "mindmap Root\n  a\n", "mindmap\n  Root\n    a\n"},
		{"mindmap, an icon in capitals", "mindmap\n  a\n  ::ICON(mdi:fire)\n", "mindmap\n  a\n  ::icon(mdi:fire)\n"},
		{
			"mindmap, a tag in quotes",
			"mindmap\n  a[\"<b class=\"k\">x</b>\"]\n",
			"mindmap\n  a[\"<b class=#quot;k#quot;>x</b>\"]\n",
		},
		{"gitGraph, accTitle on the first line", "gitGraph accTitle: a\ncommit id: \"x\"\n", "gitGraph\naccTitle: a\ncommit id: \"x\"\n"},
		{"ishikawa in capitals", "ISHIKAWA-BETA\n  a\n  b\n", "ishikawa-beta\n  a\n  b\n"},
		{
			"block, a link after a composite",
			"block\n  block:a --> b\n    c\n  end\n",
			"block\n  block:a\n    c\n  end\n  a --> b\n",
		},
		{
			"block, a composite opened twice",
			"block\n  block:g\n    a\n  end\n  block:g\n    b\n  end\n",
			"block\n  block:g\n    a\n    b\n  end\n",
		},
		{
			"block, a block that becomes a composite",
			"block\n  columns 2\n  a b\n  block:a\n    c d\n  end\n",
			"block\n  columns 2\n  block:a\n    c d\n  end\n  b\n",
		},
		{
			"block, a style of more blocks before them",
			"block\n  style a,b fill:#f96\n  a b\n",
			"block\n  a b\n  style a fill:#f96\n  style b fill:#f96\n",
		},
		{"block, a string of markdown", "block\n  a[\"`x **y** _z_`\"]\n", "block\n  a[\"x <b>y</b> <i>z</i>\"]\n"},
		{
			"C4, values with no quotes",
			"C4Context\nPerson(a, An (old) user) %% a comment\nSystem(b, Shop)\nRel(a, b, Buys)\n",
			"C4Context\nPerson(a, \"An (old) user\")\nSystem(b, \"Shop\")\nRel(a, b, \"Buys\")\n",
		},
		{
			"C4, a statement over more lines",
			"C4Context\nPerson(\n  a,\n  Name,\n  \"Text\"\n)\n",
			"C4Context\nPerson(a, \"Name\", \"Text\")\n",
		},
		{"C4, a title with no text", "C4Context\ntitle\nPerson(a, \"A\")\n", "C4Context\nPerson(a, \"A\")\n"},
		{
			"C4, the last direction wins",
			"C4Context\ndirection LR\nPerson(a, \"A\")\nPerson(b, \"B\")\ndirection TB\n",
			"C4Context\nPerson(a, \"A\")\nPerson(b, \"B\")\n",
		},
		{"er, a name in backquotes", "erDiagram\nA {\n  string `id` PK\n}\n", "erDiagram\nA {\n  string id PK\n}\n"},
		{
			"flowchart, a tag in quotes",
			"flowchart LR\nA[\"<img src=\"a.png\"/> x\"] --> B\n",
			"flowchart LR\nA[\"<img src=#quot;a.png#quot;/> x\"] --> B\n",
		},
		{"flowchart, the label of a link over lines", "flowchart LR\nA -->|x\ny| B\nB --> C\n", "flowchart LR\nA -->|x<br>y| B\nB --> C\n"},
		{
			"kanban, a text for a screen reader",
			"kanban\n  accTitle: T\n  a[A]\n    b[B]\n    accDescr {\n      x\n    }\n",
			"kanban\n  a[A]\n    b[B]\n",
		},
		{"pie, single quotes and markdown", "pie\n'`**a**`': 1\n\"b\": 2\n", "pie\n\"<b>a</b>\": 1\n\"b\": 2\n"},
		{
			"radar, options on one line",
			"radar-beta\naxis a, b, c\ncurve x{1, 2,\n3}, y{3, 2, 1}\nticks 3, max 4\nticks 2\n",
			"radar-beta\naxis a, b, c\ncurve x{1, 2, 3}\ncurve y{3, 2, 1}\nticks 2\nmax 4\n",
		},
		{
			"radar, escapes in a label",
			`radar-beta` + "\n" + `axis a["x\ny"], b['it\'s'], c` + "\ncurve k['K']{1, 2, 3}\n",
			"radar-beta\naxis a[\"x\ny\"], b[\"it's\"], c\ncurve k[\"K\"]{1, 2, 3}\n",
		},
		{
			"requirement, comments",
			"requirementDiagram\n% x\nrequirement a { # x\n  id: 1\n  risk: high % x\n  text: \"t\" # x\n}\n",
			"requirementDiagram\nrequirement a {\n  id: 1\n  risk: high\n  text: t\n}\n",
		},
		{"sankey, a name over lines", "sankey\n\"a\nb\",c,1\n", "sankey\na b,c,1\n"},
		{
			"treemap, commas, quotes and entities",
			"treemap\n'A #amp; B':::k\n  'x', 1\n  \"y\": 2\nclassDef k fill:#cde\nclassDef k color:#111\n",
			"treemap\nclassDef k fill:#cde,color:#111\n\"A & B\":::k\n  \"x\": 1\n  \"y\": 2\n",
		},
		{
			"wardley, a statement on the first line",
			"wardley-beta component A [0.5, 0.5]\n",
			"wardley-beta\ncomponent A [0.5, 0.5]\n",
		},
		{
			"wardley, the word inertia",
			"wardley-beta\ncomponent A [0.5, 0.5] (build) inertia\n",
			"wardley-beta\ncomponent A [0.5, 0.5] (build) (inertia)\n",
		},
		{
			"wardley, stages with no end",
			"wardley-beta\nevolution A@0.2 -> B -> C@0.6 -> D\ncomponent X [0.5, 0.5]\n",
			"wardley-beta\nevolution A@0.2 -> B@0.4 -> C@0.6 -> D@1\ncomponent X [0.5, 0.5]\n",
		},
		{
			"wardley, a component defined again",
			"wardley-beta\ncomponent A [0.5, 0.5] label [9, 9] (buy)\ncomponent B [0.1, 0.1]\ncomponent A [0.6, 0.7]\nA -> B\n",
			"wardley-beta\ncomponent A [0.6, 0.7] label [9, 9]\ncomponent B [0.1, 0.1]\nA -> B\n",
		},
		{
			"wardley, names in quotes with entities",
			"wardley-beta\ncomponent \"A #amp; -> B\" [0.5, 0.5]\ncomponent 'C' [0.2, 0.2]\n\"A #amp; -> B\" +'x'<> 'C'\n",
			"wardley-beta\ncomponent A & #45;> B [0.5, 0.5]\ncomponent C [0.2, 0.2]\n\"A & #45;> B\" +<> C ; x\n",
		},
		{
			"wardley, the id of a component of a pipeline",
			"wardley-beta\ncomponent P [0.5, 0.5]\npipeline P {\ncomponent c [0.2]\n}\nP_c -> P\n",
			"wardley-beta\ncomponent P [0.5, 0.5]\npipeline P {\ncomponent c [0.2]\n}\nc -> P\n",
		},
		{
			"xychart, words with no quotes",
			"xychart\nx-axis Big  Months [jan  feb, mar]\ny-axis Total Sales 0 --> 10\nbar Gross Sales [3, 7]\n",
			"xychart\nx-axis \"Big Months\" [\"jan feb\", mar]\ny-axis \"Total Sales\" 0 --> 10\nbar \"Gross Sales\" [3, 7]\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got, want := svgOf(t, tt.src), svgOf(t, tt.want); got != want {
				t.Errorf("the drawings differ:\n%s\n%s", tt.src, tt.want)
			}
		})
	}
}

// TestMermaid13Errors checks the mistakes that Mermaid 13 draws with a
// warning and that zuzu keeps as errors.
func TestMermaid13Errors(t *testing.T) {
	t.Parallel()
	tests := []string{
		"block\n  columns 0\n  a\n",
		"block\n  a:0\n",
		"radar-beta\naxis A, B\ncurve c{A: 1, X: 2}\n",
		"wardley-beta\ncomponent A [0.5, 0.5]\nA -> X\n",
		"wardley-beta\ncomponent A [0.5, 0.5]\nsize [0, 0]\n",
		"wardley-beta\nevolution A@0.5 -> B@0.4 -> C\ncomponent A [0.5, 0.5]\n",
		"xychart\nx-axis a \"b\" [1]\nbar [1]\n",
		"C4Context\nPerson(a, A\nSystem(b, B)\n",
		"journey\nTask: 6\n",
	}
	for _, src := range tests {
		if _, err := chartOf(src, false); !errors.Is(err, mermaid.ErrSyntax) {
			t.Errorf("%q: the error %v", src, err)
		}
	}
	if _, err := mermaid.Read("%% a\n---\ntitle: T\npie\n"); !errors.Is(err, mermaid.ErrSyntax) {
		t.Errorf("a front matter with no end: the error %v", err)
	}
	// The style of a block that no statement declares is an issue.
	if report, err := chartOf("block\n  a\n  style z fill:#f00\n", false); err != nil || len(report) != 1 {
		t.Errorf("the report %v and the error %v", report, err)
	}
}

// TestC4Direction checks the order in which each direction fills a
// diagram, with two elements in a line and a boundary after them.
func TestC4Direction(t *testing.T) {
	t.Parallel()
	const body = "System(a, \"A\")\nSystem(b, \"B\")\nSystem(c, \"C\")\nBoundary(g, \"G\") {\nSystem(d, \"D\")\nSystem(e, \"E\")\n}\n" +
		"UpdateLayoutConfig($c4ShapeInRow=\"2\")\n"
	// each case says, for the pairs a b, a c, a d and d e, on which side of
	// the first the second is.
	tests := map[string]string{
		"":             "right below below right",
		"direction TB": "right below below right",
		"direction BT": "right above above right",
		"direction LR": "below right right below",
		"direction RL": "below left left below",
	}
	for dir, want := range tests {
		t.Run(dir, func(t *testing.T) {
			t.Parallel()
			items, _, err := drawDiagram(t, "C4Context\n"+dir+"\n"+body, true)
			if err != nil {
				t.Fatal(err)
			}
			at := map[string][2]float64{}
			for _, it := range items {
				if it.mark == "text" && len(it.text) == 1 {
					at[it.text] = [2]float64{it.item.X, it.item.Y}
				}
			}
			var got []string
			for _, p := range []string{"AB", "AC", "AD", "DE"} {
				a, b := at[p[:1]], at[p[1:]]
				dx, dy := b[0]-a[0], b[1]-a[1]
				switch {
				case dir == "direction LR" && p == "AD", dir == "direction RL" && p == "AD", dx*dx > dy*dy:
					got = append(got, map[bool]string{true: "right", false: "left"}[dx > 0])
				default:
					got = append(got, map[bool]string{true: "below", false: "above"}[dy > 0])
				}
			}
			if s := strings.Join(got, " "); s != want {
				t.Errorf("expected %s, got %s", want, s)
			}
		})
	}
}

// TestNoRawMarks checks that no kind of diagram draws a tag of a style, a
// break or the marks of a string of markdown as text, and that each draws a
// bold part.
func TestNoRawMarks(t *testing.T) {
	t.Parallel()
	const l = "`x **b**`"
	const tag = "x <b>b</b><br>y H<sub>2</sub>O"
	for _, src := range []string{
		"---\ntitle: " + tag + "\n---\nflowchart LR\nsubgraph s[\"" + tag + "\"]\na[\"" + tag + "\"] -->|\"" + l + "\"| b(\"" + l + "\")\nend\n",
		"stateDiagram-v2\na : " + tag + "\na --> b : " + tag + "\n",
		"erDiagram\nA[\"" + tag + "\"] {\nstring n \"" + tag + "\"\n}\nA ||--o{ B : \"" + tag + "\"\n",
		"sequenceDiagram\ntitle " + tag + "\nparticipant A as " + tag + "\nA->>B: \"" + l + "\"\nNote over A: " + tag + "\n",
		"pie title " + tag + "\n\"" + tag + "\": 1\n\"" + l + "\": 2\n",
		"journey\ntitle " + tag + "\nsection " + tag + "\n\"" + l + "\": 3: <b>me</b>\n",
		"gantt\ntitle " + tag + "\ndateFormat YYYY-MM-DD\nsection " + tag + "\n\"" + l + "\" :a1, 2024-01-01, 2d\n",
		"quadrantChart\ntitle " + tag + "\nx-axis \"" + tag + "\" --> \"" + l + "\"\nquadrant-1 \"" + l + "\"\n\"" + tag + "\": [0.2, 0.3]\n",
		"xychart-beta\ntitle \"" + tag + "\"\nx-axis \"" + l + "\" [\"" + tag + "\", b]\nbar \"" + l + "\" [1, 2]\n",
		"mindmap\nroot((\"" + tag + "\"))\n  \"" + l + "\"\n",
		"timeline\ntitle " + tag + "\nsection " + tag + "\n\"" + l + "\" : " + tag + "\n",
		"kanban\nc1[" + tag + "]\n  c2[\"" + l + "\"]\n",
		"ishikawa-beta\n" + tag + "\n  \"" + l + "\"\n    " + tag + "\n",
		"treemap-beta\ntitle " + tag + "\n\"" + tag + "\"\n  \"" + l + "\": 3\n",
		"sankey-beta\n" + tag + ",b,1\n",
		"C4Context\ntitle " + tag + "\nPerson(a, \"" + tag + "\", \"" + l + "\")\n",
		"zenuml\ntitle " + tag + "\nA->B: " + tag + "\n",
	} {
		svg := svgOf(t, src)
		for _, raw := range []string{"&lt;b", "&lt;/b", "&lt;sub", "**", ">`", "\U0010FF80", "\U0010FF81"} {
			if strings.Contains(svg, raw) {
				t.Errorf("%q: the drawing holds %q", src, raw)
			}
		}
		if !strings.Contains(svg, `>b</tspan>`) && !strings.Contains(svg, `>b </tspan>`) && !strings.Contains(svg, `font-weight="bold"`) {
			t.Errorf("%q: the drawing has no bold part", src)
		}
	}
}
