package graph

import (
	"math"
	"strings"
	"testing"
)

// packInput returns a graph of a chain of three nodes and n nodes with no
// edge, each 100 by 60.
func packInput(n int) LayoutInput {
	in := LayoutInput{Edges: []LayoutEdge{{Source: "a", Target: "b"}, {Source: "b", Target: "c"}}}
	for _, id := range []string{"a", "b", "c"} {
		in.Nodes = append(in.Nodes, LayoutNode{ID: id, Width: 100, Height: 60})
	}
	for i := range n {
		in.Nodes = append(in.Nodes, LayoutNode{ID: "x" + string(rune('a'+i)), Width: 100, Height: 60})
	}
	return in
}

// TestPackLayKeepsThePartsApart checks that Pack lays out each connected
// part on its own, puts no node on another, keeps each edge on its nodes,
// and makes a box close to the ratio (D64).
func TestPackLayKeepsThePartsApart(t *testing.T) {
	t.Parallel()
	in := packInput(20)
	whole, err := Layered().Lay(in)
	if err != nil {
		t.Fatal(err)
	}
	p := &Pack{Ratio: 4.0 / 3}
	l, err := p.Lay(Layered(), in)
	if err != nil {
		t.Fatal(err)
	}
	if r := whole.Width / whole.Height; r < 5 {
		t.Fatalf("expected a strip without packing, got the ratio %v", r)
	}
	if r := l.Width / l.Height; r < 0.8 || r > 2.2 {
		t.Errorf("expected a ratio close to 4:3, got %vx%v", l.Width, l.Height)
	}
	for i, a := range l.Nodes {
		if a.X-a.Width/2 < -1e-9 || a.Y-a.Height/2 < -1e-9 || a.X+a.Width/2 > l.Width+1e-9 || a.Y+a.Height/2 > l.Height+1e-9 {
			t.Errorf("node %d at %v is outside %vx%v", i, a, l.Width, l.Height)
		}
		for j, b := range l.Nodes[i+1:] {
			if math.Abs(a.X-b.X) < (a.Width+b.Width)/2 && math.Abs(a.Y-b.Y) < (a.Height+b.Height)/2 {
				t.Errorf("node %d at %v overlaps node %d at %v", i, a, i+1+j, b)
			}
		}
	}
	for i, e := range l.Edges {
		src, dst := l.Nodes[i], l.Nodes[i+1]
		first, last := e.Points[0], e.Points[len(e.Points)-1]
		if math.Abs(first[0]-src.X) > src.Width/2+1 || math.Abs(last[0]-dst.X) > dst.Width/2+1 {
			t.Errorf("edge %d from %v to %v does not join its nodes at %v and %v", i, first, last, src, dst)
		}
		if !strings.HasPrefix(e.Path, "M"+num(first[0])+","+num(first[1])) {
			t.Errorf("edge %d: the path %q does not start at %v", i, e.Path, first)
		}
	}
	// The chain is the tallest part, so it comes first, at the top left.
	if a := l.Nodes[0]; a.X != 50 || a.Y != 30 {
		t.Errorf("expected the chain at the top left, got a at %v, %v", a.X, a.Y)
	}
}

// TestPackLayOnePart checks that a graph of one part, a nil Pack and a
// layout in lanes lay out with the engine alone.
func TestPackLayOnePart(t *testing.T) {
	t.Parallel()
	in := packInput(0)
	want, err := Layered().Lay(in)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range []*Pack{nil, {}} {
		got, err := p.Lay(Layered(), in)
		if err != nil {
			t.Fatal(err)
		}
		if got.Width != want.Width || got.Height != want.Height {
			t.Errorf("%v: expected %vx%v, got %vx%v", p, want.Width, want.Height, got.Width, got.Height)
		}
	}
}

// TestPackArray checks the grid of PackArray: its count, its order by
// rows or by columns, and the alignment of a part in its cell.
func TestPackArray(t *testing.T) {
	t.Parallel()
	boxes := [][2]float64{{10, 10}, {20, 20}, {10, 10}, {10, 10}, {10, 10}}
	for _, tt := range []struct {
		p    Pack
		want [][2]float64
	}{
		{Pack{Count: 2}, [][2]float64{{0, 5}, {15, 0}, {0, 25}, {20, 25}, {0, 40}}},
		{Pack{Count: 2, Align: "lt"}, [][2]float64{{0, 0}, {15, 0}, {0, 25}, {15, 25}, {0, 40}}},
		{Pack{Count: 2, ColumnMajor: true, Align: "rb"}, [][2]float64{{10, 0}, {0, 15}, {25, 0}, {25, 25}, {40, 0}}},
	} {
		got := tt.p.grid(boxes, 5, 1)
		for i := range got {
			if got[i] != tt.want[i] {
				t.Errorf("%+v: expected %v, got %v", tt.p, tt.want, got)
				break
			}
		}
	}
	// With no count, the grid of 36 equal squares at the ratio 1 is 6 by 6.
	var squares [][2]float64
	for range 36 {
		squares = append(squares, [2]float64{10, 10})
	}
	got := (&Pack{}).grid(squares, 0, 1)
	if got[5] != [2]float64{50, 0} || got[6] != [2]float64{0, 10} {
		t.Errorf("expected 6 columns, got %v and %v", got[5], got[6])
	}
}

// TestConnectedParts checks what holds a part together: an edge, a cluster
// at the top with the clusters in it, a group of the same rank, and an
// edge to a cluster. A cluster with no node stops the split.
func TestConnectedParts(t *testing.T) {
	t.Parallel()
	in := LayoutInput{
		Nodes: []LayoutNode{
			{ID: "a"}, {ID: "b", Cluster: "inner"}, {ID: "c", Cluster: "outer"},
			{ID: "d", Rank: "r"}, {ID: "e", Rank: "r"}, {ID: "f"}, {ID: "g"},
		},
		Edges:    []LayoutEdge{{Source: "f", Target: "outer"}},
		Clusters: []LayoutCluster{{ID: "outer"}, {ID: "inner", Parent: "outer"}},
	}
	parts := connectedParts(&in)
	var got []string
	for _, p := range parts {
		var ids []string
		for _, i := range p.nodes {
			ids = append(ids, in.Nodes[i].ID)
		}
		got = append(got, strings.Join(ids, ""))
	}
	if strings.Join(got, " ") != "a bcf de g" {
		t.Errorf("expected the parts a bcf de g, got %v", got)
	}
	if c := parts[1].clusters; len(c) != 2 || len(parts[1].edges) != 1 {
		t.Errorf("expected both clusters and the edge in the part bcf, got %v", parts[1])
	}
	in.Clusters = append(in.Clusters, LayoutCluster{ID: "empty"})
	if parts := connectedParts(&in); parts != nil {
		t.Errorf("expected no split with an empty cluster, got %v", parts)
	}
}

// TestShiftPath checks that shiftPath moves each absolute point of a path
// and keeps each relative one.
func TestShiftPath(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct{ in, want string }{
		{"M1,2C3,4 5,6 7,8", "M11,22C13,24 15,26 17,28"},
		{"M0,0L1,1L2,2Z", "M10,20L11,21L12,22Z"},
		{"m1 2l3 4", "m11 22l3 4"},
		{"M0,0H5V6h1v1", "M10,20H15V26h1v1"},
		{"M0,0A5,5 0 0,1 10,10", "M10,20A5,5 0 0,1 20,30"},
		{"M1e1,-2.5Q0,0 1,1", "M20,17.5Q10,20 11,21"},
		{"", ""},
	} {
		if got := shiftPath(tt.in, 10, 20); got != tt.want {
			t.Errorf("shiftPath(%q): expected %q, got %q", tt.in, tt.want, got)
		}
	}
}

// TestReadPack checks the parameter pack of the transform of a layout.
func TestReadPack(t *testing.T) {
	t.Parallel()
	want := &Pack{Mode: PackArray, Margin: 8, Ratio: 2, Count: 3, ColumnMajor: true, Align: "tl"}
	got, ok := ReadPack(want.param())
	if !ok || *got != *want {
		t.Errorf("expected %+v, got %+v, %v", want, got, ok)
	}
	if p, ok := ReadPack(true); !ok || p == nil || *p != (Pack{}) {
		t.Errorf("expected the defaults for true, got %+v, %v", p, ok)
	}
	if p, ok := ReadPack(false); !ok || p != nil {
		t.Errorf("expected nil for false, got %+v, %v", p, ok)
	}
	for _, v := range []any{"yes", map[string]any{"mode": "node"}, map[string]any{"count": 1.5}, map[string]any{"align": "x"}, map[string]any{"size": 1.0}} {
		if _, ok := ReadPack(v); ok {
			t.Errorf("expected %v to be invalid", v)
		}
	}
}
