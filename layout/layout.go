// Package layout draws the guides of a chart in the look of zuzu: the axes,
// the legends and the titles (D12). It also measures the bounds of a scene,
// which the autosize of a spec reads. The rules of the look are in
// docs/STYLE.md. The view resolves each guide from the spec, and this
// package draws it.
package layout

import (
	"cmp"
	"math"

	"github.com/xo/zuzu/internal/shape"
	"github.com/xo/zuzu/scene"
	"github.com/xo/zuzu/text"
	"github.com/xo/zuzu/theme"
)

// The sizes of the type of docs/STYLE.md.
const (
	// LabelSize is the size of a label of an axis or a legend.
	LabelSize = 11
	// SmallSize is the size of the title of an axis or a legend.
	SmallSize = 10
	// TitleSize is the size of the title of a chart.
	TitleSize = 16
	// SubtitleSize is the size of a subtitle.
	SubtitleSize = 12.5
	// LabelPad is the space between a label of an axis and the line of the
	// axis by default: a tick and the padding of a label (D46).
	LabelPad = theme.TickSize + theme.LabelPadding
	// MaxLabels is the most labels that an axis of numbers has.
	MaxLabels = 6
)

// Style is what a guide draws with: the colors of the theme, the font and
// the measure of text.
type Style struct {
	Theme   theme.Theme
	Font    string
	Measure text.Measurer
	// Markup says that the text of the guides is text with markup, whose
	// tags style its parts (D67).
	Markup bool
}

// itoa writes a small integer.
func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b []byte
	for n > 0 {
		b = append([]byte{byte('0' + n%10)}, b...)
		n /= 10
	}
	return string(b)
}

// Bounds is a box: the least and the greatest x and y.
type Bounds struct {
	X1, Y1, X2, Y2 float64
}

// Empty returns bounds that hold nothing, which any point grows.
func Empty() Bounds {
	return Bounds{math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)}
}

// IsEmpty reports whether the bounds hold nothing.
func (b Bounds) IsEmpty() bool {
	return b.X1 > b.X2 || b.Y1 > b.Y2
}

// add grows the bounds to hold a point.
func (b *Bounds) add(x, y float64) {
	if math.IsNaN(x) || math.IsNaN(y) || math.IsInf(x, 0) || math.IsInf(y, 0) {
		return
	}
	b.X1, b.X2 = math.Min(b.X1, x), math.Max(b.X2, x)
	b.Y1, b.Y2 = math.Min(b.Y1, y), math.Max(b.Y2, y)
}

// union grows the bounds to hold others.
func (b *Bounds) union(o Bounds) {
	if o.IsEmpty() {
		return
	}
	b.add(o.X1, o.Y1)
	b.add(o.X2, o.Y2)
}

// MarkBounds returns the bounds of the items of a mark, in the coordinates
// of the group that holds it.
func (s Style) MarkBounds(m *scene.Mark) Bounds {
	b := Empty()
	for i := range m.Items {
		b.union(s.itemBounds(m.Type, &m.Items[i]))
	}
	return b
}

// ItemBounds returns the bounds of an item of a kind of mark, in the
// coordinates of the group that holds it.
func (s Style) ItemBounds(typ string, it *scene.Item) Bounds {
	return s.itemBounds(typ, it)
}

// TextSize returns the width and the height of the text of an item, as the
// writer draws it.
func (s Style) TextSize(it *scene.Item) (float64, float64) {
	t := *it
	t.X, t.Y, t.Dx, t.Dy, t.Angle, t.Align, t.Baseline = 0, 0, 0, 0, 0, "left", "top"
	b := s.textBounds(&t)
	if b.IsEmpty() {
		return 0, 0
	}
	return b.X2 - b.X1, b.Y2 - b.Y1
}

// font returns the font of a label at a size and a weight, in the family
// of the style, or else in IBM Plex Sans.
func (s Style) font(size float64, weight int) text.Font {
	return text.Font{Family: cmp.Or(s.Font, text.Family), Size: size, Weight: weight}
}

// width measures a label.
func (s Style) width(size float64, weight int, str string) float64 {
	f := s.font(size, weight)
	if s.Markup {
		plain, runs := shape.ReadMarkup(str)
		if runs != nil && s.Measure != nil {
			line := [][]scene.Run{runs}
			return shape.RunsWidth(runs, f, shape.HasBold(line), s.Measure)
		}
		str = plain
	}
	return s.measureIn(f, str)
}

// measureIn measures a string in a font. A text that names a family measures
// in it where the Measurer has the family, such as the fonts of
// zuzu.WithFonts (D62).
func (s Style) measureIn(f text.Font, str string) float64 {
	if s.Measure == nil {
		return float64(len([]rune(str))) * f.Size * 0.55
	}
	return s.Measure.Width(f, str)
}

// label returns a text item.
func (s Style) label(x, y float64, str string, size float64, weight int, color, align, baseline string) scene.Item {
	it := scene.Item{
		X: x, Y: y, Text: scene.Lines{str}, Font: s.Font, FontSize: size,
		Fill: scene.Paint{Color: color}, Align: align, Baseline: baseline,
	}
	if weight != 400 {
		it.FontWeight = scene.Weight(itoa(weight))
	}
	if s.Markup {
		shape.SetMarkup(&it)
	}
	return it
}

// itemBounds returns the bounds of an item.
func (s Style) itemBounds(typ string, it *scene.Item) Bounds {
	b := Empty()
	switch typ {
	case scene.Group:
		b.add(it.X, it.Y)
		b.add(it.X+it.Width, it.Y+it.Height)
		if it.Clip {
			// A group that clips draws nothing outside its box, as Vega
			// bounds it.
			return b
		}
		for i := range it.Items {
			if it.Items[i].Clip {
				continue
			}
			c := s.MarkBounds(&it.Items[i])
			if !c.IsEmpty() {
				b.add(it.X+c.X1, it.Y+c.Y1)
				b.add(it.X+c.X2, it.Y+c.Y2)
			}
		}
	case scene.Rect, scene.Image:
		b.add(it.X, it.Y)
		b.add(it.X+it.Width, it.Y+it.Height)
		if it.Width == 0 && it.X2 != 0 {
			b.add(it.X2, it.Y)
		}
		if it.Height == 0 && it.Y2 != 0 {
			b.add(it.X, it.Y2)
		}
	case scene.Rule:
		b.add(it.X, it.Y)
		b.add(it.X2, it.Y2)
	case scene.Line, scene.Trail, scene.Area:
		if it.Defined != nil && !*it.Defined {
			// A point that is not defined is not drawn, and Vega leaves
			// it out of the bounds.
			return b
		}
		b.add(it.X, it.Y)
		if typ == scene.Area {
			if it.Orient == "horizontal" {
				b.add(it.X2, it.Y)
			} else {
				b.add(it.X, it.Y2)
			}
		}
	case scene.Symbol:
		r := 4.0
		if it.Size != nil {
			r = math.Sqrt(math.Max(0, *it.Size)) / 2
		}
		if !shape.Named(it.Shape) {
			// A shape of a path is bounded by its path, as Vega bounds it.
			if d, ok := shape.Symbol(it.Shape, 4*r*r); ok {
				sin, cos := math.Sincos(it.Angle * math.Pi / 180)
				if shape.Parse(d, &pathSink{b: &b, x: it.X, y: it.Y, sin: sin, cos: cos}) == nil && !b.IsEmpty() {
					return b
				}
				b = Empty()
			}
		}
		b.add(it.X-r, it.Y-r)
		b.add(it.X+r, it.Y+r)
	case scene.Arc:
		arcBounds(&b, it)
	case scene.Text:
		b.union(s.textBounds(it))
	case scene.Path, scene.Shape:
		// The bounds of a path are those of its points, and not its
		// origin, as Vega bounds it.
		pathBounds(&b, it)
	}
	return b
}

// arcBounds adds the bounds of an arc: the ends of its inner and outer
// edges, and each point of the outer edge where it turns at the top, the
// right, the bottom or the left. An arc that is not a full circle covers
// only part of its circle, as Vega bounds it. Angle 0 points up, and the
// angles go clockwise.
func arcBounds(b *Bounds, it *scene.Item) {
	a0, a1 := it.StartAngle, it.EndAngle
	if a1 < a0 {
		a0, a1 = a1, a0
	}
	add := func(a float64) {
		sin, cos := math.Sincos(a)
		for _, r := range [2]float64{it.InnerRadius, it.OuterRadius} {
			b.add(it.X+r*sin, it.Y-r*cos)
		}
	}
	add(a0)
	add(a1)
	if a1-a0 >= 2*math.Pi {
		a1 = a0 + 2*math.Pi
	}
	for k := math.Ceil(a0 / (math.Pi / 2)); k*math.Pi/2 < a1; k++ {
		add(k * math.Pi / 2)
	}
}

// pathSink adds the points of a path to bounds, after the rotation and the
// move of its item. A curve adds points along it, not its control points,
// which lie outside the curve.
type pathSink struct {
	b              *Bounds
	x, y           float64
	sin, cos       float64
	curX, curY     float64
	startX, startY float64
}

// pathSteps is the count of points that a curve adds.
const pathSteps = 16

func (p *pathSink) MoveTo(x, y float64) {
	p.startX, p.startY = x, y
	p.add(x, y)
}

func (p *pathSink) LineTo(x, y float64) { p.add(x, y) }

func (p *pathSink) QuadTo(x1, y1, x, y float64) {
	x0, y0 := p.curX, p.curY
	for i := 1; i <= pathSteps; i++ {
		t := float64(i) / pathSteps
		u := 1 - t
		p.add(u*u*x0+2*u*t*x1+t*t*x, u*u*y0+2*u*t*y1+t*t*y)
	}
}

func (p *pathSink) CubicTo(x1, y1, x2, y2, x, y float64) {
	x0, y0 := p.curX, p.curY
	for i := 1; i <= pathSteps; i++ {
		t := float64(i) / pathSteps
		u := 1 - t
		a, b, c, d := u*u*u, 3*u*u*t, 3*u*t*t, t*t*t
		p.add(a*x0+b*x1+c*x2+d*x, a*y0+b*y1+c*y2+d*y)
	}
}

func (p *pathSink) Close() { p.curX, p.curY = p.startX, p.startY }

// add adds a point of the path, and makes it the current point.
func (p *pathSink) add(x, y float64) {
	p.curX, p.curY = x, y
	p.b.add(p.x+x*p.cos-y*p.sin, p.y+x*p.sin+y*p.cos)
}

// pathBounds adds the bounds of the path of an item. Path data that does not
// read adds the segments before the error, as SVG draws them.
func pathBounds(b *Bounds, it *scene.Item) {
	sin, cos := math.Sincos(it.Angle * math.Pi / 180)
	_ = shape.Parse(it.Path, &pathSink{b: b, x: it.X, y: it.Y, sin: sin, cos: cos})
}

// textBounds returns the bounds of a text item, from the estimate of its
// width, its align, its baseline, its angle and its radius.
func (s Style) textBounds(it *scene.Item) Bounds {
	size := it.FontSize
	if size == 0 {
		size = LabelSize
	}
	w := 0.0
	f := text.Font{Family: cmp.Or(it.Font, text.Family), Size: size, Weight: text.Weight(string(it.FontWeight))}
	if it.Runs != nil && s.Measure != nil {
		bold := shape.HasBold(it.Runs)
		for _, l := range it.Runs {
			w = math.Max(w, shape.RunsWidth(l, f, bold, s.Measure))
		}
	} else {
		for _, l := range it.Text {
			w = math.Max(w, s.measureIn(f, l))
		}
	}
	if it.Limit > 0 {
		// A line longer than its limit is cut to it.
		w = math.Min(w, it.Limit)
	}
	// The lines are one line height apart, as the writers draw them, so
	// the text is one size high and one line height more for each line
	// after the first.
	lh := it.LineHeight
	if lh == 0 {
		lh = size
	}
	extra := lh * float64(max(0, len(it.Text)-1))
	h := size + extra
	x0 := 0.0
	switch it.Align {
	case "center":
		x0 = -w / 2
	case "right":
		x0 = -w
	}
	// The first line sits on the baseline, and the other lines below it,
	// as the writers draw them.
	y0 := -size * 0.8
	switch it.Baseline {
	case "top":
		y0 = 0
	case "line-top":
		y0 = (lh - size) / 2
	case "middle":
		y0 = -size / 2
	case "bottom":
		y0 = -size
	case "line-bottom":
		y0 = -size - (lh-size)/2
	}
	x0 += it.Dx
	y0 += it.Dy
	corners := [][2]float64{{x0, y0}, {x0 + w, y0}, {x0, y0 + h}, {x0 + w, y0 + h}}
	a := it.Angle * math.Pi / 180
	sin, cos := math.Sin(a), math.Cos(a)
	// A radius moves the text from its x and y, at the angle theta.
	x, y := it.X+it.Radius*math.Sin(it.Theta), it.Y-it.Radius*math.Cos(it.Theta)
	b := Empty()
	for _, c := range corners {
		b.add(x+c[0]*cos-c[1]*sin, y+c[0]*sin+c[1]*cos)
	}
	return b
}
