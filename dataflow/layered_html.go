package dataflow

import (
	"maps"
	"math"
	"slices"
	"strings"

	"github.com/xo/okage/html"

	"github.com/xo/zuzu/expr"
	"github.com/xo/zuzu/graph"
	"github.com/xo/zuzu/scene"
)

// htmlLabel is a label of HTML of a node, laid out by the package html of
// okage (D31): the label, its layout, and the margin around it.
type htmlLabel struct {
	label  *html.Label
	lay    *html.Layout
	mx, my float64
	// grads holds the gradient of each table and each cell, by the
	// *html.Table or the *html.Cell, as gradientangle and style=radial
	// set it.
	grads map[any]graph.HTMLGradient
	// links holds the link and the tooltip of each table and each cell
	// that has one, by the *html.Table or the *html.Cell (D32).
	links map[any]graph.HTMLLink
}

// sizeFunc measures a text in a font, a size and a weight.
type sizeFunc func(text, font string, size float64, weight string) (float64, float64)

// htmlOf lays out the label of HTML of a row of a node, or returns false
// for none. The parser of DOT already reported the parts that the label
// does not draw, so they are not reported again.
func htmlOf(r Row, size sizeFunc, fontSize float64) (*htmlLabel, bool, error) {
	src, ok := r["html"].(string)
	if !ok || src == "" {
		return nil, false, nil
	}
	if v := expr.Number(r["fontSize"]); v > 0 {
		fontSize = v
	}
	h, err := layHTML(src, size, fontSize)
	if err != nil {
		return nil, false, err
	}
	if ms, ok := r["margin"].([]any); ok && len(ms) == 2 {
		h.mx, h.my = expr.Number(ms[0]), expr.Number(ms[1])
	}
	return h, true, nil
}

// layHTML lays out a label of HTML in a size of font.
func layHTML(src string, size sizeFunc, fontSize float64) (*htmlLabel, error) {
	src, tables, cells := graph.HTMLGradients(src)
	src, linkTables, linkCells := graph.HTMLLinks(src, true)
	// A link with a scheme that zuzu does not write draws no link, and
	// the parser of DOT reported it.
	for _, list := range [][]graph.HTMLLink{linkTables, linkCells} {
		for i := range list {
			if !scene.LinkAllowed(list[i].Href) {
				list[i].Href = ""
			}
		}
	}
	l, _, err := html.Parse(src)
	if err != nil {
		return nil, err
	}
	grads := map[any]graph.HTMLGradient{}
	links := map[any]graph.HTMLLink{}
	// The tables and the cells come in the order of the source, as a walk
	// of the tree finds them.
	var walk func(t *html.Table)
	walk = func(t *html.Table) {
		if len(tables) > 0 {
			grads[t], tables = tables[0], tables[1:]
		}
		if len(linkTables) > 0 {
			if ln := linkTables[0]; ln != (graph.HTMLLink{}) {
				links[t] = ln
			}
			linkTables = linkTables[1:]
		}
		for _, r := range t.Rows {
			for _, c := range r.Cells {
				if len(cells) > 0 {
					grads[c], cells = cells[0], cells[1:]
				}
				if len(linkCells) > 0 {
					if ln := linkCells[0]; ln != (graph.HTMLLink{}) {
						links[c] = ln
					}
					linkCells = linkCells[1:]
				}
				if c.Table != nil {
					walk(c.Table)
				}
			}
		}
	}
	if l.Table != nil {
		walk(l.Table)
	}
	m := func(text string, st html.TextStyle) (html.Metrics, error) {
		weight := ""
		if st.Bold {
			weight = "bold"
		}
		w, h := size(text, st.Family, st.Size, weight)
		return html.Metrics{Width: w, Height: h, Ascent: 0.8 * h}, nil
	}
	lay, err := l.Layout(html.WithMeasure(m), html.WithTextStyle(html.TextStyle{Size: fontSize}))
	if err != nil {
		return nil, err
	}
	return &htmlLabel{label: l, lay: lay, mx: 8, my: 4, grads: grads, links: links}, nil
}

// size returns the size of a node of a shape around the label, with the
// margin around a node with no shape, and the padding of a shape around
// another.
func (h *htmlLabel) size(kind string, padding float64) (float64, float64) {
	if kind == "none" {
		return h.lay.Width + 2*h.mx, h.lay.Height + 2*h.my
	}
	return graph.NodeSize(kind, h.lay.Width, h.lay.Height, padding)
}

// ports returns the box of each port of the label, as x, y, width and
// height from the center of the node.
func (h *htmlLabel) ports() map[string][4]float64 {
	out := map[string][4]float64{}
	for name, b := range h.lay.Ports {
		out[name] = [4]float64{b.X - h.lay.Width/2, b.Y - h.lay.Height/2, b.Width, b.Height}
	}
	return out
}

// lineDash returns the dash of a line style.
func lineDash(s html.LineStyle) []any {
	switch s {
	case html.LineDashed:
		return []any{5.0, 4.0}
	case html.LineDotted:
		return []any{1.0, 3.0}
	}
	return []any{}
}

// paintSig sets the signature of the keys of a list that a row holds, in
// the field _paint, as the compile of a graph lists them.
func paintSig(o Row, keys ...string) {
	var set []string
	for _, k := range keys {
		if _, ok := o[k]; ok {
			set = append(set, k)
		}
	}
	o["_paint"] = strings.Join(set, ",")
}

// colorOf returns a raw color of a label as CSS, or false for an empty or
// unknown one.
func colorOf(v string) (string, bool) {
	if v == "" {
		return "", false
	}
	return graph.Color(v)
}

// gradient returns the gradient of the fill of a box, or false for a fill
// of one color.
func (h *htmlLabel) gradient(b html.Box) (map[string]any, bool) {
	if !strings.Contains(b.Fill, ":") {
		return nil, false
	}
	var g graph.HTMLGradient
	if b.Cell != nil {
		g = h.grads[b.Cell]
	} else if b.Table != nil {
		g = h.grads[b.Table]
	}
	return graph.Gradient(b.Fill, g.Angle, g.Radial)
}

// rows writes the rows that draw the label of a node at its center: its
// boxes, its rules, the lines under, over and through its text, and its
// runs of text. A node with no shape fills its outer table with the fill
// of a node of the theme, and the stroke and the font color of the node
// go to the borders and the text that set none.
func (h *htmlLabel) rows(r Row, x, y float64, kind string) []Row {
	x0, y0 := x-h.lay.Width/2, y-h.lay.Height/2
	stroke, _ := r["stroke"].(string)
	text, _ := r["textColor"].(string)
	var out []Row
	for _, b := range h.lay.Boxes {
		o := Row{"kind": "htmlBox", "key": r["key"]}
		sw := b.StrokeWidth
		o["x"], o["y"] = x0+b.X+sw/2, y0+b.Y+sw/2
		o["width"], o["height"] = math.Max(b.Width-sw, 0), math.Max(b.Height-sw, 0)
		o["strokeWidth"], o["strokeDash"] = sw, lineDash(b.Style.Line)
		o["cornerRadius"] = 0.0
		if b.Style.Rounded {
			o["cornerRadius"] = 6.0
		}
		if g, ok := h.gradient(b); ok {
			o["fill"] = g
		} else if c, ok := colorOf(b.Fill); ok {
			o["fill"] = c
		} else if b.Table != h.label.Table || kind != "none" {
			o["fill"] = "transparent"
		}
		switch c, ok := colorOf(b.Stroke); {
		case sw <= 0:
			o["stroke"] = "transparent"
		case ok:
			o["stroke"] = c
		case stroke != "":
			o["stroke"] = stroke
		}
		paintSig(o, "fill", "stroke")
		out = append(out, o)
	}
	for _, ru := range h.lay.Rules {
		o := Row{"kind": "htmlRule", "key": r["key"]}
		o["x"], o["y"], o["x2"], o["y2"] = x0+ru.X1, y0+ru.Y1, x0+ru.X2, y0+ru.Y2
		o["strokeWidth"], o["strokeDash"] = ru.Width, lineDash(ru.Line)
		if c, ok := colorOf(ru.Stroke); ok {
			o["stroke"] = c
		} else if stroke != "" {
			o["stroke"] = stroke
		}
		paintSig(o, "stroke")
		out = append(out, o)
	}
	for _, run := range h.lay.Runs {
		color, ok := colorOf(run.Color)
		if !ok {
			color = graph.Contrast(run.Under)
		}
		if color == "" {
			color = text
		}
		size := run.Style.Size
		mid := y0 + run.Top + run.Height/2 - run.Shift
		o := Row{"kind": "htmlRun", "key": r["key"], "x": x0 + run.X, "y": mid, "text": keepSpaces(run.Text), "fontSize": size}
		o["fontWeight"], o["fontStyle"] = "normal", "normal"
		if run.Style.Bold {
			o["fontWeight"] = "bold"
		}
		if run.Style.Italic {
			o["fontStyle"] = "italic"
		}
		if color != "" {
			o["fill"] = color
		}
		if run.Style.Family != "" {
			o["font"] = run.Style.Family
		}
		paintSig(o, "fill", "font")
		out = append(out, o)
		// zuzu draws no decoration of text, so a line under, over or
		// through a run is a thin box in the color of the text.
		for _, d := range []struct {
			on bool
			at float64
		}{{run.Underline, 0.5}, {run.Strike, 0.05}, {run.Overline, -0.55}} {
			if !d.on {
				continue
			}
			t := math.Max(size/14, 1)
			o := Row{"kind": "htmlDeco", "key": r["key"], "x": x0 + run.X, "y": mid + d.at*size - t/2, "width": run.Width, "height": t}
			if color != "" {
				o["fill"] = color
			}
			paintSig(o, "fill")
			out = append(out, o)
		}
	}
	for _, o := range out {
		copyLink(o, r)
	}
	h.cellLinks(out, x0, y0)
	return out
}

// turnHTMLRows turns the rows of a label of HTML by angle degrees around
// the point x, y, as turnRows turns the rows of math, so that the label
// lies where a text at x, y with that angle lies. A run of text moves
// around the point and takes the field angle. A rule turns its two ends.
// A box and a line under, over or through a run have no angle in Vega, so
// each one becomes the box between its two turned corners, and the
// gradient of its fill turns with it. A box stays exact only for a
// multiple of 90 degrees, and the title of a lane turns by -90. An angle
// of 0 leaves the rows as they are.
func turnHTMLRows(rows []Row, x, y, angle float64) {
	if angle == 0 {
		return
	}
	sin, cos := turnSincos(angle)
	turn := func(px, py float64) (float64, float64) {
		dx, dy := px-x, py-y
		return x + dx*cos - dy*sin, y + dx*sin + dy*cos
	}
	for _, r := range rows {
		x1, y1 := turn(expr.Number(r["x"]), expr.Number(r["y"]))
		switch r["kind"] {
		case "htmlRun":
			r["x"], r["y"], r["angle"] = x1, y1, angle
		case "htmlRule":
			x2, y2 := turn(expr.Number(r["x2"]), expr.Number(r["y2"]))
			r["x"], r["y"], r["x2"], r["y2"] = x1, y1, x2, y2
		case "htmlBox", "htmlDeco":
			x2, y2 := turn(expr.Number(r["x"])+expr.Number(r["width"]), expr.Number(r["y"])+expr.Number(r["height"]))
			r["x"], r["y"] = math.Min(x1, x2), math.Min(y1, y2)
			r["width"], r["height"] = math.Abs(x2-x1), math.Abs(y2-y1)
			if g, ok := r["fill"].(map[string]any); ok {
				r["fill"] = turnGradient(g, sin, cos)
			}
		}
	}
}

// turnGradient returns a gradient of the fill of a box that turns with the
// box by a multiple of 90 degrees, given its sine and its cosine. Each
// point of the gradient is a fraction of the box, so it turns around the
// center of the box. A coordinate of a radial gradient keeps a little off
// 0, because a coordinate of 0 reads as the center.
func turnGradient(g map[string]any, sin, cos float64) map[string]any {
	out := maps.Clone(g)
	radial := g["gradient"] == "radial"
	for _, k := range [][2]string{{"x1", "y1"}, {"x2", "y2"}} {
		u, uok := g[k[0]].(float64)
		v, vok := g[k[1]].(float64)
		if !uok || !vok {
			continue
		}
		du, dv := u-0.5, v-0.5
		tu, tv := 0.5+du*cos-dv*sin, 0.5+du*sin+dv*cos
		tu, tv = math.Round(tu*1e4)/1e4, math.Round(tv*1e4)/1e4
		if radial {
			tu, tv = math.Max(tu, 0.001), math.Max(tv, 0.001)
		}
		out[k[0]], out[k[1]] = tu, tv
	}
	return out
}

// cellLinks gives each row of a label of HTML the link and the tooltip of
// the innermost table or cell with one that holds it, over the link and
// the tooltip of the node, the edge or the cluster (D32). A row holds the
// middle of its box, of its line or of its text.
func (h *htmlLabel) cellLinks(out []Row, x0, y0 float64) {
	if len(h.links) == 0 {
		return
	}
	type area struct {
		x1, y1, x2, y2 float64
		link           graph.HTMLLink
	}
	var areas []area
	for _, b := range h.lay.Boxes {
		var ln graph.HTMLLink
		var ok bool
		if b.Cell != nil {
			ln, ok = h.links[b.Cell]
		} else if b.Table != nil {
			ln, ok = h.links[b.Table]
		}
		if ok {
			areas = append(areas, area{x0 + b.X, y0 + b.Y, x0 + b.X + b.Width, y0 + b.Y + b.Height, ln})
		}
	}
	for _, o := range out {
		var x, y float64
		switch o["kind"] {
		case "htmlRule":
			x, y = (expr.Number(o["x"])+expr.Number(o["x2"]))/2, (expr.Number(o["y"])+expr.Number(o["y2"]))/2
		case "htmlRun":
			// A run starts at x, and its text is of a width that the
			// layout knows only by its text, so its start counts.
			x, y = expr.Number(o["x"])+0.5, expr.Number(o["y"])
		default:
			x, y = expr.Number(o["x"])+expr.Number(o["width"])/2, expr.Number(o["y"])+expr.Number(o["height"])/2
		}
		best := -1
		for i, a := range areas {
			if x < a.x1 || x > a.x2 || y < a.y1 || y > a.y2 {
				continue
			}
			if best < 0 || (a.x2-a.x1)*(a.y2-a.y1) < (areas[best].x2-areas[best].x1)*(areas[best].y2-areas[best].y1) {
				best = i
			}
		}
		if best < 0 {
			continue
		}
		if ln := areas[best].link; ln.Href != "" {
			o["href"] = ln.Href
		}
		if ln := areas[best].link; ln.Tooltip != "" {
			o["tooltip"] = ln.Tooltip
		}
	}
}

// copyLink copies the link and the tooltip of a node, an edge or a cluster
// into a row that draws a part of it (D32).
func copyLink(dst, src Row) {
	for _, k := range []string{"href", "tooltip"} {
		if v, ok := src[k]; ok && v != nil {
			dst[k] = v
		}
	}
}

// keepSpaces turns the spaces at the ends of a run, and each space after
// another, into no-break spaces, which SVG does not collapse. The run keeps
// the width that the layout measured.
func keepSpaces(s string) string {
	if !strings.Contains(s, " ") {
		return s
	}
	r := []rune(s)
	for i := range r {
		if r[i] != ' ' {
			continue
		}
		if i == 0 || i == len(r)-1 || r[i-1] == ' ' || r[i-1] == '\u00a0' {
			r[i] = '\u00a0'
		}
	}
	return string(r)
}

// compass returns the place of a side of a box, as x and y from the
// center of the node, and the direction out of the box at it, or false for
// a word that is not a side. The center, c or _, has no direction.
func compass(side string, b [4]float64) ([]float64, []float64, bool) {
	l, t, w, h := b[0], b[1], b[2], b[3]
	cx, cy := l+w/2, t+h/2
	d := 1 / math.Sqrt2
	switch strings.ToLower(side) {
	case "n":
		return []float64{cx, t}, []float64{0, -1}, true
	case "ne":
		return []float64{l + w, t}, []float64{d, -d}, true
	case "e":
		return []float64{l + w, cy}, []float64{1, 0}, true
	case "se":
		return []float64{l + w, t + h}, []float64{d, d}, true
	case "s":
		return []float64{cx, t + h}, []float64{0, 1}, true
	case "sw":
		return []float64{l, t + h}, []float64{-d, d}, true
	case "w":
		return []float64{l, cy}, []float64{-1, 0}, true
	case "nw":
		return []float64{l, t}, []float64{-d, -d}, true
	case "c", "_":
		return []float64{cx, cy}, nil, true
	}
	return nil, nil, false
}

// runPart names the part of the graph, edge or cluster, in the kind of each
// row that draws the runs of its label, such as edgeRun and edgeDeco, so
// that the runs take the style of the label of that part.
func runPart(rows []Row, part string) {
	for _, r := range rows {
		switch r["kind"] {
		case "htmlRun":
			r["kind"] = part + "Run"
		case "htmlDeco":
			r["kind"] = part + "Deco"
		}
	}
}

// runWord is a word of a run of a label, or a part of a word that has
// another style than the rest of it, with the tags of HTML of its style.
type runWord struct {
	text string
	tags []string
	bold bool
}

// runTags lists the styles of a run and the tag of each, from the outside
// to the inside.
var runTags = []struct{ key, tag string }{
	{"bold", "B"}, {"italic", "I"}, {"underline", "U"}, {"strike", "S"}, {"sub", "SUB"}, {"sup", "SUP"},
}

// runsBreak ends a line of the runs of a label, which centers, and
// runsBreakLeft a line that starts at the left.
const (
	runsBreak     = "<BR/>"
	runsBreakLeft = `<BR ALIGN="LEFT"/>`
)

// runsHTML returns the source of a label of HTML that draws the runs of a
// label in their styles, such as a string of markdown of Mermaid, with a
// line break where the words pass the width limit, or where a run "\n"
// starts a new line. A limit of 0 does not wrap. width measures a word in a
// weight. A word whose parts differ in style, such as the 2 of a formula
// below its line, stays on one line.
func runsHTML(runs []any, limit float64, width func(text, weight string) float64) string {
	// Each line holds words, and each word its parts in one style.
	lines := [][][]runWord{nil}
	joins := false
	for _, v := range runs {
		m, _ := v.(map[string]any)
		t, _ := m["text"].(string)
		if t == "\n" {
			lines, joins = append(lines, nil), false
			continue
		}
		var tags []string
		for _, st := range runTags {
			if on, _ := m[st.key].(bool); on {
				tags = append(tags, st.tag)
			}
		}
		bold, _ := m["bold"].(bool)
		for i, f := range strings.Split(t, " ") {
			if i > 0 {
				joins = false
			}
			if f == "" {
				continue
			}
			line := &lines[len(lines)-1]
			part := runWord{f, tags, bold}
			if joins && len(*line) > 0 {
				(*line)[len(*line)-1] = append((*line)[len(*line)-1], part)
			} else {
				*line = append(*line, []runWord{part})
			}
			joins = true
		}
	}
	space := width(" ", "normal")
	esc := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;")
	var b strings.Builder
	// open holds the tags of the part before, and lined says that they
	// draw a line under or through it. The line goes on over the space
	// before a part with the same tags.
	var open []string
	lined := false
	end := func() {
		for _, t := range slices.Backward(open) {
			b.WriteString("</" + t + ">")
		}
		open, lined = nil, false
	}
	for i, line := range lines {
		if i > 0 {
			end()
			b.WriteString(runsBreak)
		}
		used := 0.0
		for j, word := range line {
			w := 0.0
			for _, p := range word {
				weight := "normal"
				if p.bold {
					weight = "bold"
				}
				w += width(p.text, weight)
			}
			switch {
			case j == 0:
				used = w
			case limit > 0 && used+space+w > limit:
				end()
				b.WriteString(runsBreak)
				used = w
			default:
				if !lined || !slices.Equal(open, word[0].tags) {
					end()
				}
				b.WriteByte(' ')
				used += space + w
			}
			for _, p := range word {
				if !slices.Equal(open, p.tags) {
					end()
					for _, t := range p.tags {
						b.WriteString("<" + t + ">")
					}
					open, lined = p.tags, slices.Contains(p.tags, "U") || slices.Contains(p.tags, "S")
				}
				b.WriteString(esc.Replace(p.text))
			}
		}
	}
	end()
	return b.String()
}
