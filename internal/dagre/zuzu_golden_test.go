//go:build amd64 && !amd64.v3

package dagro

// This file is a file of zuzu, not of dagro. It holds the golden test of
// the copy: the layout of a fixed set of graphs must be the same bytes as
// testdata/golden.txt. The file holds the bytes of amd64 below the level v3,
// so the test runs only there. On another machine the compiler can fuse a
// multiply and an add into one instruction, so the bytes can differ. zuzu
// promises the same bytes on one architecture, not across machines (D41).

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

var update = flag.Bool("update", false, "write the golden files again")

// goldenGraph is one graph of the test. Its nodes and its edges name each
// other by id.
type goldenGraph struct {
	name  string
	in    LayoutInput
	edges []goldenEdge
}

// goldenEdge is an edge of a goldenGraph, with the sizes and the place of its
// label.
type goldenEdge struct {
	v, w           string
	minlen, weight float64
	width, height  float64
	labelPos       string
}

// input returns the input of the graph, with its edges by index.
func (g goldenGraph) input() LayoutInput {
	in := g.in
	in.Dagre08, in.NodesFirst = true, true
	index := map[string]int{}
	for i, n := range in.Nodes {
		index[n.ID] = i
	}
	for i, e := range g.edges {
		le := NewLayoutEdge(index[e.v], index[e.w])
		le.Name, le.HasName = strconv.Itoa(i), true
		le.Width, le.Height = e.width, e.height
		if e.minlen != 0 {
			le.Minlen = e.minlen
		}
		if e.weight != 0 {
			le.Weight = e.weight
		}
		if e.labelPos != "" {
			le.LabelPos = e.labelPos
		}
		in.Edges = append(in.Edges, le)
	}
	return in
}

var goldenGraphs = []goldenGraph{{
	name: "chain",
	in: LayoutInput{RankDir: "TB", RankSep: 50, EdgeSep: 20, NodeSep: 50, Nodes: []LayoutNode{
		{ID: "a", Parent: -1, Width: 60, Height: 30},
		{ID: "b", Parent: -1, Width: 60, Height: 30},
		{ID: "c", Parent: -1, Width: 60, Height: 30},
		{ID: "d", Parent: -1, Width: 60, Height: 30},
	}},
	edges: []goldenEdge{{v: "a", w: "b"}, {v: "b", w: "c"}, {v: "a", w: "c", minlen: 2}, {v: "c", w: "d"}, {v: "d", w: "a"}},
}, {
	name: "labels",
	in: LayoutInput{RankDir: "LR", RankSep: 34.375, EdgeSep: 13.75, NodeSep: 34.375, Nodes: []LayoutNode{
		{ID: "start", Parent: -1, Width: 40, Height: 24},
		{ID: "left", Parent: -1, Width: 50, Height: 24},
		{ID: "right", Parent: -1, Width: 60, Height: 24},
		{ID: "end", Parent: -1, Width: 70, Height: 24},
	}},
	edges: []goldenEdge{
		{v: "start", w: "left", width: 30, height: 14, labelPos: "c"},
		{v: "start", w: "right", width: 50, height: 14, labelPos: "c"},
		{v: "left", w: "end", weight: 2},
		{v: "right", w: "end", width: 20, height: 28, labelPos: "r"},
		{v: "start", w: "end"},
	},
}, {
	name: "clusters",
	in: LayoutInput{RankDir: "BT", RankSep: 30, EdgeSep: 20, NodeSep: 20, Nodes: []LayoutNode{
		{ID: "x", Parent: 5, Width: 50, Height: 20},
		{ID: "y", Parent: 6, Width: 50, Height: 20},
		{ID: "z", Parent: 6, Width: 50, Height: 20},
		{ID: "w", Parent: -1, Width: 50, Height: 20},
		{ID: "v", Parent: -1, Width: 50, Height: 20},
		{ID: "outer", Parent: -1},
		{ID: "inner", Parent: 5},
	}},
	edges: []goldenEdge{
		{v: "x", w: "y"},
		{v: "y", w: "z", width: 24, height: 12, labelPos: "c"},
		{v: "z", w: "w"},
		{v: "w", w: "v"},
		{v: "v", w: "x"},
		{v: "w", w: "w", width: 10, height: 10},
	},
}}

// TestGoldenLayouts compares the places of each node and the points and
// the label of each edge with the golden file, byte for byte.
func TestGoldenLayouts(t *testing.T) {
	var b strings.Builder
	f := func(v float64) string { return strconv.FormatFloat(v, 'g', -1, 64) }
	for _, gg := range goldenGraphs {
		in := gg.input()
		var out LayoutOutput
		if err := LayoutTyped(&in, &out); err != nil {
			t.Fatalf("%s: %v", gg.name, err)
		}
		fmt.Fprintf(&b, "graph %s %s %s\n", gg.name, f(out.Width), f(out.Height))
		for i, n := range out.Nodes {
			fmt.Fprintf(&b, "node %s %s %s %s %s\n", in.Nodes[i].ID, f(n.X), f(n.Y), f(n.Width), f(n.Height))
		}
		for i, e := range out.Edges {
			fmt.Fprintf(&b, "edge %s %s %s", gg.edges[i].v, gg.edges[i].w, in.Edges[i].Name)
			if e.HasXY {
				fmt.Fprintf(&b, " label %s %s", f(e.X), f(e.Y))
			}
			for _, p := range e.Points {
				fmt.Fprintf(&b, " %s,%s", f(p.X), f(p.Y))
			}
			b.WriteString("\n")
		}
	}
	path := filepath.Join("testdata", "golden.txt")
	if *update {
		if err := os.MkdirAll("testdata", 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(b.String()), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := b.String(); got != string(want) {
		t.Errorf("the layouts differ from %s. Run go test -run TestGoldenLayouts -update on amd64 below the level v3 to write it again, if the change is on purpose.\ngot:\n%s", path, got)
	}
}
