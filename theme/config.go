package theme

// The keys of the config of a spec that ask for a look (D32): a mode,
// light or dark, and a scheme by its name, such as mermaid-forest. A
// Mermaid diagram fills them from its theme. A mode or a scheme that the
// caller of a render gives wins over them. ConfigBackground is a color of
// CSS that fills the page and is the background of the theme, such as the
// bgcolor of a graph of DOT (D37). The mode follows its lightness, over the
// mode of the caller and of ConfigMode. A background that the caller gives
// wins over it.
//
// ConfigLook names a Look, such as excalidraw, and ConfigLookSeed is the
// seed of a look drawn by hand, a whole number (D35 part 12, D40). A
// Mermaid diagram fills them from its look and its handDrawnSeed. A look
// that the caller gives wins over ConfigLook.
const (
	ConfigMode       = "zuzu.mode"
	ConfigScheme     = "zuzu.scheme"
	ConfigBackground = "zuzu.background"
	ConfigLook       = "zuzu.look"
	ConfigLookSeed   = "zuzu.lookSeed"
)

// The styles that the compiler of Vega-Lite names for the color of a mark
// that a spec does not set (D6, D14). The config of a theme gives them the
// first color of the categories, or the text color.
const (
	// StyleFill is the style of a mark whose fill is the color of the mark.
	StyleFill = "zuzu.fill"
	// StyleStroke is the style of a mark whose stroke is the color of the
	// mark.
	StyleStroke = "zuzu.stroke"
	// StyleText is the style of a text whose fill is the text color.
	StyleText = "zuzu.text"
	// StyleBar is the prefix of the style of a bar, which its orient,
	// vertical or horizontal, ends.
	StyleBar = "zuzu.bar."
	// StylePoint is the style of a point, which gives it a ring in the
	// background color.
	StylePoint = "zuzu.point"
	// CornerRadiusEnd is the property of a style of a bar that rounds the
	// end of the bar away from zero, and only the last bar of a stack. It
	// is a rule of the look of zuzu that Vega has no config for, and 0
	// turns it off (D14).
	CornerRadiusEnd = "zuzu.cornerRadiusEnd"
	// LargestFirst is the property of the config of a symbol that draws the
	// largest first, when the symbols have sizes, so that the small ones
	// stay on top.
	LargestFirst = "zuzu.largestFirst"
	// LabelTurn is the property of an axis that the compiler of Vega-Lite
	// gives a discrete x axis in place of the labelAngle of 270 that
	// vega-lite.js gives it. The labels draw flat when each fits the step
	// of its band, and turn by its angle when one does not (D58 part 4). A
	// labelAngle of the axis or of its config wins over it.
	LabelTurn = "zuzu.labelTurn"
	// ZeroLabel is the property of an axis, of the config of the axes and of
	// the config of a spec that gives an axis of numbers that crosses zero a
	// label at zero, true or false (D66). It wins over the option of the
	// caller.
	ZeroLabel = "zuzu.zeroLabel"
	// Markup is the key of the config of a spec that makes each text of the
	// chart text with markup, true or false. The tags b, i, u, s, sub and
	// sup then style the parts of the text (D67).
	Markup = "zuzu.markup"
	// EndLabel is the property of the config of a line that names its
	// series at its last point, with a dot.
	EndLabel = "zuzu.endLabel"
	// MarkHigh is the property of a style of an area that marks its highest
	// point with its value.
	MarkHigh = "zuzu.markHigh"
	// Reference is the property of a style of a rule that dashes it and
	// names its value where it starts.
	Reference = "zuzu.reference"
	// StyleReference is the style of a rule of Vega-Lite across the whole
	// plot, a reference line.
	StyleReference = "zuzu.reference"
	// StyleOwn is the prefix of a style that says that the spec gives a
	// property to a part of a box plot, an error bar or an error band,
	// such as zuzu.own.color for "median": {"color": "red"}. The look of
	// zuzu keeps that property (docs/STYLE.md).
	StyleOwn = "zuzu.own."
	// Hierarchy is the property of the config of a rect, a symbol and an
	// arc that draws the nodes of a hierarchy: a group as a tint of its
	// color, with its name.
	Hierarchy = "zuzu.hierarchy"
	// TextOnColor is the property of a style of a text that gives each
	// item the color of Theme.TextOn for the fill under it, when the spec
	// gives the text no fill of its own (D59).
	TextOnColor = "zuzu.textOnColor"
	// Total is the property of the config of an arc that writes the total
	// of a donut in its center.
	Total = "zuzu.total"
	// Sankey is the property of the config of a path and a rect that draws
	// the links of a sankey at 0.32 opacity and its nodes with round
	// corners.
	Sankey = "zuzu.sankey"
	// StyleNode and the styles after it are the styles of the marks of a
	// diagram of DOT or Mermaid (D31): a node, a solid node, which fills
	// with the color of its outline (D55), a node in the neutral color
	// muted, such as an external element of a C4 diagram (D32),
	// its label, an edge, its arrowheads, filled and open, its label and the
	// box under the label, a cluster and its title, an icon of one
	// color, filled and stroked, a guide line, such as a lifeline of a
	// sequence diagram, and a band behind a group of rows, such as a
	// section of a gantt.
	StyleNode      = "zuzu.node"
	StyleNodeSolid = "zuzu.node.solid"
	StyleNodeMuted = "zuzu.node.muted"
	StyleNote      = "zuzu.note"
	// RangeTint is the named range of the solid tints of the categorical
	// colors (D55).
	RangeTint         = "zuzu.tint"
	StyleNodeLabel    = "zuzu.nodeLabel"
	StyleEdge         = "zuzu.edge"
	StyleArrow        = "zuzu.arrow"
	StyleArrowOpen    = "zuzu.arrow.open"
	StyleEdgeLabel    = "zuzu.edgeLabel"
	StyleEdgeLabelBox = "zuzu.edgeLabelBox"
	StyleCluster      = "zuzu.cluster"
	StyleClusterTitle = "zuzu.clusterTitle"
	StyleIcon         = "zuzu.icon"
	StyleIconStroke   = "zuzu.icon.stroke"
	StyleGuide        = "zuzu.guide"
	StyleBand         = "zuzu.band"
	// StyleDiagram is the style of the panel under a whole diagram that a
	// node holds, in the color of the background (D68).
	StyleDiagram = "zuzu.diagram"
	// Diagram is the property of a group that draws a whole diagram inside
	// it, by its key in the map ConfigDiagrams of the config, which holds
	// the spec of each (D68).
	Diagram        = "zuzu.diagram"
	ConfigDiagrams = "zuzu.diagrams"
	// StyleTextOnColor is the style of a text that sits on a colored fill,
	// such as the name of a leaf of a treemap. Its property TextOnColor
	// gives it the text of the light mode or the text of the dark mode,
	// whichever reads better on the fill, with no box behind it (D59).
	StyleTextOnColor = "zuzu.textOnColor"
	// StyleHalo gives a text a halo: a stroke of 3 in the color of the
	// background, which draws under the fill. A label that sits on a busy
	// mark takes it after the style of its fill.
	StyleHalo = "zuzu.halo"
	// StackGap is the property of a style of a bar that opens a gap of that
	// width between the bars of a stack.
	StackGap = "zuzu.stackGap"
	// StyleArea is the style of an area that stacks on no other, which
	// draws its color as a gradient with a line on top.
	StyleArea = "zuzu.area"
	// StyleAreaStacked is the style of the layer of a stacked area.
	StyleAreaStacked = "zuzu.area.stacked"
	// StyleAreaRanged is the style of an area with an end of its own, y2
	// or x2, such as a band, which draws as a flat tint of its color with
	// no line along its top (D48 part 3).
	StyleAreaRanged = "zuzu.area.ranged"
	// StyleCurve is the style of a line or an area along x, which draws as
	// a monotone curve.
	StyleCurve = "zuzu.curve"
	// Gradient is the property of a style of an area that fills it from an
	// opacity at its line to an opacity at its base.
	Gradient = "zuzu.gradient"
	// TopLine is the property of a style of an area that draws a line of
	// that width along its top.
	TopLine = "zuzu.topLine"
	// Tint is the property of a style of an area that fills it with its
	// color at that opacity, when the spec sets no opacity of its own.
	Tint = "zuzu.tint"
)

// RangedTint is the opacity of the tint of an area with an end of its own,
// as docs/STYLE.md says (D48 part 3). It is the opacity of the top of the
// gradient of an area from zero.
const RangedTint = 0.32

// Config returns the theme as a Vega config (D14): the defaults of each
// kind of mark, in the colors of the theme and with the rules of the marks
// of docs/STYLE.md, and the styles that the compiler of Vega-Lite names. The
// config of a spec goes over it, and the encoding of a mark goes over both.
// Each call returns a new value, which the caller owns.
func (t Theme) Config() map[string]any {
	c := t.Category[0]
	tints := make([]any, len(t.Category))
	for i, x := range t.Category {
		tints[i] = t.Tint(x)
	}
	return map[string]any{
		// RangeTint is the solid tint of each categorical color, which a
		// node and a panel of a color take (D55).
		"range": map[string]any{RangeTint: tints},
		"arc":   map[string]any{"fill": c, "padAngle": 0.01, "cornerRadius": 4, Hierarchy: true, Total: true},
		"area":  map[string]any{"fill": c},
		"line": map[string]any{
			"stroke": c, "strokeWidth": 2.0, "strokeCap": "round", "strokeJoin": "round", EndLabel: true,
		},
		"path":  map[string]any{"stroke": c, Sankey: true},
		"rect":  map[string]any{"fill": c, Hierarchy: true, Sankey: true},
		"rule":  map[string]any{"stroke": t.Text},
		"shape": map[string]any{"stroke": c},
		// A point has a ring of 1 in the background color.
		"symbol": map[string]any{"fill": c, "size": 64.0, "stroke": t.Background, "strokeWidth": 1.0, LargestFirst: true, Hierarchy: true},
		"text":   map[string]any{"fill": t.Text},
		"trail":  map[string]any{"fill": c, "size": 2.0},
		"style": map[string]any{
			StyleFill:               map[string]any{"fill": c},
			StyleStroke:             map[string]any{"stroke": c},
			StyleText:               map[string]any{"fill": t.Text},
			StylePoint:              map[string]any{"stroke": t.Background, "strokeWidth": 1.0},
			StyleBar + "vertical":   map[string]any{CornerRadiusEnd: 3.0, StackGap: 1.5},
			StyleBar + "horizontal": map[string]any{CornerRadiusEnd: 3.0, StackGap: 1.5},
			StyleArea:               map[string]any{Gradient: []any{RangedTint, 0.02}, TopLine: 2.0, MarkHigh: true},
			StyleAreaRanged:         map[string]any{Tint: RangedTint},
			StyleReference:          map[string]any{Reference: true},
			// The layers of a stacked area are full colors, with a line of
			// the background between them.
			StyleAreaStacked: map[string]any{"fillOpacity": 0.88, "stroke": t.Background, "strokeWidth": 1.0},
			StyleCurve:       map[string]any{"interpolate": "monotone"},
			// A node is a tint of its color with an outline of 1.25, and an
			// edge a line of EdgeWidth in the color of an edge (D31, D32).
			StyleNode:      map[string]any{"fill": t.Tint(c), "stroke": c, "strokeWidth": NodeOutline},
			StyleNodeMuted: map[string]any{"fill": t.Tint(t.Muted), "stroke": t.Muted, "strokeWidth": NodeOutline},
			// A solid node, such as the start of a state diagram, fills
			// with the color of its outline (D55).
			StyleNodeSolid: map[string]any{"fill": c},
			// A note takes the yellow of the scheme, as a note on paper.
			StyleNote:         map[string]any{"fill": t.Tint(t.Note), "stroke": t.Note},
			StyleNodeLabel:    map[string]any{"fill": t.Text, "fontSize": 11.0},
			StyleEdge:         map[string]any{"stroke": t.Edge, "strokeWidth": EdgeWidth, "strokeCap": "round", "strokeJoin": "round"},
			StyleArrow:        map[string]any{"fill": t.Edge, "stroke": t.Edge, "strokeWidth": 1.0, "strokeJoin": "round"},
			StyleArrowOpen:    map[string]any{"fill": t.Background, "stroke": t.Edge, "strokeWidth": EdgeWidth, "strokeJoin": "round"},
			StyleEdgeLabel:    map[string]any{"fill": t.Muted, "fontSize": 11.0},
			StyleEdgeLabelBox: map[string]any{"fill": t.Background, "fillOpacity": 0.9, "cornerRadius": 3.0},
			StyleCluster:      map[string]any{"fill": t.Panel, "stroke": t.Axis, "strokeWidth": 1.0, "cornerRadius": 6.0},
			StyleClusterTitle: map[string]any{"fill": t.Muted, "fontSize": 11.0, "fontWeight": "600"},
			StyleIcon:         map[string]any{"fill": c},
			StyleIconStroke:   map[string]any{"stroke": c, "strokeCap": "round", "strokeJoin": "round"},
			StyleGuide:        map[string]any{"stroke": t.Axis, "strokeWidth": 1.25, "strokeCap": "round", "strokeJoin": "round"},
			StyleDiagram:      map[string]any{"fill": t.Background, "cornerRadius": 4.0},
			StyleBand:         map[string]any{"fill": t.Text, "fillOpacity": BandOpacity},
			StyleHalo:         map[string]any{"stroke": t.Background, "strokeWidth": 3.0, "strokeJoin": "round"},
			// A text on a colored fill takes the text of the light or
			// the dark mode by its contrast with the fill, and the text
			// of the theme when no fill is under it (D59).
			StyleTextOnColor: map[string]any{"fill": t.Text, TextOnColor: true},
		},
	}
}
