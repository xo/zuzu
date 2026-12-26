package mermaid

import (
	"strings"
	"testing"

	"github.com/xo/zuzu/graph"
)

// tagged writes a label that markup read with a letter in brackets for each
// style: b, i, u, s, d for sub and p for sup.
func tagged(s string) string {
	var b strings.Builder
	for _, r := range markedRuns(s) {
		var names []string
		for _, st := range []struct {
			on   bool
			name string
		}{{r.bold, "b"}, {r.italic, "i"}, {r.under, "u"}, {r.strike, "s"}, {r.sub, "d"}, {r.sup, "p"}} {
			if st.on {
				names = append(names, st.name)
			}
		}
		if names == nil {
			b.WriteString(r.text)
			continue
		}
		b.WriteString("[" + strings.Join(names, "") + ":" + r.text + "]")
	}
	return b.String()
}

func TestMarkup(t *testing.T) {
	t.Parallel()
	tests := []struct {
		src    string
		always bool
		want   string
	}{
		{"plain **x** _y_", false, "plain **x** _y_"},
		{"plain **x** _y_", true, "plain [b:x] [i:y]"},
		{"`a **b** _c_`", false, "a [b:b] [i:c]"},
		{"\"`***a***`\"", false, "[bi:a]"},
		{"<b>a</b> <STRONG>b</STRONG> <i>c</i> <em>d</em>", false, "[b:a] [b:b] [i:c] [i:d]"},
		{"<u>a</u><ins>b</ins><s>c</s><strike>d</strike><del>e</del>", false, "[u:ab][s:cde]"},
		{"H<sub>2</sub>O x<sup>2</sup>", false, "H[d:2]O x[p:2]"},
		{"<b>a<i>b</b>c</i>d", false, "[b:a][bi:b][i:c]d"},
		{"<b>open", false, "[b:open]"},
		{"x</b> close", false, "x close"},
		{"<b class='k'>a</b >", false, "[b:a]"},
		{"<span>a</span> List<T>", false, "<span>a</span> List<T>"},
		{"#lt;b#gt;a", false, "<b>a"},
		{"&lt;b&gt; #35; &#35; &amp;amp;", false, "<b> # # &amp;"},
		{"#bogus; &bogus;", false, "#bogus; &bogus;"},
		{`a\nb<br/>c<BR>d`, false, "a\nb\nc\nd"},
		{`$$\nu < <b>$$ x\ny`, false, "$$\\nu < <b>$$ x\ny"},
		{"`a \\* \\_b\\_`", false, "a * _b_"},
		{"`- one\n- two`", false, "• one\n• two"},
		{"a `**b**` c", true, "a `**b**` c"},
		{"Transition1_____", true, "Transition1_____"},
		{"first_name 2 * 3 * 4 __init__", true, "first_name 2 * 3 * 4 [b:init]"},
		{"**open", true, "**open"},
		{"  <b> a </b>  ", false, "[b:a]"},
		{"a" + string(markBase+1) + "b", false, "ab"},
	}
	for _, test := range tests {
		if got := tagged(markup(test.src, test.always)); got != test.want {
			t.Errorf("%q with always %v: expected %q, got %q", test.src, test.always, test.want, got)
		}
	}
}

// TestStyleLabels checks that no label of a graph keeps a mark, and that the
// styles of a label are its runs.
func TestStyleLabels(t *testing.T) {
	t.Parallel()
	d, err := Read("classDiagram\nnamespace N[\"a <b>b</b>\"] {\nclass A[\"x <b>y</b><br>z\"] {\n+m <i>i</i>\n}\n}\nA \"<b>1</b>\" --> B : H<sub>2</sub>O\nnote for A \"<u>n</u>\"\n")
	if err != nil {
		t.Fatal(err)
	}
	g, _, err := Graph(d, true)
	if err != nil {
		t.Fatal(err)
	}
	if c := g.Clusters[0]; c.Label != "a b" || len(c.Runs) != 2 || c.Runs[0].Bold || !c.Runs[1].Bold {
		t.Errorf("expected the title a b with b in bold, got %q %v", c.Label, c.Runs)
	}
	if e := g.Edges[0]; e.Label != "H2O" || len(e.Runs) != 3 || !e.Runs[1].Sub || e.TailLabel != "1" {
		t.Errorf("expected the label H2O with 2 below the line, got %q %v and %q", e.Label, e.Runs, e.TailLabel)
	}
	var a, note *graph.Node
	for _, n := range g.Nodes {
		if n.ID == "A" {
			a = n
		}
		if n.Note {
			note = n
		}
	}
	if note.Label != "n" || !note.Runs[0].Underline {
		t.Errorf("expected a note with a line under it, got %q %v", note.Label, note.Runs)
	}
	// The name has a bold part, so its other parts and its other line are
	// not bold.
	head := a.Fields[0]
	if head.Text != "x y\nz" || head.Runs[0][0].Bold || !head.Runs[0][1].Bold || head.Fonts[1].Bold {
		t.Errorf("expected the name x y and z with only y in bold, got %q %v %v", head.Text, head.Runs, head.Fonts)
	}
	if m := a.Fields[1]; m.Text != "+m i" || !m.Runs[0][1].Italic {
		t.Errorf("expected the member +m i with i in italic, got %q %v", m.Text, m.Runs)
	}
}
