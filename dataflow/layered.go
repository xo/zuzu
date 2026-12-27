package dataflow

import (
	"cmp"
	"fmt"
	"math"
	"strings"

	"github.com/xo/zuzu/expr"
	"github.com/xo/zuzu/graph"
	"github.com/xo/zuzu/vega"
)

// LayoutEnv is an Env that picks the layout engine of each graph of a
// render (D44). The transforms zuzu.layered and zuzu.dagre read it.
type LayoutEnv interface {
	// Layout returns the engine that lays out each graph of the render, or
	// nil for the engine of the transform, and the name of the layout that
	// the render forces or that the spec names with zuzu.layout in its
	// config, such as elk.stress, or empty. An error stops the transform,
	// such as a forced layout with no engine in the strict mode.
	Layout() (graph.Engine, string, error)
}

// PackEnv is an Env that sets the packing of the connected parts of each
// graph of a render (D64). The transforms zuzu.layered and zuzu.dagre read
// it.
type PackEnv interface {
	// Pack returns whether the render packs the parts of each graph, and
	// set false when the render leaves it to the spec. ratio is the ratio
	// of the width to the height that the packing aims at, or 0 for 4:3.
	Pack() (pack, set bool, ratio float64)
}

// IssueEnv is an Env that handles a feature that does not draw: an error
// in the strict mode, and an issue of the report in the loose mode. A
// transform with no IssueEnv returns such a feature as an error.
type IssueEnv interface {
	Issue(err error, path, format string, args ...any) error
}

// layoutWith returns a transform that lays out a graph with an engine, or
// with the engine that the Env picks. zuzu.layered lays out with
// graph.Layered, and zuzu.dagre with graph.Dagre.
func layoutWith(e graph.Engine) transformFunc {
	return func(p *params, rows []Row) ([]Row, error) {
		return layered(p, rows, e)
	}
}

// layered lays out a graph with an engine (D31, D39). It runs on the rows
// of the nodes, reads the edges and the clusters from the datasets that it
// names, and makes one row for each node, each edge and each cluster, which
// the field kind tells apart. The report names each part of the graph that
// the engine does not lay out as the graph asks (hard rule 4).
func layered(p *params, rows []Row, engine graph.Engine) ([]Row, error) {
	str := func(name, def string) (*Accessor, error) {
		if _, ok := p.t.Param(name); !ok {
			return FieldAccessor(def), nil
		}
		return p.field(name)
	}
	edgesName, err := p.str("edges", "")
	if err != nil {
		return nil, err
	}
	if edgesName == "" {
		return nil, fmt.Errorf("the edges: %w", ErrParam)
	}
	edges, err := p.env.Data(edgesName)
	if err != nil {
		return nil, err
	}
	clustersName, err := p.str("clusters", "")
	if err != nil {
		return nil, err
	}
	var clusters []Row
	if clustersName != "" {
		if clusters, err = p.env.Data(clustersName); err != nil {
			return nil, err
		}
	}
	fields := map[string]*Accessor{}
	for name, def := range map[string]string{
		"key": "key", "cluster": "cluster", "source": "source", "target": "target", "minlen": "minlen",
		"weight": "weight", "rank": "rank", "width": "width", "height": "height", "label": "label", "shape": "shape",
	} {
		if fields[name], err = str(name, def); err != nil {
			return nil, err
		}
	}
	dir, err := p.str("direction", graph.TB)
	if err != nil {
		return nil, err
	}
	switch dir {
	case graph.TB, graph.BT, graph.LR, graph.RL:
	default:
		return nil, fmt.Errorf("the direction %q: %w", dir, ErrParam)
	}
	// The direction of a cluster that lays out on its own in zuzu.dagre.
	clusterDir, err := p.str("clusterDirection", "")
	if err != nil {
		return nil, err
	}
	switch clusterDir {
	case "", graph.TB, graph.BT, graph.LR, graph.RL:
	default:
		return nil, fmt.Errorf("the direction %q of the clusters: %w", clusterDir, ErrParam)
	}
	num := func(name string, def float64) float64 {
		if err != nil {
			return 0
		}
		var v float64
		v, err = p.number(name, def)
		return v
	}
	rankSep, nodeSep, pad := num("rankSep", 40), num("nodeSep", 24), num("clusterPadding", 12)
	fontSize, padding := num("fontSize", 11), num("padding", 8)
	// The space above and below the title of a cluster.
	titleTop, titleBottom := num("clusterTitleTop", 0), num("clusterTitleBottom", 0)
	if err != nil {
		return nil, err
	}
	breakWords, err := p.boolean("breakWords", false)
	if err != nil {
		return nil, err
	}
	// A layout in lanes, as the swimlane layout of Mermaid.
	lanes, err := p.boolean("lanes", false)
	if err != nil {
		return nil, err
	}
	laneEdges, err := p.boolean("laneEdges", false)
	if err != nil {
		return nil, err
	}
	laneOrder, err := p.boolean("laneOrder", false)
	if err != nil {
		return nil, err
	}
	laneHops, err := p.str("laneHops", "")
	if err != nil {
		return nil, err
	}
	switch laneHops {
	case "", graph.LaneHopArc, graph.LaneHopGap:
	default:
		return nil, fmt.Errorf("the hops %q of the lanes: %w", laneHops, ErrParam)
	}
	// The order of the sibling clusters in zuzu.dagre.
	reverseClusters, err := p.boolean("reverseClusters", false)
	if err != nil {
		return nil, err
	}
	// The order of the nodes and the clusters, and the settings of the
	// section elk of the config of Mermaid, for the engine of ELK.
	order, err := p.strings("order")
	if err != nil {
		return nil, err
	}
	var settings map[string]string
	if v, ok, err := p.raw("elk"); err != nil {
		return nil, err
	} else if m, isMap := v.(map[string]any); ok && isMap {
		settings = make(map[string]string, len(m))
		for k, s := range m {
			settings[k] = expr.String(s)
		}
	}
	// The packing of the connected parts of the graph (D64).
	var pack *graph.Pack
	if v, ok, err := p.raw("pack"); err != nil {
		return nil, err
	} else if ok {
		var valid bool
		if pack, valid = graph.ReadPack(v); !valid {
			return nil, fmt.Errorf("the pack %v: %w", v, ErrParam)
		}
	}
	if pe, ok := p.env.(PackEnv); ok {
		on, set, ratio := pe.Pack()
		switch {
		case set && !on:
			pack = nil
		case set && pack == nil:
			pack = &graph.Pack{}
		}
		if pack != nil && pack.Ratio == 0 {
			pack.Ratio = ratio
		}
	}
	as, err := p.as("x", "y", "width", "height", "rank", "order")
	if err != nil {
		return nil, err
	}
	te, _ := p.env.(TextEnv)
	// maths lays out the labels with math of KaTeX (D36), or is nil.
	maths, err := newMathLabels(p)
	if err != nil {
		return nil, err
	}
	sizeAt := func(text, font string, size float64, weight string) (float64, float64) {
		if te == nil {
			return 0.6 * size * float64(len([]rune(text))), size
		}
		return te.TextSize(text, font, size, weight)
	}
	measureAt := func(v any, fontSize float64, weight string) (float64, float64) {
		if v == nil || expr.IsUndefined(v) {
			return 0, 0
		}
		s := expr.String(v)
		if s == "" {
			return 0, 0
		}
		var text any = s
		if strings.Contains(s, "\n") {
			var lines []any
			for l := range strings.SplitSeq(s, "\n") {
				lines = append(lines, l)
			}
			text = lines
		}
		if te == nil {
			n := float64(strings.Count(s, "\n") + 1)
			return 0.6 * fontSize * float64(len(s)) / n, fontSize * n
		}
		return te.TextSize(text, "", fontSize, weight)
	}
	// sizeOf returns the size of the font of a row, or the size of the
	// font of the layout.
	sizeOf := func(r Row, key string) float64 {
		if v := expr.Number(r[key]); v > 0 {
			return v
		}
		return fontSize
	}
	// weightOf returns the weight of the font of a row.
	weightOf := func(r Row) string {
		if w, ok := r["fontWeight"]; ok && w != nil {
			return expr.String(w)
		}
		return ""
	}
	// measureRow measures a text of a row in the size and the weight of
	// the font of the row, which a style of the source sets.
	measureRow := func(r Row, v any) (float64, float64) {
		return measureAt(v, sizeOf(r, "fontSize"), weightOf(r))
	}
	// wrapRow wraps a label of a row to a width, in the size and the
	// weight of the font of the row, or of the label of an edge. It returns
	// the label as lines that the measure reads, and the lines that the
	// text draws, or nil when the label does not wrap.
	wrapRow := func(v any, limit, size float64, weight string) (any, []any) {
		if !(limit > 0) || v == nil || expr.IsUndefined(v) {
			return v, nil
		}
		s := expr.String(v)
		if s == "" {
			return v, nil
		}
		ls := wrapText(s, limit, breakWords, func(l string) float64 {
			w, _ := sizeAt(l, "", size, weight)
			return w
		})
		out := make([]any, len(ls))
		for j, l := range ls {
			out[j] = l
		}
		return strings.Join(ls, "\n"), out
	}
	// other lays out a label that takes no space in the ranks: the label
	// of HTML in the field name+"HTML" of a row, or the text in
	// name+"Label". It returns the size of the label, and its layout for
	// HTML or for math.
	other := func(r Row, name string, size float64) (float64, float64, *htmlLabel, *mathLabel, error) {
		src, _ := r[name+"HTML"].(string)
		if runs, ok := r[name+"Runs"].([]any); ok && src == "" {
			src = runsHTML(runs, 0, func(string, string) float64 { return 0 })
		}
		if src != "" {
			h, err := layHTML(src, sizeAt, size)
			if err != nil {
				return 0, 0, nil, nil, err
			}
			return h.lay.Width + 4, h.lay.Height + 2, h, nil, nil
		}
		ml, err := maths.of(r[name+"Label"], size, "")
		if err != nil {
			return 0, 0, nil, nil, err
		}
		if ml != nil {
			return ml.w + 4, ml.h + 2, nil, ml, nil
		}
		tw, th := measureAt(r[name+"Label"], size, "")
		if tw > 0 {
			return tw + 4, th + 2, nil, nil, nil
		}
		return 0, 0, nil, nil, nil
	}
	in := graph.LayoutInput{
		Direction: dir, RankSep: rankSep, NodeSep: nodeSep, ClusterPadding: pad, Lanes: lanes, LaneEdges: laneEdges,
		LaneOrder: laneOrder, LaneHops: laneHops,
		ClusterDirection: clusterDir, ReverseClusters: reverseClusters, Order: order, ELK: settings,
	}
	text := func(r Row, f *Accessor) string {
		v := f.Get(r)
		if v == nil || expr.IsUndefined(v) {
			return ""
		}
		return expr.String(v)
	}
	// A record lays its fields out across the ranks: side by side when the
	// ranks run down, and one under another when they run across. A record
	// with the field stack lays them one under another in every direction.
	across := dir == graph.TB || dir == graph.BT
	records := map[int]*record{}
	medias := map[int]*media{}
	htmls := map[int]*htmlLabel{}
	// wrapped holds the lines of each label that wraps, of a node or of
	// an edge, by its index.
	wrapped, edgeWrapped := map[int][]any{}, map[int][]any{}
	// xhtmls holds the xlabel of HTML of each node, and edgeHTMLs the
	// labels of HTML of each edge, by their names.
	xhtmls := map[int]*htmlLabel{}
	edgeHTMLs := map[int]map[string]*htmlLabel{}
	// nodeMaths, xmaths, edgeMaths and clusterMaths hold the labels with
	// math, by the index of their row, and for an edge by their names.
	nodeMaths, xmaths, clusterMaths := map[int]*mathLabel{}, map[int]*mathLabel{}, map[int]*mathLabel{}
	edgeMaths := map[int]map[string]*mathLabel{}
	for i, r := range rows {
		if rec := readRecord(r, across); rec != nil {
			records[i] = rec
		}
	}
	for i, r := range rows {
		n := graph.LayoutNode{ID: text(r, fields["key"]), Cluster: text(r, fields["cluster"]), Rank: text(r, fields["rank"])}
		kind, ok := graph.ShapeOf(text(r, fields["shape"]))
		if !ok {
			kind = "rounded"
		}
		n.Shape = kind
		n.Width, n.Height = expr.Number(fields["width"].Get(r)), expr.Number(fields["height"].Get(r))
		if runs, ok := r["runs"].([]any); ok && len(runs) > 0 && r["html"] == nil {
			// A label in more than one font, such as markdown with bold
			// and italic, wraps here and draws as a label of HTML.
			size, limit := sizeOf(r, "fontSize"), expr.Number(r["wrap"])
			if m, ok := mediaOf(r, padding); ok && m.inline && limit > 0 {
				limit = math.Max(limit-m.w-4, 1)
			}
			r["html"] = runsHTML(runs, limit, func(t, weight string) float64 {
				w, _ := sizeAt(t, "", size, weight)
				return w
			})
		}
		h, ok, err := htmlOf(r, sizeAt, fontSize)
		if err != nil {
			return nil, fmt.Errorf("the label of HTML of node %s: %w", n.ID, err)
		}
		if ok {
			htmls[i] = h
			if !(n.Width > 0) || !(n.Height > 0) {
				n.Width, n.Height = h.size(kind, padding)
			}
		}
		if rec, ok := records[i]; ok {
			size := sizeOf(r, "fontSize")
			var merr error
			rec.math = func(v any, weight string) *mathLabel {
				ml, err := maths.linesOf(v, size, weight)
				if err != nil && merr == nil {
					merr = err
				}
				return ml
			}
			// The runs of a line or a cell draw as the runs of the label
			// of a node, with no wrap.
			rec.html = func(runs []any) *htmlLabel {
				src := runsHTML(runs, 0, func(t, weight string) float64 {
					w, _ := sizeAt(t, "", size, weight)
					return w
				})
				h, err := layHTML(src, sizeAt, size)
				if err != nil && merr == nil {
					merr = err
				}
				return h
			}
			n.Width, n.Height = rec.size(func(v any, weight string) (float64, float64) {
				if ml := rec.math(v, weight); ml != nil {
					return ml.w, ml.h
				}
				return measureAt(v, size, weight)
			}, padding)
			if merr != nil {
				return nil, fmt.Errorf("the fields of node %s: %w", n.ID, merr)
			}
		}
		label := fields["label"].Get(r)
		unwrapped := label
		var nm *mathLabel
		if _, ok := records[i]; !ok && htmls[i] == nil {
			if nm, err = maths.of(label, sizeOf(r, "fontSize"), weightOf(r)); err != nil {
				return nil, fmt.Errorf("the label of node %s: %w", n.ID, err)
			}
			if nm != nil {
				// A label with math is one row, with no wrap.
				nodeMaths[i] = nm
			} else {
				// A label wraps beside an icon in the line, so the icon
				// takes a part of the width.
				limit := expr.Number(r["wrap"])
				m, ok := mediaOf(r, padding)
				if ok && m.diagram {
					// The title of a diagram wraps at the width of the
					// drawing, when that is wider.
					limit = math.Max(limit, m.w)
				}
				if ok && m.inline {
					limit = math.Max(limit-m.w-4, 1)
				}
				var ls []any
				if label, ls = wrapRow(label, limit, sizeOf(r, "fontSize"), weightOf(r)); ls != nil {
					wrapped[i] = ls
				}
			}
		}
		// measureLabel measures the label of the node, as math or as text.
		measureLabel := func() (float64, float64) {
			if nm != nil {
				return nm.w, nm.h
			}
			if h := htmls[i]; h != nil && r["runs"] != nil {
				return h.lay.Width, h.lay.Height
			}
			return measureRow(r, label)
		}
		// minLabel is the least width of the box of the label, as Mermaid
		// sizes a node with minNodeWidth. A narrower label takes the
		// middle of the box, and the shape grows around the box. A node
		// with no label keeps its size.
		minLabel := expr.Number(r["minLabelWidth"])
		if m, ok := mediaOf(r, padding); ok {
			medias[i] = m
			m.tw, m.th = measureLabel()
			switch {
			case m.diagram:
				n.Width, n.Height = math.Max(m.fw, m.tw+2*padding), m.fh
				if m.tw > 0 {
					n.Height += m.th + 2*diagramTitle - diagramFrame
				}
			case m.inline:
				// The icon in the line is a part of the label.
				n.Width, n.Height = graph.NodeSize(kind, math.Max(m.tw+m.w+4, minLabel), math.Max(m.th, m.h), padding)
			default:
				n.Shape = "rect"
				n.Width, n.Height = math.Max(m.fw, m.tw), m.fh
				if m.tw > 0 {
					n.Height += 4 + m.th
				}
			}
		}
		if !(n.Width > 0) || !(n.Height > 0) {
			tw, th := measureLabel()
			if minLabel > tw && text(r, fields["label"]) != "" {
				tw = minLabel
			}
			if ms, ok := r["margin"].([]any); ok && len(ms) == 2 {
				// A margin of DOT is the space around the label in place
				// of the padding.
				n.Width, n.Height = graph.NodeSize(kind, tw+2*expr.Number(ms[0]), th+2*expr.Number(ms[1]), 0)
			} else {
				n.Width, n.Height = graph.NodeSize(kind, tw, th, padding)
			}
		}
		// A node of DOT with a width or a height and no fixedsize is at
		// least that size, and grows to fit its label.
		if v := expr.Number(r["minWidth"]); v > n.Width {
			n.Width = v
		}
		if v := expr.Number(r["minHeight"]); v > n.Height {
			n.Height = v
		}
		var xh *htmlLabel
		var xm *mathLabel
		if n.XLabelWidth, n.XLabelHeight, xh, xm, err = other(r, "x", sizeOf(r, "fontSize")); err != nil {
			return nil, fmt.Errorf("the xlabel of node %s: %w", n.ID, err)
		}
		if xh != nil {
			xhtmls[i] = xh
		}
		if xm != nil {
			xmaths[i] = xm
		}
		if b, ok := r["boxed"].(bool); ok && b {
			// The strip of the box is as high as the label on one line,
			// with no wrap, as Mermaid measures the title of the box of
			// a note.
			n.Boxed = true
			_, n.BoxTitle = measureRow(r, unwrapped)
		}
		in.Nodes = append(in.Nodes, n)
	}
	index := map[string]int{}
	for i, n := range in.Nodes {
		index[n.ID] = i
	}
	// boxes holds the box of each port of each node, as x, y, width and
	// height from its center.
	boxes := map[int]map[string][4]float64{}
	for i, rec := range records {
		boxes[i] = rec.boxes(in.Nodes[i].Width, in.Nodes[i].Height)
	}
	for i, h := range htmls {
		boxes[i] = h.ports()
	}
	// port returns the place of a port of a node from its center, or nil,
	// and the direction out of the node when the port names a side. A port
	// is a name, a side such as e, or both, as p:e. A port names the center
	// of its box, and the edge leaves the border of the node on the line
	// from it. A side names a point of the box of the port, or of the node,
	// and the edge leaves it in the direction of the side.
	port := func(id string, v any) ([]float64, []float64) {
		s, ok := v.(string)
		if !ok || s == "" {
			return nil, nil
		}
		i, ok := index[id]
		if !ok {
			return nil, nil
		}
		n := in.Nodes[i]
		name, side, _ := strings.Cut(s, ":")
		b, ok := boxes[i][name]
		if !ok {
			if side != "" {
				return nil, nil
			}
			// A word that names no port can be a side of the node.
			side, b = name, [4]float64{-n.Width / 2, -n.Height / 2, n.Width, n.Height}
		}
		if side == "" {
			return []float64{b[0] + b[2]/2, b[1] + b[3]/2}, nil
		}
		at, dir, ok := compass(side, b)
		if !ok {
			return nil, nil
		}
		return at, dir
	}
	for i, r := range edges {
		e := graph.LayoutEdge{Source: text(r, fields["source"]), Target: text(r, fields["target"])}
		e.SourcePort, e.SourceSide = port(e.Source, r["sourcePort"])
		e.TargetPort, e.TargetSide = port(e.Target, r["targetPort"])
		if m := expr.Number(fields["minlen"].Get(r)); m > 0 {
			e.MinLen = int(m)
		}
		// A weight of 0 is a weight, as in DOT. A row with no weight has
		// the weight 1.
		if v := fields["weight"].Get(r); v != nil && !expr.IsUndefined(v) {
			if w := expr.Number(v); w >= 0 && !math.IsInf(w, 1) {
				e.Weight = new(w)
			}
		}
		if c, ok := r["constraint"].(bool); ok && !c {
			e.NoConstraint = true
		}
		if c, ok := r["curve"].(string); ok {
			e.Curve = c
		}
		// An end with an arrowhead names it, and an end with none names
		// none.
		marker := func(v any) bool {
			s, ok := v.(string)
			return ok && s != "" && s != "none"
		}
		e.HeadMarker, e.TailMarker = marker(r["head"]), marker(r["tail"])
		size, endSize := sizeOf(r, "fontSize"), sizeOf(r, "endFontSize")
		if _, ok := r["endFontSize"]; !ok {
			endSize = size
		}
		hs := map[string]*htmlLabel{}
		ms := map[string]*mathLabel{}
		if runs, ok := r["runs"].([]any); ok && len(runs) > 0 && r["html"] == nil {
			// A label in more than one font wraps here and draws as a
			// label of HTML, as the label of a node.
			r["html"] = runsHTML(runs, expr.Number(r["wrap"]), func(t, weight string) float64 {
				w, _ := sizeAt(t, "", size, weight)
				return w
			})
		}
		if src, ok := r["html"].(string); ok && src != "" {
			h, err := layHTML(src, sizeAt, size)
			if err != nil {
				return nil, fmt.Errorf("the label of HTML of the edge %s -> %s: %w", e.Source, e.Target, err)
			}
			hs["label"] = h
			e.LabelWidth, e.LabelHeight = h.lay.Width+8, h.lay.Height+4
		} else {
			ml, err := maths.of(fields["label"].Get(r), size, "")
			if err != nil {
				return nil, fmt.Errorf("the label of the edge %s -> %s: %w", e.Source, e.Target, err)
			}
			if ml != nil {
				ms["label"] = ml
				e.LabelWidth, e.LabelHeight = ml.w+8, ml.h+4
			} else {
				label, ls := wrapRow(fields["label"].Get(r), expr.Number(r["wrap"]), size, "")
				if ls != nil {
					edgeWrapped[i] = ls
				}
				if lw, lh := measureAt(label, size, ""); lw > 0 {
					e.LabelWidth, e.LabelHeight = lw+8, lh+4
				}
			}
		}
		for _, l := range []struct {
			name string
			size float64
			w, h *float64
		}{
			{"head", endSize, &e.HeadLabelWidth, &e.HeadLabelHeight},
			{"tail", endSize, &e.TailLabelWidth, &e.TailLabelHeight},
			{"x", size, &e.XLabelWidth, &e.XLabelHeight},
		} {
			var h *htmlLabel
			var ml *mathLabel
			if *l.w, *l.h, h, ml, err = other(r, l.name, l.size); err != nil {
				return nil, fmt.Errorf("the %slabel of the edge %s -> %s: %w", l.name, e.Source, e.Target, err)
			}
			if h != nil {
				hs[l.name] = h
			}
			if ml != nil {
				ms[l.name] = ml
			}
		}
		if len(hs) > 0 {
			edgeHTMLs[i] = hs
		}
		if len(ms) > 0 {
			edgeMaths[i] = ms
		}
		if d := expr.Number(r["labelDistance"]); d > 0 {
			e.LabelDistance, e.LabelAngle = d, expr.Number(r["labelAngle"])
		}
		in.Edges = append(in.Edges, e)
	}
	clusterHTMLs := map[int]*htmlLabel{}
	// titles are the width and the height of the title of each cluster.
	titles := make([][2]float64, len(clusters))
	for i, r := range clusters {
		c := graph.LayoutCluster{ID: text(r, fields["key"]), Parent: expr.String(r["parent"])}
		if r["parent"] == nil {
			c.Parent = ""
		}
		if d, ok := r["direction"].(string); ok {
			c.Direction = d
		}
		if a, ok := r["algorithm"].(string); ok {
			c.Algorithm = a
		}
		// A title is in the weight 600, unless a style of the source
		// sets its weight.
		weight := cmp.Or(weightOf(r), "600")
		tw, th := measureAt(fields["label"].Get(r), sizeOf(r, "fontSize"), weight)
		ml, err := maths.of(fields["label"].Get(r), sizeOf(r, "fontSize"), weight)
		if err != nil {
			return nil, fmt.Errorf("the title of cluster %s: %w", c.ID, err)
		}
		if ml != nil {
			clusterMaths[i] = ml
			tw, th = ml.w, ml.h
		}
		if runs, ok := r["runs"].([]any); ok && len(runs) > 0 && r["html"] == nil {
			// A title in more than one style draws as a label of HTML.
			// Its lines start at the left, as those of a plain title do.
			src := runsHTML(runs, 0, func(string, string) float64 { return 0 })
			if strings.Contains(src, runsBreak) {
				src = strings.ReplaceAll(src, runsBreak, runsBreakLeft) + runsBreakLeft
			}
			r["html"] = src
		}
		if src, ok := r["html"].(string); ok && src != "" {
			h, err := layHTML(src, sizeAt, sizeOf(r, "fontSize"))
			if err != nil {
				return nil, fmt.Errorf("the label of HTML of cluster %s: %w", c.ID, err)
			}
			clusterHTMLs[i] = h
			tw, th = h.lay.Width, h.lay.Height
		}
		if tw > 0 {
			c.TitleWidth, c.TitleHeight, c.TitleTop = tw, th+4+titleTop+titleBottom, titleTop
			titles[i] = [2]float64{tw, th}
		}
		in.Clusters = append(in.Clusters, c)
	}
	if le, ok := p.env.(LayoutEnv); ok {
		picked, algorithm, err := le.Layout()
		if err != nil {
			return nil, err
		}
		if in.Algorithm = algorithm; picked != nil {
			engine = picked
		}
	}
	l, err := pack.Lay(engine, in)
	if err != nil {
		return nil, fmt.Errorf("laying out the graph: %w: %w", ErrParam, err)
	}
	for _, part := range l.Unsupported {
		ie, ok := p.env.(IssueEnv)
		if !ok {
			return nil, vega.Issue{Err: vega.ErrUnsupported, Path: "transform zuzu." + engine.Name(), Message: part}
		}
		if err := ie.Issue(vega.ErrUnsupported, "transform zuzu."+engine.Name(), "%s", part); err != nil {
			return nil, err
		}
	}
	out := make([]Row, 0, len(rows)+len(edges)+len(clusters))
	for i, r := range rows {
		o := clone(r)
		np := l.Nodes[i]
		o["kind"] = "node"
		if ls, ok := wrapped[i]; ok {
			o["lines"] = ls
		}
		o[as[0]], o[as[1]], o[as[2]], o[as[3]] = np.X, np.Y, np.Width, np.Height
		o[as[4]], o[as[5]] = float64(np.Rank), float64(np.Order)
		o["path"] = graph.ShapePath(in.Nodes[i].Shape, np.Width, np.Height)
		dx, dy := graph.TextOffset(in.Nodes[i].Shape, np.Width, np.Height)
		o["textX"], o["textY"] = np.X+dx, np.Y+dy
		o["xLabelX"], o["xLabelY"] = np.XLabelX, np.XLabelY
		o["xLabelWidth"], o["xLabelHeight"] = in.Nodes[i].XLabelWidth, in.Nodes[i].XLabelHeight
		if m, ok := medias[i]; ok {
			m.place(o, np)
		}
		out = append(out, o)
		if h, ok := htmls[i]; ok {
			x, y := np.X, np.Y
			if r["runs"] != nil {
				// The label sits where a label in one style does: in the
				// body of its shape, beside its icon or under its figure.
				x, y = expr.Number(o["textX"]), expr.Number(o["textY"])
			}
			out = append(out, h.rows(r, x, y, in.Nodes[i].Shape)...)
		}
		if h, ok := xhtmls[i]; ok {
			out = append(out, h.rows(linkRow(Row{"key": r["key"], "textColor": r["textColor"]}, r), np.XLabelX, np.XLabelY, "")...)
		}
		if ml, ok := nodeMaths[i]; ok {
			o["lines"] = []any{}
			out = append(out, ml.rows(mathBase(r, "textColor"), "node", expr.Number(o["textX"]), expr.Number(o["textY"]), false, false)...)
		}
		if ml, ok := xmaths[i]; ok {
			o["xLines"] = []any{}
			out = append(out, ml.rows(mathBase(r, "textColor"), "node", np.XLabelX, np.XLabelY, false, false)...)
		}
		if rec, ok := records[i]; ok {
			var fs []Row
			o["path"], fs = rec.rows(r, np, in.Nodes[i].Shape, padding, fontSize)
			out = append(out, fs...)
		}
		// The text of a label of more lines draws its first line at the
		// middle of that line, and the others below it, so the text takes
		// the y of its first line, and the box of the label the y of its
		// middle.
		size := sizeOf(r, "fontSize")
		o["textLineY"] = graph.FirstLine(expr.Number(o["textY"]), graph.LineCount(o["lines"]), size, "middle")
		o["xLabelLineY"] = graph.FirstLine(np.XLabelY, graph.LineCount(o["xLines"]), size, "middle")
	}
	for i, r := range edges {
		o := clone(r)
		ep := l.Edges[i]
		o["kind"] = "edge"
		if ls, ok := edgeWrapped[i]; ok {
			o["lines"] = ls
		}
		o["path"] = ep.Path
		o["labelX"], o["labelY"] = ep.LabelX, ep.LabelY
		o["labelWidth"], o["labelHeight"] = in.Edges[i].LabelWidth, in.Edges[i].LabelHeight
		o["endX"], o["endY"], o["endAngle"] = ep.EndX, ep.EndY, ep.EndAngle
		o["startX"], o["startY"], o["startAngle"] = ep.StartX, ep.StartY, ep.StartAngle
		le := in.Edges[i]
		o["headLabelX"], o["headLabelY"], o["headLabelWidth"], o["headLabelHeight"] = ep.HeadLabelX, ep.HeadLabelY, le.HeadLabelWidth, le.HeadLabelHeight
		o["tailLabelX"], o["tailLabelY"], o["tailLabelWidth"], o["tailLabelHeight"] = ep.TailLabelX, ep.TailLabelY, le.TailLabelWidth, le.TailLabelHeight
		o["xLabelX"], o["xLabelY"], o["xLabelWidth"], o["xLabelHeight"] = ep.XLabelX, ep.XLabelY, le.XLabelWidth, le.XLabelHeight
		pts := make([]any, len(ep.Points))
		for j, pt := range ep.Points {
			pts[j] = []any{pt[0], pt[1]}
		}
		o["points"] = pts
		out = append(out, o)
		out = append(out, colorLines(o)...)
		size, endSize := sizeOf(r, "fontSize"), sizeOf(r, "endFontSize")
		hs := edgeHTMLs[i]
		// The labels at the ends take the color of the ends, and the
		// others the color of the label of the edge.
		end := r["endColor"]
		if end == nil {
			end = r["textColor"]
		}
		for _, l := range []struct {
			name  string
			x, y  float64
			color any
		}{
			{"label", ep.LabelX, ep.LabelY, r["textColor"]}, {"head", ep.HeadLabelX, ep.HeadLabelY, end},
			{"tail", ep.TailLabelX, ep.TailLabelY, end}, {"x", ep.XLabelX, ep.XLabelY, r["textColor"]},
		} {
			if h, ok := hs[l.name]; ok {
				hr := h.rows(linkRow(Row{"key": r["key"], "stroke": r["stroke"], "textColor": l.color}, r), l.x, l.y, "")
				if l.name == "label" && r["runs"] != nil || r[l.name+"Runs"] != nil {
					runPart(hr, "edge")
				}
				out = append(out, hr...)
			}
			if ml, ok := edgeMaths[i][l.name]; ok {
				lines, color := l.name+"Lines", "textColor"
				switch l.name {
				case "label":
					lines = "lines"
				case "head", "tail":
					color = "endColor"
				}
				o[lines] = []any{}
				out = append(out, ml.rows(mathBase(r, color), "edge", l.x, l.y, false, false)...)
			}
		}
		// The text of each label takes the y of its first line, as the
		// text of a node does.
		o["labelLineY"] = graph.FirstLine(ep.LabelY, graph.LineCount(o["lines"]), size, "middle")
		o["headLabelLineY"] = graph.FirstLine(ep.HeadLabelY, graph.LineCount(o["headLines"]), endSize, "middle")
		o["tailLabelLineY"] = graph.FirstLine(ep.TailLabelY, graph.LineCount(o["tailLines"]), endSize, "middle")
		o["xLabelLineY"] = graph.FirstLine(ep.XLabelY, graph.LineCount(o["xLines"]), size, "middle")
	}
	for i, r := range clusters {
		o := clone(r)
		cp := l.Clusters[i]
		o["kind"] = "cluster"
		o["x"], o["y"], o["width"], o["height"] = cp.X, cp.Y, cp.Width, cp.Height
		o["depth"], o["titleX"], o["titleY"] = float64(cp.Depth), cp.TitleX, cp.TitleY
		if cp.TitleAngle != 0 {
			o["titleAngle"] = cp.TitleAngle
		}
		o["titleWidth"], o["titleHeight"] = titles[i][0], titles[i][1]
		out = append(out, o)
		if ml, ok := clusterMaths[i]; ok && cp.Width > 0 {
			// The text of the title draws nothing, and the math draws it.
			o["label"], o["lines"] = "", []any{}
			mr := ml.rows(mathBase(r, "textColor"), "cluster", cp.TitleX, cp.TitleY, true, true)
			// When the title turns, its math turns around the place of the
			// title, as the text of a title does.
			turnRows(mr, cp.TitleX, cp.TitleY, cp.TitleAngle)
			out = append(out, mr...)
		}
		if h, ok := clusterHTMLs[i]; ok && cp.Width > 0 {
			hr := h.rows(linkRow(Row{"key": r["key"], "stroke": r["stroke"], "textColor": r["textColor"]}, r), cp.TitleX+h.lay.Width/2, cp.TitleY+h.lay.Height/2, "")
			// When the title turns, its HTML turns around the place of the
			// title, as the text of a title does. Each row keeps the link
			// of the cell that it lay in before it turned.
			turnHTMLRows(hr, cp.TitleX, cp.TitleY, cp.TitleAngle)
			if r["runs"] != nil {
				runPart(hr, "cluster")
			}
			out = append(out, hr...)
		}
	}
	// A title of HTML sits above the layout, at its left.
	if src, err := p.str("titleHTML", ""); err != nil {
		return nil, err
	} else if src != "" {
		size, err := p.number("titleFontSize", fontSize)
		if err != nil {
			return nil, err
		}
		h, err := layHTML(src, sizeAt, size)
		if err != nil {
			return nil, fmt.Errorf("the title of HTML: %w", err)
		}
		out = append(out, h.rows(Row{"key": "title"}, h.lay.Width/2, -h.lay.Height/2-8, "")...)
	}
	return append(out, legendRows(p, l.Height)...), nil
}

// The legend of a graph: the space over it, the height of a row, the size
// of a swatch, and the space between a swatch and its text.
const (
	legendTop, legendRow     = 20.0, 17.0
	legendSwatch, legendText = 10.0, 6.0
)

// legendRows returns the rows of the legend of the parameter legend, under
// a layout of a height, at its left: a row of the kind legendTitle, and a
// row of the kind legend for each entry, with the box of its swatch and
// the place of its text.
func legendRows(p *params, height float64) []Row {
	v, _, err := p.raw("legend")
	list, _ := v.([]any)
	if err != nil || len(list) == 0 {
		return nil
	}
	y := height + legendTop
	out := []Row{{"kind": "legendTitle", "label": "Legend", "textX": 0.0, "textY": y}}
	for _, e := range list {
		m, ok := e.(map[string]any)
		if !ok {
			continue
		}
		y += legendRow
		o := clone(m)
		o["kind"], o["x"], o["y"], o["width"], o["height"] = "legend", 0.0, y-legendSwatch/2, legendSwatch, legendSwatch
		o["textX"], o["textY"] = legendSwatch+legendText, y
		out = append(out, o)
	}
	return out
}

// colorLines draws an edge of more than one color, whose row lists its
// colors in strokes and their weights in weights, as graph.ColorLines
// says. The row of the edge takes the path of its own color: the first of
// lines side by side, and the last of lines one after another, the color
// of its arrowheads. It returns a row of the kind edgeLine for each other
// color, which the paint _linePaint of the edge draws. A line is 2 pixels
// from the next, as in Graphviz, or the width of the line when it is
// wider.
func colorLines(o Row) []Row {
	list, ok := o["strokes"].([]any)
	if !ok || len(list) < 2 {
		return nil
	}
	var weights []float64
	if ws, ok := o["weights"].([]any); ok {
		for _, w := range ws {
			weights = append(weights, expr.Number(w))
		}
	}
	gap := math.Max(2, expr.Number(o["strokeWidth"]))
	// The lines side by side end at the arrowheads.
	size := expr.Number(o["arrowSize"])
	tail := graph.ArrowLength(strOf(o["tail"]), size)
	head := graph.ArrowLength(strOf(o["head"]), size)
	paths := graph.ColorLines(strOf(o["path"]), len(list), weights, gap, tail, head)
	if paths == nil {
		return nil
	}
	own := 0
	if weights != nil {
		own = len(list) - 1
	}
	o["path"] = paths[own]
	var out []Row
	for k, c := range list {
		if k == own {
			continue
		}
		l := Row{"kind": "edgeLine", "key": o["key"], "path": paths[k], "stroke": c, "_paint": o["_linePaint"]}
		for _, f := range []string{"strokeWidth", "strokeDash"} {
			if v, ok := o[f]; ok {
				l[f] = v
			}
		}
		copyLink(l, o)
		out = append(out, l)
	}
	return out
}

// media is the icon or the image of a node, which the transform zuzu.icon
// sized: the size of the icon, the size of its form, and the size of the
// label.
type media struct {
	w, h, fw, fh, tw, th float64
	form, pos            string
	inline               bool
	// diagram says that the media is a whole diagram.
	diagram bool
}

// A whole diagram in a node draws on a panel that is diagramInset wider
// than the drawing on each side, and the shape of the node is a frame of
// diagramFrame around the panel. A label draws over the panel, with
// diagramTitle above it and below it (D68).
const (
	diagramFrame, diagramInset = 6.0, 10.0
	diagramTitle               = 6.0
)

// mediaOf returns the media of a row of a node, or false for none.
func mediaOf(r Row, padding float64) (*media, bool) {
	w, h := expr.Number(r["mediaWidth"]), expr.Number(r["mediaHeight"])
	if !(w > 0) || !(h > 0) {
		return nil, false
	}
	if strOf(r["diagram"]) != "" {
		return &media{w: w, h: h, fw: w + 2*(diagramFrame+diagramInset), fh: h + 2*(diagramFrame+diagramInset), diagram: true}, true
	}
	m := &media{w: w, h: h, fw: w, fh: h, form: strOf(r["iconForm"]), pos: strOf(r["iconPos"])}
	m.inline, _ = r["iconInline"].(bool)
	switch m.form {
	case "square", "rounded":
		m.fw, m.fh = w+2*padding, h+2*padding
	case "circle":
		d := math.Hypot(w, h) + padding
		m.fw, m.fh = d, d
	default:
		m.form = ""
	}
	return m, true
}

// place writes the places of the media and the label of a node: mediaX
// and mediaY, the center of the icon, mediaLeft and mediaTop, its top
// left, textX and textY, the center of the label, and formPath, the path of
// the form around the icon.
func (m *media) place(o Row, np graph.NodePlace) {
	x, y := np.X, np.Y
	if m.diagram {
		// The panel fills the node under the label, and the drawing sits in
		// the middle of the panel.
		top := y - np.Height/2 + diagramFrame
		if m.tw > 0 {
			o["textY"] = y - np.Height/2 + diagramTitle + m.th/2
			top = y - np.Height/2 + 2*diagramTitle + m.th
		}
		o["panelLeft"], o["panelTop"] = x-np.Width/2+diagramFrame, top
		w, h := np.Width-2*diagramFrame, y+np.Height/2-diagramFrame-top
		o["panelWidth"], o["panelHeight"] = w, h
		o["mediaLeft"], o["mediaTop"] = x-m.w/2, top+(h-m.h)/2
		return
	}
	if m.inline {
		left := x - (m.w+4+m.tw)/2
		o["mediaX"], o["mediaY"] = left+m.w/2, y
		o["textX"] = left + m.w + 4 + m.tw/2
	} else {
		o["path"] = ""
		top := y - np.Height/2
		my, ty := top+m.fh/2, top+m.fh+4+m.th/2
		if m.pos == "t" && m.tw > 0 {
			ty, my = top+m.th/2, top+m.th+4+m.fh/2
		}
		o["mediaX"], o["mediaY"], o["textY"] = x, my, ty
		if m.form != "" {
			kind := map[string]string{"square": "rect", "rounded": "rounded", "circle": "circle"}[m.form]
			o["formPath"] = graph.ShapePath(kind, m.fw, m.fh)
		}
	}
	o["mediaLeft"] = expr.Number(o["mediaX"]) - m.w/2
	o["mediaTop"] = expr.Number(o["mediaY"]) - m.h/2
}

// wrapText breaks each line of a text at its spaces into lines that are no
// wider than limit, as Mermaid wraps a label. width measures a line. A line
// that fits stays as it is. A word that is wider than limit takes a line of
// its own, or, with breakWords, breaks between two letters into pieces
// that fit, with at least one letter in each.
func wrapText(s string, limit float64, breakWords bool, width func(string) float64) []string {
	var out []string
	for line := range strings.SplitSeq(s, "\n") {
		if width(line) <= limit {
			out = append(out, line)
			continue
		}
		cur := ""
		for w := range strings.FieldsSeq(line) {
			next := w
			if cur != "" {
				next = cur + " " + w
			}
			if width(next) <= limit {
				cur = next
				continue
			}
			if cur != "" {
				out = append(out, cur)
				cur = ""
			}
			if width(w) <= limit {
				cur = w
				continue
			}
			if !breakWords {
				out = append(out, w)
				continue
			}
			rs := []rune(w)
			for len(rs) > 0 {
				k := 1
				for k < len(rs) && width(string(rs[:k+1])) <= limit {
					k++
				}
				if k == len(rs) {
					cur = string(rs)
					break
				}
				out = append(out, string(rs[:k]))
				rs = rs[k:]
			}
		}
		if cur != "" {
			out = append(out, cur)
		}
	}
	return out
}

// linkRow copies the link and the tooltip of src into dst, and returns dst.
func linkRow(dst, src Row) Row {
	copyLink(dst, src)
	return dst
}
