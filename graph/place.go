package graph

import (
	"cmp"
	"math"
	"slices"
	"strconv"

	"github.com/xo/zuzu/internal/shape"
)

// separation returns the least distance between the centers of two
// vertices next to each other in a rank: half of each width, the space
// between nodes or between edges, and the padding of each cluster border
// between them.
func (l *layout) separation(u, v int) float64 {
	a, b := l.vs[u], l.vs[v]
	gap := l.sep.node
	switch {
	case a.dummy && b.dummy:
		gap = l.sep.edge
	case a.dummy || b.dummy:
		gap = (l.sep.node + l.sep.edge) / 2
	}
	loop := 0.0
	switch {
	case l.in.Direction == LR || l.in.Direction == RL:
		// The loops of a node go above it, at its left before the
		// layout turns.
		if v < len(l.loopw) {
			loop = l.loopw[v]
		}
	case u < len(l.loopw):
		// The loops of a node go at its right.
		loop = l.loopw[u]
	}
	if a.border != 0 || b.border != 0 {
		// A border keeps the padding of its cluster from what is inside,
		// and the space between nodes from what is outside.
		inner := a.border == -1 || b.border == 1
		if a.border != 0 && b.border != 0 {
			inner = a.border == -1 && b.border == 1
		}
		if inner {
			return (a.w+b.w)/2 + l.sep.pad + loop
		}
		// In LR and RL the title of a cluster lies outside its left
		// border, across the ranks (clusterBoxes), so the left border of
		// a cluster also keeps the title from what is before it.
		title := 0.0
		if b.border == -1 && (l.in.Direction == LR || l.in.Direction == RL) {
			title = l.in.Clusters[b.cluster].TitleHeight
		}
		return (a.w+b.w)/2 + l.sep.edge + title + loop
	}
	return (a.w+b.w)/2 + gap + loop
}

// place sets x and y of each vertex: x by Brandes and Köpf, the balance of
// four alignments, and y from the heights of the ranks.
func (l *layout) place() {
	n := len(l.vs)
	conflict := l.conflicts()
	var xs [4][]float64
	for d := range 4 {
		downward, leftward := d < 2, d%2 == 0
		layers := l.copyLayers()
		if !leftward {
			for _, ly := range layers {
				slices.Reverse(ly)
			}
		}
		pred, predW := l.up, l.upW
		if !downward {
			slices.Reverse(layers)
			pred, predW = l.down, l.downW
		}
		pos := make([]int, n)
		for _, ly := range layers {
			for i, v := range ly {
				pos[v] = i
			}
		}
		root, align := l.align(layers, pred, predW, pos, conflict)

		x := l.compact(layers, root, align, pos, leftward)
		if !leftward {
			for i := range x {
				x[i] = -x[i]
			}
		}
		xs[d] = x
	}
	// Shift the four to the one of the least width, the left ones to its
	// left and the right ones to its right, and take the mean of the four.
	// The four keep the same order in each rank, so their mean keeps every
	// separation, and a block that is straight in each, such as the border
	// of a cluster, stays straight.
	smallest, sw := 0, math.Inf(1)
	lo, hi := make([]float64, 4), make([]float64, 4)
	for d := range 4 {
		lo[d], hi[d] = math.Inf(1), math.Inf(-1)
		for v := range n {
			lo[d] = math.Min(lo[d], xs[d][v]-l.vs[v].w/2)
			hi[d] = math.Max(hi[d], xs[d][v]+l.vs[v].w/2)
		}
		if hi[d]-lo[d] < sw {
			smallest, sw = d, hi[d]-lo[d]
		}
	}
	for d := range 4 {
		shift := lo[smallest] - lo[d]
		if d%2 == 1 {
			shift = hi[smallest] - hi[d]
		}
		for v := range n {
			xs[d][v] += shift
		}
	}
	l.x = make([]float64, n)
	for v := range n {
		l.x[v] = (xs[0][v] + xs[1][v] + xs[2][v] + xs[3][v]) / 4
	}
	l.placeRanks()
}

// conflicts marks the edges of the first type: an edge of a node that
// crosses an inner segment, an edge between two dummies, so that the long
// edges stay straight.
func (l *layout) conflicts() map[[2]int]bool {
	marked := map[[2]int]bool{}
	inner := func(v int) int {
		if !l.vs[v].dummy {
			return -1
		}
		for _, u := range l.up[v] {
			if l.vs[u].dummy {
				return u
			}
		}
		return -1
	}
	for r := 1; r+1 <= len(l.layers)-1; r++ {
		upper, lower := l.layers[r], l.layers[r+1]
		k0, li := 0, 0
		for l1, v := range lower {
			iu := inner(v)
			if l1 != len(lower)-1 && iu < 0 {
				continue
			}
			k1 := len(upper) - 1
			if iu >= 0 {
				k1 = l.vs[iu].order
			}
			for ; li <= l1; li++ {
				w := lower[li]
				for _, u := range l.up[w] {
					k := l.vs[u].order
					if (k < k0 || k > k1) && (!l.vs[u].dummy || !l.vs[w].dummy) {
						marked[[2]int{u, w}] = true
					}
				}
			}
			k0 = k1
		}
	}
	return marked
}

// align joins each vertex to a median neighbor in the rank before, as a
// block, when no conflict forbids it and the join crosses no join made
// before it in the rank. The median counts each neighbor by the weight of
// its edge, so that a heavy edge stays straight, as in dot. The borders of
// the clusters join first, so that each border is straight where it can be.
func (l *layout) align(layers [][]int, pred [][]int, predW [][]float64, pos []int, conflict map[[2]int]bool) ([]int, []int) {
	n := len(l.vs)
	root := make([]int, n)
	align := make([]int, n)
	for v := range n {
		root[v], align[v] = v, v
	}
	marked := func(u, v int) bool {
		return conflict[[2]int{u, v}] || conflict[[2]int{v, u}]
	}
	for _, ly := range layers {
		var made [][2]int
		crosses := func(u, v int) bool {
			for _, p := range made {
				if (pos[u] < p[0]) != (pos[v] < p[1]) || pos[u] == p[0] || pos[v] == p[1] {
					return true
				}
			}
			return false
		}
		join := func(u, v int) {
			align[u] = v
			root[v] = root[u]
			align[v] = root[v]
			made = append(made, [2]int{pos[u], pos[v]})
		}
		for _, v := range ly {
			if l.vs[v].border == 0 {
				continue
			}
			for _, u := range pred[v] {
				if l.vs[u].border == l.vs[v].border && l.vs[u].cluster == l.vs[v].cluster && align[v] == v && !crosses(u, v) {
					join(u, v)
				}
			}
		}
		// The vertices whose median edges weigh the most join first, so
		// that a heavy edge wins over a light one that crosses it. With
		// equal weights, they join from left to right.
		type cand struct {
			v, lo, hi int
			w         float64
		}
		var cands []cand
		for _, v := range ly {
			if l.vs[v].border != 0 || len(pred[v]) == 0 {
				continue
			}
			lo, hi := weightedMedians(pred[v], predW[v], pos)
			if lo < 0 {
				// Every edge to the rank before weighs 0, so none pulls
				// the vertex into line.
				continue
			}
			w := 0.0
			for k, u := range pred[v] {
				if u == lo || u == hi {
					w = math.Max(w, predW[v][k])
				}
			}
			cands = append(cands, cand{v, lo, hi, w})
		}
		slices.SortStableFunc(cands, func(a, b cand) int { return cmp.Compare(b.w, a.w) })
		for _, c := range cands {
			v, lo, hi := c.v, c.lo, c.hi
			for _, u := range []int{lo, hi} {
				if align[v] != v {
					break
				}
				if !marked(u, v) && !crosses(u, v) {
					join(u, v)
				}
				if lo == hi {
					break
				}
			}
		}
	}
	return root, align
}

// weightedMedians returns the lower and the upper weighted median of the
// neighbors of a vertex, in the order of pos, with the weight of the edge to
// each. With equal weights they are the two middle neighbors, or the one
// middle neighbor twice. A neighbor whose edge weighs 0 is never a median,
// and both are -1 when every edge weighs 0.
func weightedMedians(nb []int, w []float64, pos []int) (int, int) {
	idx := make([]int, len(nb))
	total := 0.0
	for i := range nb {
		idx[i] = i
		total += w[i]
	}
	if !(total > 0) {
		return -1, -1
	}
	slices.SortStableFunc(idx, func(a, b int) int { return pos[nb[a]] - pos[nb[b]] })
	lo, hi := -1, -1
	sum := 0.0
	for _, i := range idx {
		sum += w[i]
		if lo < 0 && sum >= total/2 {
			lo = nb[i]
		}
		if sum > total/2 {
			hi = nb[i]
			break
		}
	}
	return lo, hi
}

// compact places the blocks: a graph of the blocks with an edge from the
// block of each vertex to the block of the next one in its rank, each as
// long as their separation, places each block as far left as the edges
// allow, and then as far right as the blocks after it allow.
func (l *layout) compact(layers [][]int, root, _ []int, _ []int, leftward bool) []float64 {
	n := len(l.vs)
	type bedge struct {
		to  int
		gap float64
	}
	out := map[int][]bedge{}
	in := map[int][]bedge{}
	for _, ly := range layers {
		for i := 1; i < len(ly); i++ {
			a, b := root[ly[i-1]], root[ly[i]]
			// The layers of a pass to the right run from right to left,
			// and separation takes the left vertex first.
			g := l.separation(ly[i-1], ly[i])
			if !leftward {
				g = l.separation(ly[i], ly[i-1])
			}
			out[a] = append(out[a], bedge{b, g})
			in[b] = append(in[b], bedge{a, g})
		}
	}
	var blocks []int
	for v := range n {
		if root[v] == v {
			blocks = append(blocks, v)
		}
	}
	// A topological order of the blocks.
	indeg := map[int]int{}
	for _, b := range blocks {
		for _, e := range out[b] {
			indeg[e.to]++
		}
	}
	var queue, topo []int
	for _, b := range blocks {
		if indeg[b] == 0 {
			queue = append(queue, b)
		}
	}
	for len(queue) > 0 {
		b := queue[0]
		queue = queue[1:]
		topo = append(topo, b)
		for _, e := range out[b] {
			indeg[e.to]--
			if indeg[e.to] == 0 {
				queue = append(queue, e.to)
			}
		}
	}
	bx := map[int]float64{}
	for _, b := range topo {
		x := 0.0
		for _, e := range in[b] {
			x = math.Max(x, bx[e.to]+e.gap)
		}
		bx[b] = x
	}
	for _, b := range slices.Backward(topo) {
		if len(out[b]) == 0 {
			continue
		}
		m := math.Inf(1)
		for _, e := range out[b] {
			m = math.Min(m, bx[e.to]-e.gap)
		}
		bx[b] = math.Max(bx[b], m)
	}
	x := make([]float64, n)
	for v := range n {
		x[v] = bx[root[v]]
	}
	return x
}

// placeRanks sets y of each vertex at the middle of its rank. The space
// between two ranks holds the padding and the titles of the clusters that
// end above it and start below it.
func (l *layout) placeRanks() {
	in := l.in
	h := make([]float64, len(l.layers))
	for r, ly := range l.layers {
		for _, v := range ly {
			h[r] = math.Max(h[r], l.vs[v].h)
		}
	}
	nc := len(in.Clusters)
	minR, maxR := make([]int, nc), make([]int, nc)
	for c := range nc {
		minR[c], maxR[c] = math.MaxInt, -1
	}
	for _, v := range l.vs {
		if v.dummy {
			continue
		}
		for c := v.cluster; c >= 0; c = l.cparent[c] {
			minR[c] = min(minR[c], v.rank)
			maxR[c] = max(maxR[c], v.rank)
		}
	}
	title := func(c int) float64 {
		if in.Direction == LR || in.Direction == RL {
			return 0
		}
		return in.Clusters[c].TitleHeight
	}
	// need returns the space that a cluster and the clusters inside it
	// that start, or end, in the same rank need at that side.
	var need func(c int, start bool) float64
	need = func(c int, start bool) float64 {
		inner := 0.0
		for d := range nc {
			if l.cparent[d] != c {
				continue
			}
			if start && minR[d] == minR[c] || !start && maxR[d] == maxR[c] {
				inner = math.Max(inner, need(d, start))
			}
		}
		top := l.sep.pad
		if start == (in.Direction != BT) {
			top += title(c)
		}
		return top + inner
	}
	ends := l.endRoom()
	l.y = make([]float64, len(l.vs))
	ys := make([]float64, len(l.layers))
	for r := range l.layers {
		if r == 0 {
			ys[r] = h[0] / 2
			continue
		}
		above, below := 0.0, 0.0
		for c := range nc {
			p := l.cparent[c]
			outer := p < 0 || minR[p] != minR[c]
			if outer && minR[c] == r {
				below = math.Max(below, need(c, true))
			}
			outerEnd := p < 0 || maxR[p] != maxR[c]
			if outerEnd && maxR[c] == r-1 {
				above = math.Max(above, need(c, false))
			}
		}
		gap := math.Max(l.sep.rank, above+below+l.sep.rank/2)
		gap = math.Max(gap, ends[r])
		ys[r] = ys[r-1] + h[r-1]/2 + gap + h[r]/2
	}
	for v := range l.vs {
		l.y[v] = ys[l.vs[v].rank]
	}
}

// endRoom returns the space that the labels at the ends of the edges
// need between each rank and the rank before it. Such a label sits beside
// its edge, between the rank of its end and the next rank along the edge,
// so the space between the two holds it, and both labels of an edge that
// spans one rank.
func (l *layout) endRoom() []float64 {
	room := make([]float64, len(l.layers))
	sideways := l.in.Direction == LR || l.in.Direction == RL
	along := func(w, h float64) float64 {
		if !(w > 0) {
			return 0
		}
		if sideways {
			return w + endAlong
		}
		return h + endAlong
	}
	for i, e := range l.in.Edges {
		ch := l.chains[i]
		if l.flat[i] || len(ch) < 2 {
			continue
		}
		top, bottom := along(e.TailLabelWidth, e.TailLabelHeight), along(e.HeadLabelWidth, e.HeadLabelHeight)
		if l.flip[i] {
			top, bottom = bottom, top
		}
		first, last := l.vs[ch[1]].rank, l.vs[ch[len(ch)-1]].rank
		if len(ch) == 2 {
			if top+bottom > 0 {
				room[last] = math.Max(room[last], top+bottom+endAlong*2)
			}
			continue
		}
		if top > 0 {
			room[first] = math.Max(room[first], top+endAlong*2)
		}
		if bottom > 0 {
			room[last] = math.Max(room[last], bottom+endAlong*2)
		}
	}
	return room
}

// titleRoom widens each cluster whose title, with the padding on each
// side, is wider than its box, as Mermaid makes the box wider. In TB and
// BT it moves each vertex right of the middle of the cluster to the right,
// and each vertex left of it to the left, by half of what is missing, so
// the order and the gaps of each rank stay, and no gap gets smaller. In LR
// and RL the title runs along the ranks, so it moves each rank after the
// last rank of the cluster on by what is missing (sideTitleRoom). The
// innermost clusters go first, so an outer cluster sees the width of the
// clusters in it.
func (l *layout) titleRoom() {
	in := l.in
	if len(in.Clusters) == 0 {
		return
	}
	pad := in.ClusterPadding
	if pad <= 0 {
		pad = 12
	}
	order := make([]int, len(in.Clusters))
	for c := range order {
		order[c] = c
	}
	slices.SortStableFunc(order, func(a, b int) int { return cmp.Compare(l.cdepth[b], l.cdepth[a]) })
	if in.Direction == LR || in.Direction == RL {
		l.sideTitleRoom(order, pad)
		return
	}
	for _, c := range order {
		x1, x2 := math.Inf(1), math.Inf(-1)
		for v, vt := range l.vs {
			if vt.border != 0 && vt.cluster == c {
				x1, x2 = math.Min(x1, l.x[v]), math.Max(x2, l.x[v])
			}
		}
		d := in.Clusters[c].TitleWidth + 2*pad - (x2 - x1)
		if x1 > x2 || d <= 0 {
			continue
		}
		mid := (x1 + x2) / 2
		for v := range l.x {
			switch {
			case l.x[v] > mid:
				l.x[v] += d / 2
			case l.x[v] < mid:
				l.x[v] -= d / 2
			}
		}
	}
}

// sideTitleRoom makes room for the titles of the clusters of a layout LR
// or RL, in the order of order. The box of a cluster runs across its
// ranks, from the top of its first rank to the bottom of its last, with
// the padding of a cluster at each end, as clusterBoxes draws it. When the
// title and its padding are longer, each vertex of a later rank moves on by
// what is missing.
func (l *layout) sideTitleRoom(order []int, pad float64) {
	in := l.in
	for _, c := range order {
		minR, maxR := math.MaxInt, -1
		for _, vt := range l.vs {
			if vt.border != 0 && vt.cluster == c {
				minR, maxR = min(minR, vt.rank), max(maxR, vt.rank)
			}
		}
		if maxR < 0 {
			continue
		}
		top, bottom := math.Inf(1), math.Inf(-1)
		for v, vt := range l.vs {
			if vt.rank == minR {
				top = math.Min(top, l.y[v]-vt.h/2)
			}
			if vt.rank == maxR {
				bottom = math.Max(bottom, l.y[v]+vt.h/2)
			}
		}
		d := in.Clusters[c].TitleWidth + 2*pad - (bottom - top + 2*l.sep.pad)
		if d <= 0 {
			continue
		}
		for v, vt := range l.vs {
			if vt.rank > maxR {
				l.y[v] += d
			}
		}
		if l.titleLong == nil {
			l.titleLong = map[int]float64{}
		}
		l.titleLong[c] = d
	}
}

// result maps the places to the direction of the layout and routes the
// edges.
func (l *layout) result(ids map[string]int, _ bool) *Layout {
	in := l.in
	tf := func(x, y float64) (float64, float64) {
		switch in.Direction {
		case BT:
			return x, -y
		case LR:
			return y, x
		case RL:
			return -y, x
		}
		return x, y
	}
	size := func(w, h float64) (float64, float64) {
		if in.Direction == LR || in.Direction == RL {
			return h, w
		}
		return w, h
	}
	out := &Layout{Nodes: make([]NodePlace, len(in.Nodes)), Edges: make([]EdgePlace, len(in.Edges)), Clusters: make([]ClusterPlace, len(in.Clusters))}
	for i := range in.Nodes {
		v := l.vs[i]
		x, y := tf(l.x[i], l.y[i])
		w, h := size(v.w, v.h)
		out.Nodes[i] = NodePlace{X: x, Y: y, Width: w, Height: h, Rank: v.rank, Order: v.order}
	}
	l.clusterBoxes(out, tf)
	l.routes(out, ids, tf)
	spreadEnds(in, out, ids)
	placeLabels(in, out)
	l.normalize(out)
	return out
}

// clusterBoxes sets the box of each cluster: across the ranks from its
// left border to its right border, and along them from the top of its
// first rank to the bottom of its last, with its padding and room for its
// title at its top.
func (l *layout) clusterBoxes(out *Layout, tf func(x, y float64) (float64, float64)) {
	in := l.in
	nc := len(in.Clusters)
	x1, x2 := make([]float64, nc), make([]float64, nc)
	minR, maxR := make([]int, nc), make([]int, nc)
	for c := range nc {
		x1[c], x2[c] = math.Inf(1), math.Inf(-1)
		minR[c], maxR[c] = math.MaxInt, -1
	}
	for v, vt := range l.vs {
		if vt.border == 0 {
			continue
		}
		c := vt.cluster
		x1[c], x2[c] = math.Min(x1[c], l.x[v]), math.Max(x2[c], l.x[v])
		minR[c], maxR[c] = min(minR[c], vt.rank), max(maxR[c], vt.rank)
	}
	rankTop := map[int]float64{}
	rankBottom := map[int]float64{}
	for v, vt := range l.vs {
		t, b := l.y[v]-vt.h/2, l.y[v]+vt.h/2
		if old, ok := rankTop[vt.rank]; !ok || t < old {
			rankTop[vt.rank] = t
		}
		if old, ok := rankBottom[vt.rank]; !ok || b > old {
			rankBottom[vt.rank] = b
		}
	}
	// The depth of the clusters inside a cluster that share its first or
	// its last rank, whose padding and titles it holds too.
	var stack func(c int, first bool) float64
	stack = func(c int, first bool) float64 {
		inner := 0.0
		for d := range nc {
			if l.cparent[d] == c && (first && minR[d] == minR[c] || !first && maxR[d] == maxR[c]) {
				inner = math.Max(inner, stack(d, first))
			}
		}
		s := l.sep.pad + inner
		if first == (in.Direction != BT) && in.Direction != LR && in.Direction != RL {
			s += in.Clusters[c].TitleHeight
		}
		return s
	}
	for c := range nc {
		if maxR[c] < 0 {
			// A cluster that holds no node has no box.
			continue
		}
		bx1, bx2 := x1[c], x2[c]
		by1 := rankTop[minR[c]] - stack(c, true)
		by2 := rankBottom[maxR[c]] + stack(c, false) + l.titleLong[c]
		if in.Direction == LR || in.Direction == RL {
			// The title is at the top of the cluster, which is its left
			// across the ranks.
			bx1 -= in.Clusters[c].TitleHeight
		}
		ax, ay := tf(bx1, by1)
		bx, by := tf(bx2, by2)
		X1, Y1, X2, Y2 := math.Min(ax, bx), math.Min(ay, by), math.Max(ax, bx), math.Max(ay, by)
		pad := in.ClusterPadding
		if pad <= 0 {
			pad = 12
		}
		out.Clusters[c] = ClusterPlace{
			X: X1, Y: Y1, Width: X2 - X1, Height: Y2 - Y1, Depth: l.cdepth[c],
			TitleX: X1 + pad, TitleY: Y1 + pad/2 + in.Clusters[c].TitleTop,
		}
	}
}

// clip returns the point where the line from the center of a node toward
// a point meets the border of the node.
func clip(n NodePlace, kind string, px, py float64) (float64, float64) {
	dx, dy := px-n.X, py-n.Y
	if dx == 0 && dy == 0 {
		return n.X, n.Y
	}
	t := outline(n, kind, dx, dy)
	if t >= 1 || math.IsNaN(t) {
		return px, py
	}
	return n.X + t*dx, n.Y + t*dy
}

// outline returns where the line from the center of a node toward the
// center plus dx, dy meets the border of its shape, as a part of dx, dy:
// below 1 for a point outside the shape, 1 on its border and above 1
// inside it. A shape with its label under its figure has the border of its
// figure, and a person the border of its head and its body.
func outline(n NodePlace, kind string, dx, dy float64) float64 {
	hw, hh := n.Width/2, n.Height/2
	if LabelBelow(kind) {
		kind, hw, hh = figureOutline(kind)
	}
	var t float64
	switch kind {
	case person:
		t = cross(personPolygon(n.Width, n.Height), dx, dy)
	case "ellipse", "circle", "doublecircle", "oval", "point", "bullseye", mcircle, "fr-circ", "cross-circ", "cloud", "bang", businessEllipse:
		t = 1 / math.Sqrt(dx*dx/(hw*hw)+dy*dy/(hh*hh))
	case "diamond", "rhombus", mdiamond:
		t = 1 / (math.Abs(dx)/hw + math.Abs(dy)/hh)
	default:
		if p, ok := readPolygon(kind); ok {
			t = cross(p.scaled(n.Width, n.Height), dx, dy)
			break
		}
		t = math.Inf(1)
		if dx != 0 {
			t = hw / math.Abs(dx)
		}
		if dy != 0 {
			t = math.Min(t, hh/math.Abs(dy))
		}
	}
	return t
}

// end returns the end of an edge at a node: the border of its shape on
// the line to a point, or, at a port, the border of its box on the line
// from the port to the point.
func end(n NodePlace, kind string, port []float64, to [2]float64) (float64, float64) {
	if len(port) != 2 {
		return clip(n, kind, to[0], to[1])
	}
	px, py := n.X+port[0], n.Y+port[1]
	dx, dy := to[0]-px, to[1]-py
	t := 1.0
	if dx != 0 {
		bx := n.X + math.Copysign(n.Width/2, dx)
		t = math.Min(t, (bx-px)/dx)
	}
	if dy != 0 {
		by := n.Y + math.Copysign(n.Height/2, dy)
		t = math.Min(t, (by-py)/dy)
	}
	return px + max(t, 0)*dx, py + max(t, 0)*dy
}

// facing returns a port with no side on the border of the node n, on the
// side in the direction d, and that direction as its side. It returns a
// port that has a side, or no port, as it is.
func facing(n NodePlace, port, side, d []float64) ([]float64, []float64) {
	if len(port) != 2 || len(side) == 2 || (d[0] == 0 && d[1] == 0) {
		return port, side
	}
	if math.Abs(d[0]) >= math.Abs(d[1]) {
		return []float64{math.Copysign(n.Width/2, d[0]), port[1]}, []float64{math.Copysign(1, d[0]), 0}
	}
	return []float64{port[0], math.Copysign(n.Height/2, d[1])}, []float64{0, math.Copysign(1, d[1])}
}

// sides moves an end of a route at a port on a side onto the port, with a
// point out of the side before it, so that the route leaves the side in its
// direction. It returns the route and the new index of the point at, which
// a point at the start moves on by one.
func sides(pts [][2]float64, at int, na, nb NodePlace, e LayoutEdge, rankSep float64) ([][2]float64, int) {
	k := math.Min(rankSep/2, 18)
	if len(e.SourcePort) == 2 && len(e.SourceSide) == 2 {
		p := [2]float64{na.X + e.SourcePort[0], na.Y + e.SourcePort[1]}
		q := [2]float64{p[0] + e.SourceSide[0]*k, p[1] + e.SourceSide[1]*k}
		pts = append([][2]float64{p, q}, pts[1:]...)
		if at >= 0 {
			at++
		}
	}
	if len(e.TargetPort) == 2 && len(e.TargetSide) == 2 {
		p := [2]float64{nb.X + e.TargetPort[0], nb.Y + e.TargetPort[1]}
		q := [2]float64{p[0] + e.TargetSide[0]*k, p[1] + e.TargetSide[1]*k}
		pts = append(pts[:len(pts)-1], q, p)
	}
	return pts, at
}

// routes sets the route of each edge: the points of its chain, clipped at
// the borders of its ends, as a cubic B-spline. A loop goes around the
// right of its node, and edges between the same two nodes spread apart.
func (l *layout) routes(out *Layout, ids map[string]int, tf func(x, y float64) (float64, float64)) {
	in := l.in
	type pair struct{ a, b int }
	seen := map[pair]int{}
	// direct holds the edges of each pair of nodes that go straight from
	// one node to the other, with no point between them and no port.
	direct := map[pair][]int{}
	for i, e := range in.Edges {
		a, b := ids[e.Source], ids[e.Target]
		if a != b && l.straight(i, a, b) && e.SourcePort == nil && e.TargetPort == nil {
			k := pair{min(a, b), max(a, b)}
			direct[k] = append(direct[k], i)
		}
	}
	// rankH holds the height of each rank, the height of its tallest
	// vertex.
	rankH := make([]float64, len(l.layers))
	for r, ly := range l.layers {
		for _, v := range ly {
			rankH[r] = math.Max(rankH[r], l.vs[v].h)
		}
	}
	for i, e := range in.Edges {
		a, b := ids[e.Source], ids[e.Target]
		na, nb := out.Nodes[a], out.Nodes[b]
		ep := &out.Edges[i]
		if a == b {
			l.loop(ep, na, in.Nodes[a].Shape, e)
			continue
		}
		if !l.flat[i] {
			// A port with no side takes the side of its node that faces
			// the rank of the other end, as in Graphviz, so that the edge
			// runs between the ranks and not across the nodes of a rank.
			ox, oy := tf(0, 0)
			dx, dy := tf(0, 1)
			d := []float64{dx - ox, dy - oy}
			if l.flip[i] {
				d = []float64{-d[0], -d[1]}
			}
			e.SourcePort, e.SourceSide = facing(na, e.SourcePort, e.SourceSide, d)
			e.TargetPort, e.TargetSide = facing(nb, e.TargetPort, e.TargetSide, []float64{-d[0], -d[1]})
		}
		// A point of a long edge in a rank between its ends takes a point
		// at the top and at the bottom of the rank too, so that the
		// B-spline runs straight across the rank at the x of the point,
		// in the room that the layout keeps for it, and does not cut
		// across a node of the rank. at holds the index in pts of each
		// vertex of the chain.
		var pts [][2]float64
		chain := l.chains[i]
		at := make([]int, len(chain))
		for j, v := range chain {
			half := rankH[l.vs[v].rank] / 2
			inner := j > 0 && j < len(chain)-1 && l.vs[v].dummy && !l.flat[i] && half > 0
			if inner {
				x, y := tf(l.x[v], l.y[v]-half)
				pts = append(pts, [2]float64{x, y})
			}
			at[j] = len(pts)
			x, y := tf(l.x[v], l.y[v])
			pts = append(pts, [2]float64{x, y})
			if inner {
				x, y := tf(l.x[v], l.y[v]+half)
				pts = append(pts, [2]float64{x, y})
			}
		}
		if l.flip[i] {
			slices.Reverse(pts)
		}
		if l.flat[i] && absInt(l.vs[a].order-l.vs[b].order) > 1 {
			// An edge in one rank that passes other nodes bends around
			// them.
			mx, my := (pts[0][0]+pts[1][0])/2, (pts[0][1]+pts[1][1])/2
			ox, oy := tf(0, -(math.Max(l.vs[a].h, l.vs[b].h)/2 + l.sep.rank/2))
			pts = [][2]float64{pts[0], {mx + ox, my + oy}, pts[1]}
		}
		if stepCurve(e.Curve) && len(pts) == 2 && !l.flat[i] {
			// A curve of steps turns at a bend halfway between the ranks,
			// level with the center of the target, as the route of dagre
			// does in Mermaid, so the edge comes into the middle of the
			// side of its target and its arrowhead points along it.
			p0, p1 := pts[0], pts[1]
			mid := [2]float64{p1[0], (p0[1] + p1[1]) / 2}
			if in.Direction == LR || in.Direction == RL {
				mid = [2]float64{(p0[0] + p1[0]) / 2, p1[1]}
			}
			if mid != p0 && mid != p1 {
				pts = [][2]float64{p0, mid, p1}
			}
		}
		// Edges between the same two nodes spread apart. Straight edges
		// run side by side, each with ends of its own on the borders, so
		// that two edges in opposite directions do not meet at their ends.
		k := pair{min(a, b), max(a, b)}
		group := direct[k]
		clipped := false
		switch c := seen[k]; {
		case len(group) > 1 && slices.Contains(group, i):
			pts = parallel(na, nb, in.Nodes[a].Shape, in.Nodes[b].Shape, a > b, slices.Index(group, i), len(group))
			clipped = true
		case c > 0:
			off := float64((c+1)/2) * 14
			if c%2 == 0 {
				off = -off
			}
			if len(pts) == 2 {
				pts = [][2]float64{pts[0], {(pts[0][0] + pts[1][0]) / 2, (pts[0][1] + pts[1][1]) / 2}, pts[1]}
			}
			dx, dy := pts[len(pts)-1][0]-pts[0][0], pts[len(pts)-1][1]-pts[0][1]
			d := math.Hypot(dx, dy)
			if d > 0 {
				for j := 1; j < len(pts)-1; j++ {
					pts[j][0] += -dy / d * off
					pts[j][1] += dx / d * off
				}
			}
		}
		seen[k]++
		last := len(pts) - 1
		if !clipped {
			pts[0][0], pts[0][1] = end(na, in.Nodes[a].Shape, e.SourcePort, pts[1])
			pts[last][0], pts[last][1] = end(nb, in.Nodes[b].Shape, e.TargetPort, pts[last-1])
		}
		label := l.label[i]
		li := slices.Index(chain, label)
		if li >= 0 {
			li = at[li]
			if l.flip[i] {
				li = len(pts) - 1 - li
			}
		}
		pts, li = sides(pts, li, na, nb, e, l.sep.rank)
		last = len(pts) - 1
		ep.Points = pts
		ep.EndX, ep.EndY = pts[last][0], pts[last][1]
		ep.EndAngle = math.Atan2(pts[last][1]-pts[last-1][1], pts[last][0]-pts[last-1][0]) * 180 / math.Pi
		ep.StartX, ep.StartY = pts[0][0], pts[0][1]
		ep.StartAngle = math.Atan2(pts[0][1]-pts[1][1], pts[0][0]-pts[1][0]) * 180 / math.Pi
		if lv := label; lv >= 0 {
			// A B-spline passes near its middle points, not through them,
			// so the label sits on the curve where its point pulls it.
			j := li
			if j > 0 && j < len(pts)-1 {
				ep.LabelX = (pts[j-1][0] + 4*pts[j][0] + pts[j+1][0]) / 6
				ep.LabelY = (pts[j-1][1] + 4*pts[j][1] + pts[j+1][1]) / 6
			} else {
				ep.LabelX, ep.LabelY = tf(l.x[lv], l.y[lv])
			}
		} else {
			m := len(pts) / 2
			ep.LabelX, ep.LabelY = (pts[m-1][0]+pts[m][0])/2, (pts[m-1][1]+pts[m][1])/2
		}
	}
}

// straight reports whether the edge i from the node a to the node b goes
// straight from one node to the other: its chain has no point between its
// ends, and it does not bend around the nodes of its rank.
func (l *layout) straight(i, a, b int) bool {
	return len(l.chains[i]) == 2 && (!l.flat[i] || absInt(l.vs[a].order-l.vs[b].order) <= 1)
}

// parallelGap is the space between two straight edges that join the same
// two nodes.
const parallelGap = 14

// parallel returns the route of the edge k of n straight edges between the
// nodes na and nb, of the shapes ka and kb: a line beside the line between
// their centers, with its ends on their borders. The edges lie side by
// side, n-1 gaps wide in all, around the line between the centers. back
// says that the edge goes from the second node of its pair to the first,
// so that the side of each edge does not hang on its direction. The gap
// narrows so that each line starts inside both nodes.
func parallel(na, nb NodePlace, ka, kb string, back bool, k, n int) [][2]float64 {
	p, q := na, nb
	if back {
		p, q = nb, na
	}
	dx, dy := q.X-p.X, q.Y-p.Y
	d := math.Hypot(dx, dy)
	if d == 0 {
		return [][2]float64{{na.X, na.Y}, {nb.X, nb.Y}}
	}
	// nx, ny is the unit normal of the line from p to q.
	nx, ny := -dy/d, dx/d
	// The half extent of a node across the line, which the lines stay
	// inside, with some room to spare at each side.
	across := func(m NodePlace) float64 {
		return 0.8 / (math.Abs(nx)/(m.Width/2) + math.Abs(ny)/(m.Height/2))
	}
	gap := float64(parallelGap)
	if half := float64(n-1) / 2 * gap; half > 0 {
		gap *= math.Min(1, math.Min(across(na), across(nb))/half)
	}
	off := (float64(k) - float64(n-1)/2) * gap
	ox, oy := nx*off, ny*off
	a := [2]float64{na.X + ox, na.Y + oy}
	b := [2]float64{nb.X + ox, nb.Y + oy}
	return [][2]float64{border(na, ka, a, b), border(nb, kb, b, a)}
}

// border returns the point where the line from a point inside a node to a
// point outside it meets the border of the node, as clip finds it from the
// center.
func border(n NodePlace, kind string, from, to [2]float64) [2]float64 {
	inside := func(t float64) bool {
		dx, dy := from[0]+t*(to[0]-from[0])-n.X, from[1]+t*(to[1]-from[1])-n.Y
		// clip returns a point inside the node as it is, so it clips a
		// point far out on the same ray.
		bx, by := clip(n, kind, n.X+dx*1e6, n.Y+dy*1e6)
		return math.Hypot(dx, dy) <= math.Hypot(bx-n.X, by-n.Y)
	}
	lo, hi := 0.0, 1.0
	for range 40 {
		mid := (lo + hi) / 2
		if inside(mid) {
			lo = mid
		} else {
			hi = mid
		}
	}
	return [2]float64{from[0] + hi*(to[0]-from[0]), from[1] + hi*(to[1]-from[1])}
}

// loop routes an edge from a node to itself, on the side of the node
// across the ranks: at its right, or above it when the ranks run across,
// as in dot. Its ends sit on the outline of the shape, not on the box
// around it. A loop with a port at an end goes as portLoop says.
func (l *layout) loop(ep *EdgePlace, n NodePlace, kind string, e LayoutEdge) {
	if len(e.SourcePort) == 2 || len(e.TargetPort) == 2 {
		l.portLoop(ep, n, e)
		return
	}
	r := 18 + e.LabelWidth/4
	// out returns the point where a line from a point inside the node out
	// to a point on its box meets the outline.
	out := func(from, to [2]float64) (float64, float64) {
		p := border(n, kind, from, to)
		return p[0], p[1]
	}
	if l.in.Direction == LR || l.in.Direction == RL {
		x0, y0 := out([2]float64{n.X - n.Width/4, n.Y}, [2]float64{n.X - n.Width/4, n.Y - n.Height/2})
		x1, y1 := out([2]float64{n.X + n.Width/4, n.Y}, [2]float64{n.X + n.Width/4, n.Y - n.Height/2})
		ep.Points = [][2]float64{{x0, y0}, {x0 - r/2, y0 - r}, {x1 + r/2, y1 - r}, {x1, y1}}
		ep.EndX, ep.EndY = x1, y1
		ep.StartX, ep.StartY = x0, y0
		ep.LabelX, ep.LabelY = n.X, y0-r*1.3-e.LabelHeight/2
	} else {
		x0, y0 := out([2]float64{n.X, n.Y - n.Height/4}, [2]float64{n.X + n.Width/2, n.Y - n.Height/4})
		x1, y1 := out([2]float64{n.X, n.Y + n.Height/4}, [2]float64{n.X + n.Width/2, n.Y + n.Height/4})
		ep.Points = [][2]float64{{x0, y0}, {x0 + r, y0 - r/2}, {x1 + r, y1 + r/2}, {x1, y1}}
		ep.EndX, ep.EndY = x1, y1
		ep.StartX, ep.StartY = x0, y0
		ep.LabelX, ep.LabelY = x0+r*1.3+e.LabelWidth/2, n.Y
	}
	// Each arrowhead lies along the curve where it meets the node: the
	// curve of loopPath leaves the first point toward the second and comes
	// into the last from the third.
	p := ep.Points
	ep.EndAngle = math.Atan2(p[3][1]-p[2][1], p[3][0]-p[2][0]) * 180 / math.Pi
	ep.StartAngle = math.Atan2(p[0][1]-p[1][1], p[0][0]-p[1][0]) * 180 / math.Pi
	ep.Path = loopPath(ep.Points)
}

// loopGap is how far a loop at a port goes out of the side of its node.
const loopGap = 18

// portLoop routes an edge from a node to itself with a port at an end, as
// Graphviz does: out of the side of its source port and into the side of
// its target port. An end with no port is at the center of the node. An
// end with no side takes the side of the other end, or the east side when
// neither end has one. Where the two sides face apart, the loop goes
// around the node on the side where the layout keeps room for loops:
// above it when the ranks run across, and else at its right.
func (l *layout) portLoop(ep *EdgePlace, n NodePlace, e LayoutEdge) {
	sp, ss := e.SourcePort, e.SourceSide
	tp, ts := e.TargetPort, e.TargetSide
	if len(sp) != 2 {
		sp = []float64{0, 0}
	}
	if len(tp) != 2 {
		tp = []float64{0, 0}
	}
	switch {
	case len(ss) != 2 && len(ts) != 2:
		ss, ts = []float64{1, 0}, []float64{1, 0}
	case len(ss) != 2:
		ss = ts
	case len(ts) != 2:
		ts = ss
	}
	// An end with no side of its own sits on the border of the node, on
	// the side that it takes.
	if len(e.SourceSide) != 2 {
		sp, _ = facing(n, sp, nil, ss)
	}
	if len(e.TargetSide) != 2 {
		tp, _ = facing(n, tp, nil, ts)
	}
	p := [2]float64{n.X + sp[0], n.Y + sp[1]}
	q := [2]float64{n.X + tp[0], n.Y + tp[1]}
	if math.Hypot(p[0]-q[0], p[1]-q[1]) < 1 && ss[0] == ts[0] && ss[1] == ts[1] {
		// Two ends at one place move apart along the side.
		p[0], p[1] = p[0]-ss[1]*6, p[1]-ss[0]*6
		q[0], q[1] = q[0]+ts[1]*6, q[1]+ts[0]*6
	}
	po := [2]float64{p[0] + ss[0]*loopGap, p[1] + ss[1]*loopGap}
	qo := [2]float64{q[0] + ts[0]*loopGap, q[1] + ts[1]*loopGap}
	var pts [][2]float64
	switch dot := ss[0]*ts[0] + ss[1]*ts[1]; {
	case dot > 0:
		pts = [][2]float64{p, po, qo, q}
	case dot == 0:
		// The sides are at a right angle, and the loop turns once, out
		// of the corner of the node between them.
		c := [2]float64{po[0], qo[1]}
		if ss[0] == 0 {
			c = [2]float64{qo[0], po[1]}
		}
		pts = [][2]float64{p, po, c, qo, q}
	default:
		across := l.in.Direction == LR || l.in.Direction == RL
		if ss[0] != 0 {
			// The ends face east and west, and the loop goes above or
			// below the node.
			top, bottom := n.Y-n.Height/2-loopGap, n.Y+n.Height/2+loopGap
			y := top
			if !across && (bottom-p[1])+(bottom-q[1]) < (p[1]-top)+(q[1]-top) {
				y = bottom
			}
			pts = [][2]float64{p, po, {po[0], y}, {qo[0], y}, qo, q}
		} else {
			// The ends face north and south, and the loop goes at the
			// right or the left of the node.
			left, right := n.X-n.Width/2-loopGap, n.X+n.Width/2+loopGap
			x := right
			if across && (p[0]-left)+(q[0]-left) < (right-p[0])+(right-q[0]) {
				x = left
			}
			pts = [][2]float64{p, po, {x, po[1]}, {x, qo[1]}, qo, q}
		}
	}
	if len(pts) > 4 {
		pts = corners(pts, 6)
	}
	ep.Points = pts
	last := len(pts) - 1
	ep.StartX, ep.StartY = p[0], p[1]
	ep.EndX, ep.EndY = q[0], q[1]
	ep.StartAngle = math.Atan2(p[1]-po[1], p[0]-po[0]) * 180 / math.Pi
	ep.EndAngle = math.Atan2(q[1]-pts[last-1][1], q[0]-pts[last-1][0]) * 180 / math.Pi
	// The label sits out from the middle of the loop, away from the node.
	m := len(pts) / 2
	mid := [2]float64{(pts[m-1][0] + pts[m][0]) / 2, (pts[m-1][1] + pts[m][1]) / 2}
	if len(pts)%2 == 1 {
		mid = pts[m]
	}
	dx, dy := mid[0]-n.X, mid[1]-n.Y
	if d := math.Hypot(dx, dy); d > 0 {
		dx, dy = dx/d, dy/d
	}
	half := math.Abs(dx)*e.LabelWidth/2 + math.Abs(dy)*e.LabelHeight/2
	ep.LabelX, ep.LabelY = mid[0]+dx*(half+4), mid[1]+dy*(half+4)
	if len(pts) == 4 {
		ep.Path = loopPath(pts)
	} else {
		ep.Path = curvePath(e.Curve, pts)
	}
}

// corners returns a route with a point on each side of each corner, at
// most r away from it, so that a B-spline turns close to the corner and
// does not cut across it.
func corners(pts [][2]float64, r float64) [][2]float64 {
	out := [][2]float64{pts[0]}
	toward := func(a, b [2]float64) [2]float64 {
		d := math.Hypot(b[0]-a[0], b[1]-a[1])
		k := math.Min(r, d/2)
		if d == 0 {
			return a
		}
		return [2]float64{a[0] + (b[0]-a[0])*k/d, a[1] + (b[1]-a[1])*k/d}
	}
	for i := 1; i < len(pts)-1; i++ {
		c := pts[i]
		out = append(out, toward(c, pts[i-1]), c, toward(c, pts[i+1]))
	}
	return append(out, pts[len(pts)-1])
}

// normalize moves every place so that the layout starts at 0, 0, and sets
// its size.
func (l *layout) normalize(out *Layout) {
	normalizeLayout(l.in, out)
}

// normalizeLayout moves every place of a layout so that it starts at 0, 0,
// sets its size, and writes the path of each edge: the path of a loop for an
// edge from a node to itself with four points, and else the curve of the
// edge.
func normalizeLayout(in *LayoutInput, out *Layout) {
	x1, y1, x2, y2, ok := layoutBounds(in, out)
	if !ok {
		return
	}
	for i := range out.Nodes {
		out.Nodes[i].X -= x1
		out.Nodes[i].Y -= y1
		out.Nodes[i].shiftLabels(-x1, -y1)
	}
	for i := range out.Clusters {
		c := &out.Clusters[i]
		if c.Width > 0 {
			c.X, c.Y, c.TitleX, c.TitleY = c.X-x1, c.Y-y1, c.TitleX-x1, c.TitleY-y1
		}
	}
	for i := range out.Edges {
		e := &out.Edges[i]
		for j := range e.Points {
			e.Points[j][0] -= x1
			e.Points[j][1] -= y1
		}
		e.LabelX, e.LabelY = e.LabelX-x1, e.LabelY-y1
		e.EndX, e.EndY, e.StartX, e.StartY = e.EndX-x1, e.EndY-y1, e.StartX-x1, e.StartY-y1
		e.shiftLabels(-x1, -y1)
		if len(e.Points) > 0 {
			if in.Edges[i].Source == in.Edges[i].Target && len(e.Points) == 4 {
				e.Path = loopPath(e.Points)
			} else {
				e.Path = curvePath(in.Edges[i].Curve, e.Points)
			}
		}
	}
	out.Width, out.Height = x2-x1, y2-y1
}

// layoutBounds returns the box around every place of a layout: its nodes,
// its clusters, the points of its edges and its labels. ok is false for a
// layout with nothing in it.
func layoutBounds(in *LayoutInput, out *Layout) (x1, y1, x2, y2 float64, ok bool) {
	x1, y1, x2, y2 = math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	add := func(ax, ay, bx, by float64) {
		x1, y1 = math.Min(x1, ax), math.Min(y1, ay)
		x2, y2 = math.Max(x2, bx), math.Max(y2, by)
	}
	for _, n := range out.Nodes {
		add(n.X-n.Width/2, n.Y-n.Height/2, n.X+n.Width/2, n.Y+n.Height/2)
	}
	for _, c := range out.Clusters {
		if c.Width > 0 {
			add(c.X, c.Y, c.X+c.Width, c.Y+c.Height)
		}
	}
	for i, e := range out.Edges {
		for _, p := range e.Points {
			add(p[0], p[1], p[0], p[1])
		}
		if w := in.Edges[i].LabelWidth; w > 0 {
			h := in.Edges[i].LabelHeight
			add(e.LabelX-w/2, e.LabelY-h/2, e.LabelX+w/2, e.LabelY+h/2)
		}
	}
	labelBounds(in, out, add)
	return x1, y1, x2, y2, !math.IsInf(x1, 1)
}

// loopPath returns the path of a loop from its four points: a cubic curve
// from the first to the last, which the two between pull out.
func loopPath(p [][2]float64) string {
	c := func(a, b [2]float64) string {
		return num(a[0]+1.6*(b[0]-a[0])) + "," + num(a[1]+1.6*(b[1]-a[1]))
	}
	return "M" + num(p[0][0]) + "," + num(p[0][1]) + "C" + c(p[0], p[1]) + " " + c(p[3], p[2]) + " " + num(p[3][0]) + "," + num(p[3][1])
}

func absInt(a int) int {
	if a < 0 {
		return -a
	}
	return a
}

// num writes a number with at most three decimals.
func num(v float64) string {
	v = math.Round(v*1000) / 1000
	if v == 0 {
		return "0"
	}
	return strconvFormat(v)
}

func strconvFormat(v float64) string {
	return strconv.FormatFloat(v, 'f', -1, 64)
}

// curvePath returns the path of a route with a curve, basis by default and
// for a curve that Vega does not draw.
func curvePath(curve string, pts [][2]float64) string {
	if curve == "" {
		curve = "basis"
	}
	if p, ok := shape.Curve(curve, pts, true, 0); ok {
		return p
	}
	p, _ := shape.Curve("basis", pts, true, 0)
	return p
}

// stepCurve reports whether a curve draws in steps at right angles: step,
// stepBefore or stepAfter, with the names of Mermaid or of Vega.
func stepCurve(c string) bool {
	switch c {
	case "step", "stepBefore", "stepAfter", "step-before", "step-after":
		return true
	}
	return false
}
