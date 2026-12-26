// Package scene holds the scene graph of zuzu: the shapes of a chart with their
// final positions, sizes and colors (D8).
//
// The runtime produces a scene graph and every renderer reads it, and nothing
// else. A Mark and an Item have the shape of the scene graph of Vega, which
// vega.js writes as JSON with sceneToJSON, so that the marks and the data of a
// chart can be compared with vega.js (D17). A Scene adds the size and the
// background of the canvas, which Vega keeps on the view, and the scale of
// its root (D63).
package scene

import (
	"bytes"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"io"
	"math"
	"slices"
	"strings"
)

// Scene is a scene graph and the canvas that it draws on.
type Scene struct {
	Width      float64 `json:"width"`
	Height     float64 `json:"height"`
	Background Paint   `json:"background,omitzero"`
	Root       Mark    `json:"root"`
	// Scale is the ratio of the pixels of the canvas to the units of the
	// root, or 0 for 1. A diagram that WithSize fits to a size draws its
	// root at a scale (D63). Width and Height are in the pixels of the
	// canvas.
	Scale float64 `json:"scale,omitzero"`
	// Credits are the attributions that the licenses of the icons of the
	// scene ask for, which the SVG writer writes in its metadata (D31).
	Credits []string `json:"credits,omitzero"`
}

// RootScale returns the scale at which the root draws: Scale, or 1 when
// Scale is not more than zero or not finite.
func (s *Scene) RootScale() float64 {
	if s.Scale > 0 && !math.IsInf(s.Scale, 0) {
		return s.Scale
	}
	return 1
}

// Mark is a mark of the scene graph: a kind of shape and its items. A group
// mark holds the marks of each of its items.
type Mark struct {
	Type string `json:"marktype"`
	Role string `json:"role,omitzero"`
	Name string `json:"name,omitzero"`
	Clip bool   `json:"clip,omitzero"`
	// ClipPath is the path data, in the frame of the group, that a mark
	// that clips clips to, in place of the box of its group, such as the
	// outline of the sphere of a projection. It is empty for the box.
	ClipPath string `json:"clipPath,omitzero"`
	ZIndex   int    `json:"zindex,omitzero"`
	Items    []Item `json:"items"`

	// Extra holds the properties that zuzu does not use, such as
	// interactive, so that a scene graph of vega.js reads without loss.
	Extra map[string]jsontext.Value `json:",embed"`
}

// RoleMath is the role of a mark of type path that draws the formulas of
// the math of KaTeX in a label of Mermaid (D36). Each item holds the
// outline of a formula, or of a part of it in one color, and its TeX in
// its field Text, which a path does not draw.
const RoleMath = "math"

// RoleEdge is the role of a mark that draws the lines or the arrowheads of
// the edges of a graph, and RoleCluster the role of a mark that draws the
// boxes of its clusters. The look like Excalidraw draws them as Mermaid
// 12.3 draws them for look: handDrawn (D40, docs/STYLE.md). RoleSolid is
// the role of a mark that draws the solid nodes of a graph, such as the
// start of a state diagram, which the look fills solid and not with a
// hachure (D55).
const (
	RoleEdge    = "zuzu-edge"
	RoleCluster = "zuzu-cluster"
	RoleSolid   = "zuzu-solid"
)

// The types of mark, as Vega names them.
const (
	Arc    = "arc"
	Area   = "area"
	Group  = "group"
	Image  = "image"
	Line   = "line"
	Path   = "path"
	Rect   = "rect"
	Rule   = "rule"
	Shape  = "shape"
	Symbol = "symbol"
	Text   = "text"
	Trail  = "trail"
)

// Item is one item of a mark: one shape, or for a line or an area, one point
// of the shape. The fields that a kind of mark does not use are zero. A field
// that Vega gives a default other than zero is a pointer, so that an absent
// field differs from a zero.
type Item struct {
	// Position and size.
	X      float64 `json:"x,omitzero"`
	Y      float64 `json:"y,omitzero"`
	X2     float64 `json:"x2,omitzero"`
	Y2     float64 `json:"y2,omitzero"`
	Width  float64 `json:"width,omitzero"`
	Height float64 `json:"height,omitzero"`

	// Paint.
	Fill          Paint     `json:"fill,omitzero"`
	Stroke        Paint     `json:"stroke,omitzero"`
	Opacity       *float64  `json:"opacity,omitzero"`
	FillOpacity   *float64  `json:"fillOpacity,omitzero"`
	StrokeOpacity *float64  `json:"strokeOpacity,omitzero"`
	StrokeWidth   *float64  `json:"strokeWidth,omitzero"`
	StrokeDash    []float64 `json:"strokeDash,omitzero"`
	StrokeCap     string    `json:"strokeCap,omitzero"`
	StrokeJoin    string    `json:"strokeJoin,omitzero"`

	// Corners of a rect or a group, and of an arc.
	CornerRadius            float64 `json:"cornerRadius,omitzero"`
	CornerRadiusTopLeft     float64 `json:"cornerRadiusTopLeft,omitzero"`
	CornerRadiusTopRight    float64 `json:"cornerRadiusTopRight,omitzero"`
	CornerRadiusBottomLeft  float64 `json:"cornerRadiusBottomLeft,omitzero"`
	CornerRadiusBottomRight float64 `json:"cornerRadiusBottomRight,omitzero"`

	// An arc.
	StartAngle  float64 `json:"startAngle,omitzero"`
	EndAngle    float64 `json:"endAngle,omitzero"`
	InnerRadius float64 `json:"innerRadius,omitzero"`
	OuterRadius float64 `json:"outerRadius,omitzero"`
	PadAngle    float64 `json:"padAngle,omitzero"`

	// A symbol.
	Shape string   `json:"shape,omitzero"`
	Size  *float64 `json:"size,omitzero"`
	Angle float64  `json:"angle,omitzero"`

	// A path, in the syntax of the d attribute of SVG.
	Path string `json:"path,omitzero"`

	// A line or an area. Vega reads these from the first item.
	Interpolate string  `json:"interpolate,omitzero"`
	Tension     float64 `json:"tension,omitzero"`
	Orient      string  `json:"orient,omitzero"`
	Defined     *bool   `json:"defined,omitzero"`

	// Text.
	Text Lines `json:"text,omitzero"`
	// Runs holds the lines of Text as runs in more than one style, or
	// nothing for a text in one style (D67). Text stays the plain text.
	Runs       [][]Run `json:"zuzu.runs,omitzero"` //nolint:tagliatelle // A name that Vega does not have starts with zuzu. (D6).
	Font       string  `json:"font,omitzero"`
	FontSize   float64 `json:"fontSize,omitzero"`
	FontWeight Weight  `json:"fontWeight,omitzero"`
	FontStyle  string  `json:"fontStyle,omitzero"`
	Align      string  `json:"align,omitzero"`
	Baseline   string  `json:"baseline,omitzero"`
	Dx         float64 `json:"dx,omitzero"`
	Dy         float64 `json:"dy,omitzero"`
	Radius     float64 `json:"radius,omitzero"`
	Theta      float64 `json:"theta,omitzero"`
	LineHeight float64 `json:"lineHeight,omitzero"`
	Limit      float64 `json:"limit,omitzero"`
	Ellipsis   string  `json:"ellipsis,omitzero"`
	Dir        string  `json:"dir,omitzero"`

	// An image: its URL, whether it keeps the ratio of its width to its
	// height, which Vega does by default, and whether it smooths its pixels
	// when it grows, which Vega also does by default.
	URL    string `json:"url,omitzero"`
	Aspect *bool  `json:"aspect,omitzero"`
	Smooth *bool  `json:"smooth,omitzero"`

	// A group: whether it clips its marks, whether it draws its stroke over
	// its marks, and its marks. A group that clips clips to its shape, with
	// its corners.
	Clip             bool   `json:"clip,omitzero"`
	StrokeForeground bool   `json:"strokeForeground,omitzero"`
	Items            []Mark `json:"items,omitzero"`

	// Href is the link of the item, a URL that a click opens, as the
	// encoding href of Vega gives it. A renderer writes it only when
	// LinkAllowed reports true for it.
	Href string `json:"href,omitzero"`
	// Tooltip is the text that shows when the pointer is over the item, as
	// the encoding tooltip of Vega gives it.
	Tooltip Tooltip `json:"tooltip,omitzero"`

	// Datum is the row of data that the item draws, which the runtime keeps
	// for the comparison with vega.js (D17). It is not written to JSON.
	Datum any `json:"-"`

	// Extra holds the properties that zuzu does not use, such as the datum,
	// so that a scene graph of vega.js reads without loss.
	Extra map[string]jsontext.Value `json:",embed"`
}

// Decode reads a scene from JSON.
func Decode(r io.Reader) (*Scene, error) {
	var s Scene
	if err := json.UnmarshalRead(r, &s); err != nil {
		return nil, fmt.Errorf("decoding scene: %w", err)
	}
	return &s, nil
}

// Encode writes a scene as JSON. The same scene gives the same bytes each
// time.
func Encode(w io.Writer, s *Scene) error {
	if err := json.MarshalWrite(w, s, json.Deterministic(true)); err != nil {
		return fmt.Errorf("encoding scene: %w", err)
	}
	return nil
}

// Run is a part of a line of a text item in one style: bold, italic, with a
// line under it or through it, or below or above the line (D67).
type Run struct {
	Text      string `json:"text"`
	Bold      bool   `json:"bold,omitzero"`
	Italic    bool   `json:"italic,omitzero"`
	Underline bool   `json:"underline,omitzero"`
	Strike    bool   `json:"strike,omitzero"`
	Sub       bool   `json:"sub,omitzero"`
	Sup       bool   `json:"sup,omitzero"`
}

// Lines is the text of a text item: one line, or several lines, which Vega
// writes as an array.
type Lines []string

// UnmarshalJSONFrom reads a string, an array of strings, or a number or a
// boolean, which Vega writes as its text.
func (l *Lines) UnmarshalJSONFrom(dec *jsontext.Decoder) error {
	switch dec.PeekKind() {
	case '[':
		var lines []string
		if err := json.UnmarshalDecode(dec, &lines); err != nil {
			return err
		}
		*l = lines
	case '"':
		var s string
		if err := json.UnmarshalDecode(dec, &s); err != nil {
			return err
		}
		*l = Lines{s}
	default:
		v, err := dec.ReadValue()
		if err != nil {
			return err
		}
		*l = Lines{string(v)}
	}
	return nil
}

// MarshalJSONTo writes one line as a string and several as an array.
func (l Lines) MarshalJSONTo(enc *jsontext.Encoder) error {
	if len(l) == 1 {
		return json.MarshalEncode(enc, l[0])
	}
	return json.MarshalEncode(enc, []string(l))
}

// Tooltip is the text of a tooltip. vega.js writes a tooltip as any value,
// such as an object, and a value that is not a string reads as its JSON.
type Tooltip string

// UnmarshalJSONFrom reads a string, or any other value as its JSON.
func (t *Tooltip) UnmarshalJSONFrom(dec *jsontext.Decoder) error {
	v, err := dec.ReadValue()
	if err != nil {
		return err
	}
	if v.Kind() == '"' {
		var s string
		if err := json.Unmarshal(v, &s); err != nil {
			return err
		}
		*t = Tooltip(s)
		return nil
	}
	if v.Kind() == 'n' {
		*t = ""
		return nil
	}
	if err := v.Compact(); err != nil {
		return err
	}
	*t = Tooltip(v)
	return nil
}

// linkSchemes are the schemes of a link that LinkAllowed accepts.
var linkSchemes = []string{"http", "https", "mailto", "ftp", "tel"}

// LinkAllowed reports whether a renderer can write a link. A link with no
// scheme, such as page.html, /a/b or #part, is allowed, and so is a link
// with the scheme http, https, mailto, ftp or tel. Any other scheme, such
// as javascript or data, can run a script or hide a page, so it is not
// allowed. The check reads the link as a browser does: it ignores the
// spaces and the control characters in it and the case of the scheme.
func LinkAllowed(href string) bool {
	var b strings.Builder
	for _, r := range href {
		if r > ' ' && r != 0x7f {
			b.WriteRune(r)
		}
	}
	s := b.String()
	if s == "" {
		return false
	}
	i := strings.IndexAny(s, ":/?#")
	if i < 0 || s[i] != ':' {
		// A relative link: no colon comes before the first /, ? or #.
		return true
	}
	return slices.Contains(linkSchemes, strings.ToLower(s[:i]))
}

// Weight is the weight of a font, such as bold or 600. Vega writes it as a
// string or a number.
type Weight string

// UnmarshalJSONFrom reads a string or a number.
func (w *Weight) UnmarshalJSONFrom(dec *jsontext.Decoder) error {
	v, err := dec.ReadValue()
	if err != nil {
		return err
	}
	*w = Weight(bytes.Trim(v, `"`))
	return nil
}

// MarshalJSONTo writes the weight as a string.
func (w Weight) MarshalJSONTo(enc *jsontext.Encoder) error {
	return json.MarshalEncode(enc, string(w))
}
