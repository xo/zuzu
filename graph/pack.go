package graph

import (
	"cmp"
	"math"
	"slices"
	"strconv"
	"strings"
)

// The modes of Pack.
const (
	// PackGraph packs the parts by their boxes, the tallest first, as close
	// as it can.
	PackGraph = "graph"
	// PackArray packs the parts in a grid, in the order of the input.
	PackArray = "array"
)

// Pack packs the connected parts of a graph (D64). A connected part is a
// set of nodes that edges join. The nodes of a cluster at the top, and the
// nodes of a group of the same rank, are in one part. Pack lays out each
// part on its own with an engine, and then puts the parts side by side in
// rows, so that the box of the whole is close to a ratio.
type Pack struct {
	// Mode is PackGraph or PackArray. Empty is PackGraph.
	Mode string
	// Margin is the space between two parts. 0 is the NodeSep of the
	// input, or 24 when that is 0.
	Margin float64
	// Ratio is the ratio of the width to the height that the packing aims
	// at. 0 is 4:3.
	Ratio float64
	// Count is the number of columns of PackArray, or of its rows when
	// ColumnMajor is true. 0 picks the count that comes closest to Ratio.
	Count int
	// ColumnMajor fills the grid of PackArray column by column, and else
	// row by row.
	ColumnMajor bool
	// Align holds the letters t, b, l and r, which put a part of PackArray
	// at the top, the bottom, the left or the right of its cell. A part
	// with no letter for an axis sits at the middle of its cell on it.
	Align string
}

// Lay lays out a graph with an engine, and packs its connected parts as
// the Pack says. A nil Pack, a layout in lanes, a graph of one part, and a
// graph with a cluster that holds no node lay out with the engine alone.
func (p *Pack) Lay(e Engine, in LayoutInput) (*Layout, error) {
	if p == nil || in.Lanes {
		return e.Lay(in)
	}
	parts := connectedParts(&in)
	if len(parts) < 2 {
		return e.Lay(in)
	}
	type laid struct {
		in       LayoutInput
		out      *Layout
		x1, y1   float64
		w, h     float64
		nodes    []int
		edges    []int
		clusters []int
	}
	all := make([]laid, len(parts))
	for k, part := range parts {
		sub := in
		sub.Nodes, sub.Edges, sub.Clusters, sub.Order = nil, nil, nil, nil
		ids := map[string]bool{}
		for _, i := range part.nodes {
			sub.Nodes = append(sub.Nodes, in.Nodes[i])
			ids[in.Nodes[i].ID] = true
		}
		for _, i := range part.edges {
			sub.Edges = append(sub.Edges, in.Edges[i])
		}
		for _, i := range part.clusters {
			sub.Clusters = append(sub.Clusters, in.Clusters[i])
			ids[in.Clusters[i].ID] = true
		}
		for _, id := range in.Order {
			if ids[id] {
				sub.Order = append(sub.Order, id)
			}
		}
		out, err := e.Lay(sub)
		if err != nil {
			return nil, err
		}
		x1, y1, x2, y2, ok := layoutBounds(&sub, out)
		if !ok {
			x1, y1, x2, y2 = 0, 0, out.Width, out.Height
		}
		all[k] = laid{
			in: sub, out: out, x1: x1, y1: y1, w: x2 - x1, h: y2 - y1,
			nodes: part.nodes, edges: part.edges, clusters: part.clusters,
		}
	}
	margin := p.Margin
	if margin <= 0 {
		margin = in.NodeSep
	}
	if margin <= 0 {
		margin = 24
	}
	ratio := p.Ratio
	if ratio <= 0 || math.IsInf(ratio, 0) || math.IsNaN(ratio) {
		ratio = 4.0 / 3
	}
	boxes := make([][2]float64, len(all))
	for k, a := range all {
		boxes[k] = [2]float64{a.w, a.h}
	}
	var at [][2]float64
	if p.Mode == PackArray {
		at = p.grid(boxes, margin, ratio)
	} else {
		at = skyline(boxes, margin, ratio)
	}
	out := &Layout{
		Nodes:    make([]NodePlace, len(in.Nodes)),
		Edges:    make([]EdgePlace, len(in.Edges)),
		Clusters: make([]ClusterPlace, len(in.Clusters)),
	}
	seen := map[string]bool{}
	for k, a := range all {
		dx, dy := at[k][0]-a.x1, at[k][1]-a.y1
		for j, i := range a.nodes {
			n := a.out.Nodes[j]
			n.X, n.Y = n.X+dx, n.Y+dy
			n.shiftLabels(dx, dy)
			out.Nodes[i] = n
		}
		for j, i := range a.edges {
			ep := a.out.Edges[j]
			pts := make([][2]float64, len(ep.Points))
			for m, pt := range ep.Points {
				pts[m] = [2]float64{pt[0] + dx, pt[1] + dy}
			}
			ep.Points = pts
			ep.LabelX, ep.LabelY = ep.LabelX+dx, ep.LabelY+dy
			ep.EndX, ep.EndY, ep.StartX, ep.StartY = ep.EndX+dx, ep.EndY+dy, ep.StartX+dx, ep.StartY+dy
			ep.shiftLabels(dx, dy)
			ep.Path = shiftPath(ep.Path, dx, dy)
			out.Edges[i] = ep
		}
		for j, i := range a.clusters {
			c := a.out.Clusters[j]
			if c.Width > 0 {
				c.X, c.Y, c.TitleX, c.TitleY = c.X+dx, c.Y+dy, c.TitleX+dx, c.TitleY+dy
			}
			out.Clusters[i] = c
		}
		out.Width = math.Max(out.Width, at[k][0]+a.w)
		out.Height = math.Max(out.Height, at[k][1]+a.h)
		for _, u := range a.out.Unsupported {
			if !seen[u] {
				seen[u] = true
				out.Unsupported = append(out.Unsupported, u)
			}
		}
	}
	return out, nil
}

// part is a connected part of a graph: the indexes of its nodes, its edges
// and its clusters in the input, each in the order of the input.
type part struct {
	nodes, edges, clusters []int
}

// connectedParts splits a graph into its connected parts, in the order of
// the first node of each. It returns nil when it cannot split the graph: a
// cluster that holds no node, or an edge to an id that names no node and
// no cluster.
func connectedParts(in *LayoutInput) []part {
	if len(in.Nodes) < 2 {
		return nil
	}
	nodes := make(map[string]int, len(in.Nodes))
	for i, n := range in.Nodes {
		if _, ok := nodes[n.ID]; ok {
			return nil
		}
		nodes[n.ID] = i
	}
	clusters := make(map[string]int, len(in.Clusters))
	for i, c := range in.Clusters {
		clusters[c.ID] = i
	}
	// top is the cluster at the top that holds each cluster.
	top := make([]int, len(in.Clusters))
	for i := range in.Clusters {
		t := i
		for range in.Clusters {
			pi, ok := clusters[in.Clusters[t].Parent]
			if in.Clusters[t].Parent == "" || !ok {
				break
			}
			t = pi
		}
		top[i] = t
	}
	up := make([]int, len(in.Nodes))
	for i := range up {
		up[i] = i
	}
	find := func(i int) int {
		for up[i] != i {
			up[i] = up[up[i]]
			i = up[i]
		}
		return i
	}
	join := func(a, b int) {
		if a, b = find(a), find(b); a != b {
			up[max(a, b)] = min(a, b)
		}
	}
	// first is the first node of each cluster at the top, and rank the
	// first node of each group of the same rank.
	first := make([]int, len(in.Clusters))
	for i := range first {
		first[i] = -1
	}
	rank := map[string]int{}
	for i, n := range in.Nodes {
		if c, ok := clusters[n.Cluster]; ok && n.Cluster != "" {
			if t := top[c]; first[t] < 0 {
				first[t] = i
			} else {
				join(first[t], i)
			}
		}
		if n.Rank != "" {
			if r, ok := rank[n.Rank]; ok {
				join(r, i)
			} else {
				rank[n.Rank] = i
			}
		}
	}
	held := make([]bool, len(in.Clusters))
	for _, n := range in.Nodes {
		c, ok := clusters[n.Cluster]
		for ok && n.Cluster != "" && !held[c] {
			held[c] = true
			parent := in.Clusters[c].Parent
			if parent == "" {
				break
			}
			c, ok = clusters[parent]
		}
	}
	if slices.Contains(held, false) {
		return nil
	}
	end := func(id string) int {
		if i, ok := nodes[id]; ok {
			return i
		}
		if c, ok := clusters[id]; ok {
			return first[top[c]]
		}
		return -1
	}
	ends := make([][2]int, len(in.Edges))
	for i, e := range in.Edges {
		a, b := end(e.Source), end(e.Target)
		if a < 0 || b < 0 {
			return nil
		}
		ends[i] = [2]int{a, b}
		join(a, b)
	}
	index := map[int]int{}
	var parts []part
	at := func(node int) *part {
		r := find(node)
		k, ok := index[r]
		if !ok {
			k = len(parts)
			index[r] = k
			parts = append(parts, part{})
		}
		return &parts[k]
	}
	for i := range in.Nodes {
		pt := at(i)
		pt.nodes = append(pt.nodes, i)
	}
	for i, e := range ends {
		pt := at(e[0])
		pt.edges = append(pt.edges, i)
	}
	for i := range in.Clusters {
		pt := at(first[top[i]])
		pt.clusters = append(pt.clusters, i)
	}
	return parts
}

// skyline packs boxes by the method of the skyline: each box, the tallest
// first, goes where its top is highest, and then furthest left, in a strip
// of a width. It tries the widths at which the boxes in a row change, and
// keeps the packing that fills the most of a view of the ratio. It
// returns the top left corner of each box, with margin between two boxes.
func skyline(boxes [][2]float64, margin, ratio float64) [][2]float64 {
	order := make([]int, len(boxes))
	for i := range order {
		order[i] = i
	}
	slices.SortStableFunc(order, func(a, b int) int {
		return cmp.Compare(boxes[b][1], boxes[a][1])
	})
	widest, sum := 0.0, 0.0
	var widths []float64
	for _, i := range order {
		widest = math.Max(widest, boxes[i][0]+margin)
		sum += boxes[i][0] + margin
		widths = append(widths, sum)
	}
	// Cap the number of widths that it tries, so that a graph of many
	// parts takes no more than a few hundred packings.
	const most = 256
	if len(widths) > most {
		step := float64(len(widths)) / most
		var some []float64
		for k := range most {
			some = append(some, widths[int(float64(k)*step)])
		}
		some = append(some, sum)
		widths = some
	}
	var best [][2]float64
	bestScore, bestArea := math.Inf(1), math.Inf(1)
	for _, w := range widths {
		if w < widest {
			continue
		}
		at, pw, ph := skylineAt(boxes, order, w, margin)
		score, area := math.Max(pw, ph*ratio), pw*ph
		if score < bestScore-1e-9 || score < bestScore+1e-9 && area < bestArea {
			best, bestScore, bestArea = at, score, area
		}
	}
	return best
}

// skylineAt packs boxes in a strip of the width w, which holds the margin
// at the right of each box, and returns the top left corner of each box
// and the size of the packing, with no margin at its edges.
func skylineAt(boxes [][2]float64, order []int, w, margin float64) ([][2]float64, float64, float64) {
	type seg struct{ x, w, y float64 }
	sky := []seg{{0, w, 0}}
	at := make([][2]float64, len(boxes))
	pw, ph := 0.0, 0.0
	for _, i := range order {
		bw, bh := boxes[i][0]+margin, boxes[i][1]+margin
		bestX, bestY, found := 0.0, math.Inf(1), false
		for s := range sky {
			x := sky[s].x
			if x+bw > w+1e-9 {
				break
			}
			y := 0.0
			for t := s; t < len(sky) && sky[t].x < x+bw-1e-9; t++ {
				y = math.Max(y, sky[t].y)
			}
			if y < bestY-1e-9 {
				bestX, bestY, found = x, y, true
			}
		}
		if !found {
			bestX, bestY = 0, 0
			for _, s := range sky {
				bestY = math.Max(bestY, s.y)
			}
		}
		at[i] = [2]float64{bestX, bestY}
		pw = math.Max(pw, bestX+boxes[i][0])
		ph = math.Max(ph, bestY+boxes[i][1])
		// Raise the skyline under the box.
		x1, x2 := bestX, bestX+bw
		var next []seg
		for _, s := range sky {
			if s.x+s.w <= x1+1e-9 || s.x >= x2-1e-9 {
				next = append(next, s)
				continue
			}
			if s.x < x1 {
				next = append(next, seg{s.x, x1 - s.x, s.y})
			}
			if s.x+s.w > x2 {
				next = append(next, seg{x2, s.x + s.w - x2, s.y})
			}
		}
		next = append(next, seg{x1, bw, bestY + bh})
		slices.SortFunc(next, func(a, b seg) int { return cmp.Compare(a.x, b.x) })
		sky = sky[:0]
		for _, s := range next {
			if n := len(sky); n > 0 && sky[n-1].y == s.y && math.Abs(sky[n-1].x+sky[n-1].w-s.x) < 1e-9 {
				sky[n-1].w += s.w
				continue
			}
			sky = append(sky, s)
		}
	}
	return at, pw, ph
}

// grid packs boxes in a grid, in their order, and returns the top left
// corner of each box. The width of a column is that of its widest box, and
// the height of a row that of its tallest box.
func (p *Pack) grid(boxes [][2]float64, margin, ratio float64) [][2]float64 {
	n := len(boxes)
	try := func(count int) ([][2]float64, float64, float64) {
		lines := (n + count - 1) / count
		cols, rows := count, lines
		if p.ColumnMajor {
			cols, rows = lines, count
		}
		cell := func(i int) (int, int) {
			if p.ColumnMajor {
				return i / rows, i % rows
			}
			return i % cols, i / cols
		}
		colW, rowH := make([]float64, cols), make([]float64, rows)
		for i, b := range boxes {
			c, r := cell(i)
			colW[c], rowH[r] = math.Max(colW[c], b[0]), math.Max(rowH[r], b[1])
		}
		colX, rowY := make([]float64, cols), make([]float64, rows)
		for c := 1; c < cols; c++ {
			colX[c] = colX[c-1] + colW[c-1] + margin
		}
		for r := 1; r < rows; r++ {
			rowY[r] = rowY[r-1] + rowH[r-1] + margin
		}
		at := make([][2]float64, n)
		for i, b := range boxes {
			c, r := cell(i)
			x, y := colX[c]+(colW[c]-b[0])/2, rowY[r]+(rowH[r]-b[1])/2
			switch {
			case strings.Contains(p.Align, "l"):
				x = colX[c]
			case strings.Contains(p.Align, "r"):
				x = colX[c] + colW[c] - b[0]
			}
			switch {
			case strings.Contains(p.Align, "t"):
				y = rowY[r]
			case strings.Contains(p.Align, "b"):
				y = rowY[r] + rowH[r] - b[1]
			}
			at[i] = [2]float64{x, y}
		}
		return at, colX[cols-1] + colW[cols-1], rowY[rows-1] + rowH[rows-1]
	}
	if p.Count > 0 {
		at, _, _ := try(min(p.Count, n))
		return at
	}
	var best [][2]float64
	bestScore := math.Inf(1)
	for count := 1; count <= n; count++ {
		at, w, h := try(count)
		if score := math.Max(w, h*ratio); score < bestScore-1e-9 {
			best, bestScore = at, score
		}
	}
	return best
}

// shiftPath moves a path of SVG by dx, dy. It moves each point of a
// command in absolute coordinates, and the first point of a path that
// starts with a relative move, which SVG reads as absolute.
func shiftPath(d string, dx, dy float64) string {
	if d == "" || dx == 0 && dy == 0 {
		return d
	}
	var b strings.Builder
	cmd, first := byte(0), true
	k := 0 // the index of the next number of the command
	for i := 0; i < len(d); {
		c := d[i]
		switch {
		case c == ' ' || c == ',' || c == '\t' || c == '\n' || c == '\r':
			b.WriteByte(c)
			i++
			continue
		case strings.IndexByte("MmLlHhVvCcSsQqTtAaZz", c) >= 0:
			if cmd != 0 {
				first = false
			}
			cmd, k = c, 0
			b.WriteByte(c)
			i++
			continue
		}
		j := numberEnd(d, i)
		if j == i {
			// Not a number: keep the rest as it is.
			b.WriteString(d[i:])
			break
		}
		v, err := strconv.ParseFloat(d[i:j], 64)
		if err != nil {
			b.WriteString(d[i:])
			break
		}
		if off, ok := pathOffset(cmd, k, first, dx, dy); ok {
			b.WriteString(num(v + off))
		} else {
			b.WriteString(d[i:j])
		}
		k++
		i = j
	}
	return b.String()
}

// pathOffset returns what to add to the number at index k of the numbers
// that follow a command of a path, and false for a number that does not
// move.
func pathOffset(cmd byte, k int, first bool, dx, dy float64) (float64, bool) {
	xy := func(n int) (float64, bool) {
		if k%n == n-2 {
			return dx, true
		}
		if k%n == n-1 {
			return dy, true
		}
		return 0, false
	}
	switch cmd {
	case 'M':
		return xy(2)
	case 'm':
		// Only the first pair of a path that starts with m is absolute.
		if first && k < 2 {
			return xy(2)
		}
	case 'L', 'T':
		return xy(2)
	case 'H':
		return dx, true
	case 'V':
		return dy, true
	case 'C':
		return xy(2)
	case 'S', 'Q':
		return xy(2)
	case 'A':
		return xy(7)
	}
	return 0, false
}

// numberEnd returns the index after the number of a path that starts at i,
// or i when no number starts there.
func numberEnd(d string, i int) int {
	j := i
	if j < len(d) && (d[j] == '+' || d[j] == '-') {
		j++
	}
	digits, dot := false, false
	for ; j < len(d); j++ {
		if c := d[j]; c >= '0' && c <= '9' {
			digits = true
		} else if c != '.' || dot {
			break
		}
		if d[j] == '.' {
			dot = true
		}
	}
	if !digits {
		return i
	}
	if j < len(d) && (d[j] == 'e' || d[j] == 'E') {
		m := j + 1
		if m < len(d) && (d[m] == '+' || d[m] == '-') {
			m++
		}
		if m < len(d) && d[m] >= '0' && d[m] <= '9' {
			for m < len(d) && d[m] >= '0' && d[m] <= '9' {
				m++
			}
			j = m
		}
	}
	return j
}

// param returns the parameter pack of the transform of a layout, which
// ReadPack reads back.
func (p *Pack) param() map[string]any {
	m := map[string]any{}
	if p.Mode != "" {
		m["mode"] = p.Mode
	}
	if p.Margin > 0 {
		m["margin"] = p.Margin
	}
	if p.Ratio > 0 {
		m["ratio"] = p.Ratio
	}
	if p.Count > 0 {
		m["count"] = p.Count
	}
	if p.ColumnMajor {
		m["columnMajor"] = true
	}
	if p.Align != "" {
		m["align"] = p.Align
	}
	return m
}

// ReadPack reads the parameter pack of the transform of a layout: true
// for a Pack with the defaults, false or nil for none, or an object with
// the fields mode, margin, ratio, count, columnMajor and align, which set
// the fields of Pack of the same names. ok is false for a value that is
// not one of these.
func ReadPack(v any) (p *Pack, ok bool) {
	switch v := v.(type) {
	case nil:
		return nil, true
	case bool:
		if v {
			return &Pack{}, true
		}
		return nil, true
	case map[string]any:
		p = &Pack{}
		for k, x := range v {
			switch k {
			case "mode":
				s, isStr := x.(string)
				if !isStr || s != "" && s != PackGraph && s != PackArray {
					return nil, false
				}
				p.Mode = s
			case "margin", "ratio", "count":
				f, isNum := x.(float64)
				if n, isInt := x.(int); isInt {
					f, isNum = float64(n), true
				}
				if !isNum || f < 0 || math.IsInf(f, 0) || math.IsNaN(f) {
					return nil, false
				}
				switch k {
				case "margin":
					p.Margin = f
				case "ratio":
					p.Ratio = f
				default:
					if f != math.Trunc(f) {
						return nil, false
					}
					p.Count = int(f)
				}
			case "columnMajor":
				b, isBool := x.(bool)
				if !isBool {
					return nil, false
				}
				p.ColumnMajor = b
			case "align":
				s, isStr := x.(string)
				if !isStr || strings.Trim(s, "tblr") != "" {
					return nil, false
				}
				p.Align = s
			default:
				return nil, false
			}
		}
		return p, true
	}
	return nil, false
}
