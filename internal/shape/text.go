package shape

import (
	"cmp"
	"math"
	"strings"

	"github.com/xo/zuzu/scene"
	"github.com/xo/zuzu/text"
)

// DefaultFont is the font family of a text item that names none. zuzu
// bundles IBM Plex Sans (D16).
const DefaultFont = "'IBM Plex Sans', sans-serif"

// The baselines of Vega that the writers read.
const (
	baselineTop    = "top"
	baselineMiddle = "middle"
	baselineBottom = "bottom"
)

// baselines are the offsets of the baselines of Vega, as fractions of the
// size of the font, from the alphabetic baseline that SVG draws on.
var baselines = map[string]float64{
	baselineTop:    0.79,
	baselineMiddle: 0.3,
	baselineBottom: -0.21,
}

// Text is the layout of a text item: where its first line starts, on its
// baseline, before the angle of the item, and the lines that it draws, one
// line height apart.
type Text struct {
	X, Y       float64
	Angle      float64
	Size       float64
	LineHeight float64
	// Anchor is the text-anchor of SVG: start, middle or end.
	Anchor string
	Lines  []string
	// Pieces holds the pieces of each line of a text with runs, and is empty
	// for a text in one style.
	Pieces [][]Piece
}

// TextOf lays out a text item: its size, 11 by default, its place from its
// radius and its angle theta, its offsets and its baseline, and its lines,
// each cut to its limit with its ellipsis, as Vega cuts them. A text whose
// direction is rtl loses its start rather than its end. m measures a line
// for the limit.
func TextOf(it *scene.Item, m text.Measurer) Text {
	size := it.FontSize
	if size == 0 {
		size = 11
	}
	x, y := it.X, it.Y
	if it.Radius != 0 {
		x += it.Radius * math.Sin(it.Theta)
		y -= it.Radius * math.Cos(it.Theta)
	}
	lh := it.LineHeight
	if lh == 0 {
		lh = size
	}
	// The dx, the dy and the shift of the baseline move the text in its
	// own frame, after the turn of its angle, as in Vega. So a turned
	// label with the baseline middle centers on its point.
	ox := it.Dx
	// The first line sits on the baseline, and each other line one line
	// height below the one before it, for each baseline, as in Vega.
	oy := it.Dy + baselineOffset(it.Baseline, size, lh)
	if it.Angle != 0 {
		sin, cos := math.Sincos(it.Angle * math.Pi / 180)
		ox, oy = ox*cos-oy*sin, ox*sin+oy*cos
	}
	x += ox
	y += oy
	anchor := "start"
	switch it.Align {
	case "center":
		anchor = "middle"
	case "right":
		anchor = "end"
	}
	f := itemFont(it)
	lines, runs := limit(it, f, m)
	t := Text{X: x, Y: y, Angle: it.Angle, Size: size, LineHeight: lh, Anchor: anchor, Lines: lines}
	if runs != nil {
		bold := HasBold(it.Runs)
		t.Pieces = make([][]Piece, len(runs))
		for i, l := range runs {
			t.Pieces[i] = LayRuns(l, f, bold, m)
		}
	}
	return t
}

// limit cuts each line of a text item to its limit, in pixels, in the font
// of the item. It returns the lines, and their runs when the item has runs.
func limit(it *scene.Item, f text.Font, m text.Measurer) ([]string, [][]scene.Run) {
	if it.Limit <= 0 {
		return it.Text, it.Runs
	}
	if it.Runs != nil {
		bold, ellipsis := HasBold(it.Runs), cmp.Or(it.Ellipsis, text.Ellipsis)
		lines, runs := make([]string, len(it.Runs)), make([][]scene.Run, len(it.Runs))
		for i, l := range it.Runs {
			runs[i] = cutRuns(l, f, bold, it.Dir == "rtl", it.Limit, ellipsis, m)
			for _, r := range runs[i] {
				lines[i] += r.Text
			}
		}
		return lines, runs
	}
	out := make([]string, len(it.Text))
	for i, line := range it.Text {
		if it.Dir == "rtl" {
			out[i] = reverse(text.Truncate(m, f, reverse(line), it.Limit))
		} else {
			out[i] = text.Truncate(m, f, line, it.Limit)
		}
		if it.Ellipsis != "" && it.Ellipsis != text.Ellipsis {
			if s, ok := strings.CutSuffix(out[i], text.Ellipsis); ok && out[i] != line {
				out[i] = s + it.Ellipsis
			}
		}
	}
	return out, nil
}

// reverse reverses the runes of a string.
func reverse(s string) string {
	r := []rune(s)
	for i, j := 0, len(r)-1; i < j; i, j = i+1, j-1 {
		r[i], r[j] = r[j], r[i]
	}
	return string(r)
}

// baselineOffset returns the offset of a baseline of Vega from the
// alphabetic baseline, for a size of the font and a line height. The
// baselines line-top and line-bottom are the top and the bottom of a box
// one line height high, with the text at its middle.
func baselineOffset(baseline string, size, lh float64) float64 {
	switch baseline {
	case "line-top":
		return baselines[baselineTop]*size + (lh-size)/2
	case "line-bottom":
		return baselines[baselineBottom]*size - (lh-size)/2
	}
	return baselines[baseline] * size
}

// Collapse collapses the white space of a line as SVG collapses the text of
// an element: each tab and each new line becomes a space, a run of spaces
// becomes one, and the line loses its spaces at the start and at the end.
func Collapse(s string) string {
	return strings.Join(strings.FieldsFunc(s, func(r rune) bool {
		return r == ' ' || r == '\t' || r == '\n' || r == '\r'
	}), " ")
}
