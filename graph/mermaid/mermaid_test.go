package mermaid

import (
	"encoding/json/v2"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/xo/zuzu/graph"
)

func TestFrontMatter(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, fm string
		key      string
		exp      any
	}{
		{"folded strip", "description: >-\n  One line,\n  and: more\n", "description", "One line, and: more"},
		{"folded clip", "description: >\n  a\n  b\n", "description", "a b\n"},
		{"folded keep", "description: >+\n  a\n\n\n", "description", "a\n\n\n"},
		{"folded blank line", "description: >-\n  a\n\n  b\n  c\n", "description", "a\nb c"},
		{"folded more indent", "description: >-\n  a\n    b\n  c\n", "description", "a\n  b\nc"},
		{"literal", "description: |\n  a: 1\n  b\n", "description", "a: 1\nb\n"},
		{"literal strip", "description: |-\n  a\n    b\n", "description", "a\n  b"},
		{"literal indent first", "description: |2-\n  a\n", "description", "a"},
		{"plain under key", "description:\n  Icons such as fa:fa-cogs,\n  and colons.\n", "description", "Icons such as fa:fa-cogs, and colons."},
		{"plain goes on", "description: Starts here\n  and goes on\n", "description", "Starts here and goes on"},
		{"quoted goes on", "description: \"Starts here,\n  goes on\"\n", "description", "Starts here, goes on"},
		{"title block", "title: >-\n  A long\n  title\n", "title", "A long title"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			src := "---\n" + test.fm + "config:\n  theme: dark\n  pie:\n    textPosition: 0.5\n---\npie\n\"a\": 1\n"
			d, err := Read(src)
			if err != nil {
				t.Fatal(err)
			}
			got := any(d.Title)
			if test.key == "description" {
				got = d.Description
			}
			if got != test.exp {
				t.Errorf("expected %q, got %q", test.exp, got)
			}
			// The config after the block still reads, and the block adds no
			// key of its own.
			if len(d.Config) != 2 || str(d.Config, "theme") != "dark" {
				t.Errorf("config %v", d.Config)
			}
			if v, _ := configNumber(d.Config, "pie", "textPosition"); v != 0.5 {
				t.Errorf("pie.textPosition %v", d.Config["pie"])
			}
		})
	}
}

func TestFrontMatterOneIssue(t *testing.T) {
	t.Parallel()
	src := "---\ndescription: >-\n  A pie with `x: 1` and\n  more: text\nowner: me\n---\npie\n\"a\": 1\n"
	d, err := Read(src)
	if err != nil {
		t.Fatal(err)
	}
	_, _, report, err := Chart(d, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(report) != 1 || !strings.Contains(report[0].Message, "the key owner of the front matter") {
		t.Errorf("expected one issue of owner, got %v", report)
	}
}

func TestDescription(t *testing.T) {
	t.Parallel()
	fm := "---\ndescription: From the front\n---\n"
	acc := "accDescr: the description\naccTitle: the title\n"
	tests := []struct {
		name, src, exp string
	}{
		{"flowchart", fm + "flowchart LR\n" + acc + "A --> B\n", "From the front the description the title"},
		{"state", fm + "stateDiagram-v2\n" + acc + "A --> B\n", "From the front the description the title"},
		{"class", fm + "classDiagram\n" + acc + "A --> B\n", "From the front the description the title"},
		{"er", fm + "erDiagram\n" + acc + "A ||--o{ B : has\n", "From the front the description the title"},
		{"front matter only", fm + "flowchart LR\nA --> B\n", "From the front"},
		{"no front matter", "flowchart LR\n" + acc + "A --> B\n", "the description the title"},
		{"pie", fm + "pie\n" + acc + "\"a\": 1\n", "From the front the description the title"},
		{"sequence", fm + "sequenceDiagram\n" + acc + "A->>B: hi\n", "From the front the description the title"},
		{"gantt", fm + "gantt\n" + acc + "dateFormat YYYY-MM-DD\nT : 2024-01-01, 1d\n", "From the front the description the title"},
		{"empty gantt", fm + "gantt\n" + acc, "From the front the description the title"},
		{"sankey", fm + "sankey\nA,B,1\n", "From the front"},
		{"number", "---\ndescription: 42\n---\npie\n\"a\": 1\n", "42"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			d, err := Read(test.src)
			if err != nil {
				t.Fatal(err)
			}
			var got string
			if IsChart(d.Kind) {
				b, _, _, err := Chart(d, true)
				if err != nil {
					t.Fatal(err)
				}
				var spec struct {
					Description string `json:"description"`
				}
				if err := json.Unmarshal(b, &spec); err != nil {
					t.Fatal(err)
				}
				got = spec.Description
			} else {
				g, _, err := Graph(d, true)
				if err != nil {
					t.Fatal(err)
				}
				got = g.Description
			}
			if got != test.exp {
				t.Errorf("expected %q, got %q", test.exp, got)
			}
		})
	}
}

func TestHeaderLine(t *testing.T) {
	t.Parallel()
	fm := "---\ntitle: T\ndescription: >-\n  a\n  b\n---\n%% a comment\n\n"
	// The keyword is on line 9 of each source.
	tests := []string{
		fm + "pie bogus\n\"a\": 1",
		fm + "quadrantChart bogus\nquadrant-1 A",
		fm + "journey bogus\nsection A",
		fm + "xychart bogus\nbar [1]",
		fm + "sankey bogus\na,b,1",
		fm + "treemap bogus\n\"a\": 1",
		fm + "radar-beta bogus\naxis a",
		fm + "mindmap bogus}\nroot",
		fm + "wardley-beta bogus\ncomponent a [0.5, 0.5]",
		fm + "architecture-beta bogus\nservice a(server)[A]",
		fm + "sequenceDiagram bogus\nA->>B: hi",
		fm + "gitGraph bogus\ncommit",
	}
	for _, src := range tests {
		d, err := Read(src)
		if err != nil {
			t.Fatal(err)
		}
		if d.N != 9 {
			t.Errorf("%s: expected the keyword on line 9, got %d", d.Kind, d.N)
		}
		_, _, _, err = Chart(d, false)
		if !errors.Is(err, ErrSyntax) || !strings.HasPrefix(err.Error(), "line 9: ") {
			t.Errorf("%s: expected an error at line 9, got %v", d.Kind, err)
		}
	}
	for _, src := range []string{fm + "flowchart XY\na", fm + "stateDiagram-v2 bogus\n[*] --> a", fm + "erDiagram bogus\nA ||--o{ B : has"} {
		d, err := Read(src)
		if err != nil {
			t.Fatal(err)
		}
		_, _, err = Graph(d, false)
		if !errors.Is(err, ErrSyntax) || !strings.HasPrefix(err.Error(), "line 9: ") {
			t.Errorf("%s: expected an error at line 9, got %v", d.Kind, err)
		}
	}
}

// nodeLabels returns the label of each node of a flowchart by its id.
func nodeLabels(t *testing.T, src string) (map[string]string, *graph.Graph) {
	t.Helper()
	d, err := Read(src)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	g, _, err := Graph(d, true)
	if err != nil {
		t.Fatalf("graph: %v", err)
	}
	out := map[string]string{}
	for _, n := range g.Nodes {
		out[n.ID] = n.Label
	}
	return out, g
}

func TestMarkdownLines(t *testing.T) {
	t.Parallel()
	src := "flowchart LR\n" +
		"  subgraph \"`**Two**\n  titles`\"\n" +
		"  a(\"`The **cat**\n  in the hat`\") -- \"`1o **ipa**\n  more`\" --> b{{\"`The **dog** in the hog`\"}}\n" +
		"  b -->|\"`a\n  b`\"| c[\"plain\n  text\"]\n" +
		"  end\n" +
		"  d[after]"
	labels, g := nodeLabels(t, src)
	exp := map[string]string{"a": "The cat\nin the hat", "b": "The dog in the hog", "c": "plain\ntext", "d": "after"}
	for k, v := range exp {
		if labels[k] != v {
			t.Errorf("node %s: expected %q, got %q", k, v, labels[k])
		}
	}
	if len(g.Edges) != 2 || g.Edges[0].Label != "1o ipa\nmore" || g.Edges[1].Label != "a\nb" {
		t.Errorf("edges %+v", g.Edges)
	}
	if len(g.Clusters) != 1 || g.Clusters[0].Label != "Two\ntitles" {
		t.Errorf("clusters %+v", g.Clusters)
	}
}

func TestPropertyQuotes(t *testing.T) {
	t.Parallel()
	src := "flowchart TB\n" +
		"  a@{ shape: rect, label: 'Single, quoted' }\n" +
		"  b@{ shape: rect, label: \"Double, quoted\" }\n" +
		"  c@{ shape: rect, label: 'It''s \"here\"' }\n" +
		"  d@{ shape: rect, label: It's plain }"
	labels, _ := nodeLabels(t, src)
	exp := map[string]string{"a": "Single, quoted", "b": "Double, quoted", "c": `It's "here"`, "d": "It's plain"}
	for k, v := range exp {
		if labels[k] != v {
			t.Errorf("node %s: expected %q, got %q", k, v, labels[k])
		}
	}
}

// TestFrontMatterTitle checks the kinds of chart in which Mermaid 12.3 draws
// no title of the front matter, and zuzu draws none either, with no issue.
// A title statement of such a kind still draws, and another kind draws the
// title of the front matter.
func TestFrontMatterTitle(t *testing.T) {
	t.Parallel()
	const fm = "---\ntitle: Front\n---\n"
	tests := []struct {
		src, exp string
	}{
		{fm + "ishikawa-beta\n  P\n  A\n", ""},
		{fm + "kanban\n  a[A]\n    b[B]\n", ""},
		{fm + "railroad-beta\n  a = terminal(\"b\") ;\n", ""},
		{fm + "railroad-ebnf-beta\n  a = b ;\n", ""},
		{fm + "railroad-abnf-beta\n  a = \"b\" ;\n", ""},
		{fm + "railroad-peg-beta\n  A <- B ;\n", ""},
		{fm + "treeView-beta\n  a\n", ""},
		{fm + "eventmodeling\n  tf 01 ui A\n", ""},
		{fm + "C4Context\n  Person(a, \"A\")\n", ""},
		{fm + "json\n{\"a\": 1}\n", ""},
		{fm + "yaml\na: 1\n", ""},
		{fm + "C4Container\n  Person(a, \"A\")\n", ""},
		{fm + "C4Context\n  title Own\n  Person(a, \"A\")\n", "Own"},
		{fm + "railroad-ebnf-beta\n  title Own\n  a = b ;\n", "Own"},
		{fm + "eventmodeling\n  tf 01 ui A title Own\n", "Own"},
		{fm + "pie\n  \"a\" : 1\n", "Front"},
		{fm + "packet\n  0-3: \"a\"\n", "Front"},
	}
	for _, test := range tests {
		d, err := Read(test.src)
		if err != nil {
			t.Fatal(err)
		}
		b, _, report, err := Chart(d, true)
		if err != nil || len(report) != 0 {
			t.Fatalf("%q: the report %v and the error %v", test.src, report, err)
		}
		var spec struct {
			Title struct {
				Text string `json:"text"`
			} `json:"title"`
		}
		if err := json.Unmarshal(b, &spec); err != nil {
			t.Fatal(err)
		}
		if spec.Title.Text != test.exp {
			t.Errorf("%q: expected the title %q, got %q", test.src, test.exp, spec.Title.Text)
		}
	}
}

func TestCommentsByKind(t *testing.T) {
	t.Parallel()
	// Each line after the keyword, as the reader keeps it. A kind of
	// jison keeps a %% in the middle of a line as text where its text
	// tokens run to the end of the line.
	tests := []struct {
		src  string
		kind string
		want []string
	}{
		{"sequenceDiagram%% c\n  participant A %% c\n  A->>B: 50%% off\n  %% a line", "sequenceDiagram",
			[]string{"participant A %% c", "A->>B: 50%% off"}},
		{"gantt\n  section S %% y\n  Task 50%% a : t1, 2024-01-01, 3d", "gantt",
			[]string{"section S %% y", "Task 50%% a : t1, 2024-01-01, 3d"}},
		{"journey\n  section S\n    Go 50%% x: 5: Me", "journey", []string{"section S", "Go 50%% x: 5: Me"}},
		{"mindmap\n  root %% c", "mindmap", []string{"root %% c"}},
		{"stateDiagram-v2\n  a --> bb %% c\n  a --> b : 50%% off", "stateDiagram-v2", []string{"a --> bb", "a --> b : 50%% off"}},
		{"classDiagram\n  class A %% c\n  A : +int x %% y", "classDiagram", []string{"class A", "A : +int x %% y"}},
		{"zenuml\n  A->B: 50%% off", "zenuml", []string{"A->B: 50%% off"}},
		{"flowchart LR %% c\n  a --> b %% c\n  b[\"x %% y\"]", "flowchart", []string{"a --> b", `b["x %% y"]`}},
	}
	for _, tt := range tests {
		d, err := Read(tt.src)
		if err != nil {
			t.Fatalf("%q: %v", tt.src, err)
		}
		if d.Kind != tt.kind {
			t.Errorf("%q: the kind %q, want %q", tt.src, d.Kind, tt.kind)
		}
		var got []string
		for _, l := range d.Lines {
			got = append(got, l.Text)
		}
		if !slices.Equal(got, tt.want) {
			t.Errorf("%q:\ngot  %q\nwant %q", tt.src, got, tt.want)
		}
	}
}
