package mermaid

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/xo/zuzu/graph"
	"github.com/xo/zuzu/theme"
	"github.com/xo/zuzu/vega"
)

// dashed is the dash of a dashed line: a dashed relation of a class or
// an entity, and the border of a region of a state.
const dashed = "4,3"

// animatedDash is the dash of a link that Mermaid animates, with animate
// or animation, as mmdc 12.3.0 draws it: 9 pixels of line and 5 of gap.
// zuzu draws one still frame of it (D32). The dash of zuzu, 4,3, is half
// as long, so the link takes the dash of Mermaid.
const animatedDash = "9,5"

// lookSetting reports a setting of the top level of the config that every
// graph reads: the layout and the look, which a graph draws in its own
// way, the theme, which Look reads, htmlLabels and markdownAutoWrap, which
// change how a label wraps, and the settings that change nothing in an
// image. It returns false for any other setting.
func lookSetting(is *graph.Issues, kind, k string, v any) (bool, error) {
	if inert(kind, k) || hint(k, v) {
		return true, nil
	}
	switch k {
	case "layout":
		// A swimlane diagram, and a flowchart, can lay out in lanes.
		if v == "dagre" || v == "swimlane" && laneKind(kind) {
			return true, nil
		}
		return true, is.Add("config", "the layout %v", v)
	case "look":
		return true, nil
	case packKey:
		// Graph reads it.
		if _, ok := v.(bool); !ok {
			return true, is.Add("config", "the setting %s: %v", k, v)
		}
		return true, nil
	case "theme", "themeVariables", "themeCSS":
		if k == "theme" && knownTheme(v) {
			return true, nil
		}
		return true, is.Add("config", "the %s of Mermaid, drawn in the look of zuzu", k)
	case "fontFamily":
		// Graph gives each label the weight and the style that the name
		// gives, and zuzu draws the rest of the name in IBM Plex Sans
		// (D32).
		return true, nil
	case "htmlLabels", "markdownAutoWrap":
		// labelWrap reads them.
		if _, ok := v.(bool); !ok {
			return true, is.Add("config", "the setting %s: %v", k, v)
		}
		return true, nil
	}
	return false, nil
}

// themes are the themes of Mermaid 12.3.0. A theme with dark in its name
// selects the dark mode of zuzu, and each other theme selects the scheme
// of zuzu with its colors, named mermaid- and the name of the theme (D32).
var themes = []string{
	"default", "base", "neutral", "forest", "dark", "neo", "neo-dark",
	"redux", "redux-dark", "redux-color", "redux-dark-color",
}

// reduxSections are the sections of the config in which the default
// config of Mermaid 12.3.0 sets the theme redux-color. A diagram of such a
// kind with no theme in its source draws in that theme (D37).
var reduxSections = []string{
	"flowchart", "swimlane", "agentflow", "sequence", "class", "state", "er",
	"requirement", "usecase", "venn",
}

// colorThemes are the color themes of Mermaid 12.3.0. Only these themes
// give the elements of some kinds a color of a palette in turn, such as
// the actors and the use cases of a use case diagram with colorScheme
// rotate (D37).
var colorThemes = []string{"redux-color", "redux-dark-color"}

// sourceTheme returns the theme of Mermaid that the source of a diagram
// names, in the section of its kind or at the top of its config, or empty
// for none.
func sourceTheme(d *Diagram) string {
	if sec, ok := d.Config[themeSection(d.Kind)].(map[string]any); ok && knownTheme(sec["theme"]) {
		name, _ := sec["theme"].(string)
		return name
	}
	if name, _ := d.Config["theme"].(string); knownTheme(name) {
		return name
	}
	return ""
}

// themeName returns the theme of Mermaid in which a diagram draws, or
// empty for none. A theme in the section of the kind, such as venn.theme,
// wins over the theme at the top of the config, as in Mermaid 12.3 (D35
// part 10). A diagram whose source has no theme that Mermaid 12.3.0 has
// takes the theme that Mermaid sets in the section of its kind by
// default, redux-color in a few kinds (D37). It still draws in the scheme
// of zuzu (D55).
func themeName(d *Diagram) string {
	name, _ := d.Config["theme"].(string)
	section := themeSection(d.Kind)
	if sec, ok := d.Config[section].(map[string]any); ok && knownTheme(sec["theme"]) {
		name, _ = sec["theme"].(string)
	}
	if !knownTheme(name) && slices.Contains(reduxSections, section) {
		name = "redux-color"
	}
	if !knownTheme(name) {
		return ""
	}
	return name
}

// knownTheme reports whether a value of the setting theme names a theme
// of Mermaid 12.3.0. Any other value stays an issue.
func knownTheme(v any) bool {
	s, ok := v.(string)
	return ok && slices.Contains(themes, s)
}

// Look returns the keys of the Vega config that the theme and the look of
// a diagram ask for (D32, D40): zuzu.mode dark for a theme with dark in its
// name, and zuzu.scheme with the scheme of zuzu that has the colors of each
// other theme. The runtime takes each one where the caller of a render sets
// no mode or no scheme. A theme in the section of the kind, such as
// venn.theme, wins over the theme at the top of the config, as in Mermaid
// 12.3 (D35 part 10). A diagram whose source has no theme that Mermaid
// 12.3.0 has takes the theme that Mermaid sets in the section of its kind
// by default, redux-color in a few kinds (D37).
//
// The look handDrawn gives zuzu.look excalidraw, and handDrawnSeed gives
// zuzu.lookSeed, as LookConfig says.
func Look(d *Diagram) vega.Config {
	cfg := LookConfig(d)
	// A diagram whose source names no theme takes the scheme of zuzu,
	// though it counts as one in redux-color for the colors of its nodes
	// (D55).
	name := sourceTheme(d)
	if name == "" {
		return cfg
	}
	if cfg == nil {
		cfg = vega.Config{}
	}
	if strings.Contains(name, "dark") {
		cfg[theme.ConfigMode] = jsontext.Value(`"dark"`)
	} else {
		cfg[theme.ConfigScheme] = jsontext.Value(strconv.Quote("mermaid-" + name))
	}
	return cfg
}

// mermaidLooks are the looks of Mermaid 12.3.0. classic and neo draw in
// the standard look of zuzu, and handDrawn in the look like Excalidraw.
var mermaidLooks = map[string]theme.Look{
	"classic":   theme.LookStandard,
	"neo":       theme.LookStandard,
	"handDrawn": theme.LookExcalidraw,
}

// LookConfig returns the keys of the Vega config that the look of a
// diagram asks for (D35 part 12, D40), or nil for none. The look handDrawn
// gives zuzu.look excalidraw. The looks classic and neo draw in the
// standard look, and give nothing. As in Mermaid 12.3, the look of the
// section of the kind, such as flowchart.look, wins over the look at the
// top of the config, and a value that Mermaid does not have gives way to
// the other. When neither is a look of Mermaid, zuzu.look takes the value
// as it is, and the runtime reports it. A handDrawnSeed other than 0 gives
// zuzu.lookSeed, and a seed of 0, the default of Mermaid, keeps the seed
// of zuzu, so that the output stays the same (D39 part 6).
func LookConfig(d *Diagram) vega.Config {
	var cfg vega.Config
	set := func(k string, v any) {
		b, err := json.Marshal(v)
		if err != nil {
			return
		}
		if cfg == nil {
			cfg = vega.Config{}
		}
		cfg[k] = jsontext.Value(b)
	}
	var values []any
	if sec, ok := d.Config[themeSection(d.Kind)].(map[string]any); ok {
		if v, ok := sec["look"]; ok {
			values = append(values, v)
		}
	}
	if v, ok := d.Config["look"]; ok {
		values = append(values, v)
	}
	known := false
	for _, v := range values {
		s, _ := v.(string)
		if l, ok := mermaidLooks[s]; ok {
			known = true
			if l != theme.LookStandard {
				set(theme.ConfigLook, string(l))
			}
			break
		}
	}
	if !known && len(values) > 0 {
		set(theme.ConfigLook, values[0])
	}
	if v, ok := d.Config["handDrawnSeed"]; ok && v != 0.0 {
		set(theme.ConfigLookSeed, v)
	}
	return cfg
}

// LayoutConfig returns the key of the Vega config that names the layout of
// a graph of Mermaid, or nil for none (D44, D45). The key zuzu.layout takes
// the name of the layout that the diagram sets, dagre or a layout of ELK
// such as elk or elk.stress. The kind flowchart-elk gives elk. A diagram
// that sets no layout gives elk, because ELK is the default layout of each
// kind of graph in Mermaid 12.3, except the swimlane diagram, which lays
// out in lanes. The runtime draws dagre with zuzu.dagre, and a layout of
// ELK with the engine of ELK that the caller makes available with
// zuzu.WithLayoutEngine, or else with zuzu.layered with no issue (D32).
// Any other layout, such as swimlane, gives nothing.
func LayoutConfig(d *Diagram) vega.Config {
	if !isGraph(d.Kind) {
		return nil
	}
	name := sourceLayout(d)
	switch {
	case d.Kind == "flowchart-elk":
		name = "elk"
	case name == "" && d.Kind != "swimlane-beta":
		name = "elk"
	}
	if name != "dagre" && !slices.Contains(elkLayouts, name) {
		return nil
	}
	b, err := json.Marshal(name)
	if err != nil {
		return nil
	}
	return vega.Config{graph.ConfigLayout: jsontext.Value(b)}
}

// hint reports whether a setting of the top level of the config is a hint
// of a way to draw that zuzu accepts with no issue in every kind (D32):
// the look handDrawn, which LookConfig reads, an ELK layout and the section
// elk of its settings, which zuzu draws with the engine of ELK when the
// caller makes it available and else with zuzu.layered, and the layout
// dagre, which zuzu draws with zuzu.dagre. LayoutConfig reads the layout.
// The default layout of Mermaid 12.3 is ELK (D44, D45).
func hint(k string, v any) bool {
	switch k {
	case "look":
		return v == "handDrawn"
	case "layout":
		s, _ := v.(string)
		return s == "dagre" || slices.Contains(elkLayouts, s)
	case "elk":
		return true
	case markdownKey:
		// Diagram.labels reads it.
		_, ok := v.(bool)
		return ok
	}
	return false
}

// elkLayouts are the ELK layouts that Mermaid 12.3 has: elk, which is the
// layered layout of ELK, and the other algorithms of ELK.
var elkLayouts = []string{"elk", "elk.stress", "elk.force", "elk.mrtree", "elk.sporeOverlap", "elk.box", "elk.rectpacking"}

// graphSection reports each setting of a section of the config of a graph,
// such as flowchart.curve, except the settings that read names, which the
// caller reads, the settings that change nothing in an image, and
// flowchart.htmlLabels, which labelWrap reads. A value that is not a map
// is one issue.
func graphSection(is *graph.Issues, kind, section string, v any, read ...string) error {
	m, ok := v.(map[string]any)
	if !ok {
		return is.Add("config", "the setting %s", section)
	}
	for _, k := range slices.Sorted(maps.Keys(m)) {
		path := section + "." + k
		var err error
		switch {
		case slices.Contains(read, k), accepted(kind, path, m[k]):
		case path == "flowchart.htmlLabels":
			if _, ok := m[k].(bool); !ok {
				err = is.Add("config", "the setting %s: %v", path, m[k])
			}
		default:
			err = is.Add("config", "the setting %s", path)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// isGraph reports whether a kind of diagram reads into a graph.
func isGraph(kind string) bool {
	switch kind {
	case "flowchart", "graph", "flowchart-elk", "stateDiagram", "stateDiagram-v2",
		"classDiagram", "classDiagram-v2", "erDiagram", "requirementDiagram", "agentflow-beta", "usecase-beta", "swimlane-beta", c4bKind:
		return true
	}
	return false
}

// accepted reports whether zuzu accepts a setting of the config with no
// issue: a setting that inert names, a theme that Look reads, at the top
// of the config or in the section of the kind, such as venn.theme, a hint at
// the top level of the config, such as layout: elk, a layout that hint
// accepts in the section of the kind, such as flowchart.layout: dagre,
// fontFamily at the top of the config, whose weight and style every kind
// gives to its text (D58), or another font family with no weight and no
// style, such as sequence.actorFontFamily: courier. zuzu draws in IBM Plex
// Sans only, so the rest of the name of a family changes nothing (D32).
func accepted(kind, path string, v any) bool {
	if inert(kind, path) || !strings.Contains(path, ".") && hint(path, v) {
		return true
	}
	if path == themeSection(kind)+"."+markdownKey || path == configSection(kind)+"."+markdownKey {
		// Diagram.labels reads it.
		_, ok := v.(bool)
		return ok
	}
	if path == configSection(kind)+".layout" {
		// Mermaid 12.3 reads the layout of the section of the kind before
		// the layout at the top of the config, as LayoutConfig does.
		return hint("layout", v)
	}
	if path == "theme" || path == themeSection(kind)+".theme" {
		return knownTheme(v)
	}
	key := strings.ToLower(path[strings.LastIndex(path, ".")+1:])
	if !strings.HasSuffix(key, "fontfamily") {
		return false
	}
	s, ok := v.(string)
	if !ok {
		return false
	}
	return path == "fontFamily" || faceOf(s).empty()
}

// inert reports whether a setting changes nothing in a still image of a
// kind of diagram, so that zuzu accepts it with no issue. path is the keys
// of the setting joined with dots, such as er.useMaxWidth. The names match
// in any case. Mermaid matches them in their own case and ignores a key
// such as loglevel, which changes nothing either.
func inert(kind, path string) bool {
	keys := strings.Split(path, ".")
	is := func(names ...string) bool {
		return slices.ContainsFunc(names, func(n string) bool { return strings.EqualFold(path, n) })
	}
	switch {
	case is("logLevel", "securityLevel", "handDrawnSeed", "architecture.seed", "architecture.randomize", "class.htmlLabels"):
		// logLevel sets what Mermaid logs, and securityLevel the scripts
		// and the links of a page. handDrawnSeed seeds the look handDrawn,
		// and LookConfig reads it. The layout of an architecture
		// diagram uses no random numbers. Mermaid 12 does not read
		// class.htmlLabels.
		return true
	case len(keys) <= 2 && strings.EqualFold(keys[len(keys)-1], "useMaxWidth"):
		// useMaxWidth makes an SVG as wide as the page that holds it.
		return true
	case is("htmlLabels", "flowchart.htmlLabels"):
		// A graph and a mindmap wrap their labels by htmlLabels, with
		// flowchart.htmlLabels in its place when it is not set. A chart
		// draws the same text either way.
		return !isGraph(kind) && kind != "mindmap"
	case is("wrap"):
		// Of the kinds that zuzu draws, only the sequence diagram and the
		// C4 diagrams read wrap at the top level, which %%{wrap}%% sets.
		return kind != "sequenceDiagram" && kind != c4bKind && !strings.HasPrefix(kind, "C4")
	case is("flowchart.nodeSpacing", "flowchart.rankSpacing", "class.nodeSpacing", "class.rankSpacing"):
		// Mermaid 12.3 lays out a state diagram and a class diagram with
		// the spaces of the section state, as stateSpacing says, and not
		// with these.
		return strings.HasPrefix(kind, "stateDiagram") || strings.HasPrefix(kind, "classDiagram")
	case is("gantt.compact"):
		// Mermaid 12 has no setting gantt.compact and ignores it. Its
		// documents show it next to displayMode: compact.
		return true
	case len(keys) >= 2 && strings.EqualFold(keys[0], keys[1]):
		// A directive with the key config gives the section of the kind,
		// so %%{init: {'config': {'sequence': {...}}}}%% makes the map
		// sequence.sequence. Mermaid has no setting there and draws
		// nothing for it (D32).
		return true
	}
	return false
}

// The widths in the pixels of Mermaid at which Mermaid 12 wraps a label:
// the label of a node of a flowchart or of a state by default, and the
// label of an edge always. scaleWrap turns them into the pixels of zuzu.
const (
	nodeWrap = 120
	edgeWrap = 200
)

// wrapSize is the size in pixels at which zuzu draws a label that wraps.
const wrapSize = 11

// The labels of a kind of diagram that Mermaid 12.3 draws at a size of
// their own, for scaleWrap. Each other label of a kind takes the size of
// the kind.
const (
	// labelMessage is the text of a message of a sequence diagram, and
	// the label of a frame, such as loop or alt, which Mermaid draws in the
	// font of a message.
	labelMessage = "message"
	// labelUsecase is the label of a use case of a use case diagram.
	labelUsecase = "usecase"
)

// mermaidSizes are the sizes in pixels, in the measure of IBM Plex Sans,
// at which mmdc measures the labels that wrap, by kind of diagram and by
// label, where the size is not 14. The label "" is each label of the kind
// that the map does not name. A timeline, a mindmap, a kanban, a railroad,
// a tree view and an event model draw their labels at 16. A use case
// diagram draws a use case at 12, and an actor at 14. A venn diagram draws its texts at 20, at its default width of 800, and the
// labels of its sets at 24, which zuzu draws at 11 and 13.2.
// mmdc measures every label of a sequence diagram at 16 pixels in Times
// New Roman, which is as wide as 14.5 pixels of the font of zuzu (D32).
var mermaidSizes = map[string]map[string]float64{
	"timeline":        {"": 16},
	"mindmap":         {"": 16},
	"sequenceDiagram": {"": 14.5},
	"usecase-beta":    {labelUsecase: 12},
	"kanban":          {"": 16},

	rrIR: {"": 16}, rrEBNF: {"": 16}, rrABNF: {"": 16}, rrPEG: {"": 16},
	"treeView-beta": {"": 16},
	"eventmodeling": {"": 16},
	"venn-beta":     {"": 20},
}

// scaleWrap returns the width in the pixels of zuzu of a width at which
// Mermaid wraps a label of a kind of diagram. label names the label, such
// as labelMessage, or is "" for the labels of the kind. zuzu draws a label
// at 11 pixels, and Mermaid at 14 in most kinds, so the width scales by
// 11/14, and a line holds the words that it holds in Mermaid (D32). A
// label in mermaidSizes scales by 11 over its own size, such as 11/16 for a
// timeline and 11/14.5 for a sequence diagram. Each width of Mermaid
// that wraps a label goes through it.
func scaleWrap(kind, label string, w float64) float64 {
	sizes := mermaidSizes[kind]
	size, ok := sizes[label]
	if !ok {
		size, ok = sizes[""]
	}
	if !ok {
		size = 14
	}
	return w * wrapSize / size
}

// wrapping is how the labels of a graph wrap, from the settings of the top
// level of the config.
type wrapping struct {
	// html is htmlLabels, true by default. Mermaid draws its labels in
	// HTML, which keeps a long word whole, or with htmlLabels: false in
	// SVG, which breaks it.
	html bool
	// markdown is markdownAutoWrap, true by default. When it is false, a
	// string of markdown in an HTML label does not wrap.
	markdown bool
}

// labelWrap reads the settings of the top level of a config that change
// how a label wraps, and sets them on a graph.
func labelWrap(cfg map[string]any, g *graph.Graph) wrapping {
	// flowchart.htmlLabels is the old form of htmlLabels, and Mermaid
	// reads it in every kind of graph when htmlLabels is not set.
	w := wrapping{html: htmlLabels(cfg), markdown: true}
	if v, ok := cfg["markdownAutoWrap"].(bool); ok {
		w.markdown = v
	}
	g.BreakWords = !w.html
	return w
}

// width returns the width at which a label wraps: limit, or 0 for a string
// of markdown that does not wrap.
func (w wrapping) width(limit float64, markdown bool) float64 {
	if markdown && w.html && !w.markdown {
		return 0
	}
	return limit
}

// wrapGraph sets the widths at which the labels of a class diagram, a
// state diagram, an entity relationship diagram or a requirement diagram
// wrap: the label of each node at node, in the pixels of zuzu, or 0 for
// none, and the label of
// each edge at edgeWrap.
func wrapGraph(d *Diagram, g *graph.Graph, node float64) {
	labelWrap(d.Config, g)
	for _, n := range g.Nodes {
		n.Wrap = node
	}
	for _, e := range g.Edges {
		e.Wrap = scaleWrap(d.Kind, "", edgeWrap)
	}
}

// wrapSetting reads the setting of a section of the config that sets the
// width at which a label wraps, such as flowchart.wrappingWidth, or takes
// def when the config does not set it, and returns it in the pixels of
// zuzu. A value that is not a positive number is an issue.
func wrapSetting(is *graph.Issues, d *Diagram, def float64, section, key string) (float64, error) {
	cfg := d.Config
	v, ok := configNumber(cfg, section, key)
	if !ok {
		if m, _ := cfg[section].(map[string]any); m != nil && m[key] != nil {
			return scaleWrap(d.Kind, "", def), is.Add("config", "the setting %s.%s: %v", section, key, m[key])
		}
		return scaleWrap(d.Kind, "", def), nil
	}
	if !(v > 0) {
		return scaleWrap(d.Kind, "", def), is.Add("config", "the setting %s.%s: %v", section, key, v)
	}
	return scaleWrap(d.Kind, "", v), nil
}

// css reads a style of CSS of a class or a node, as fill:#f9f,stroke:#333,
// into the names of Vega. add records a property that zuzu does not draw.
func css(s string, add func(format string, args ...any) error) (map[string]string, error) {
	return readCSS(s, false, false, add)
}

// linkCSS reads a style as css does, for a class or a style that can be on
// a link. It keeps animation as it is, for the caller.
func linkCSS(s string, add func(format string, args ...any) error) (map[string]string, error) {
	return readCSS(s, true, false, add)
}

// classDefCSS reads the style of a classDef of a flowchart as linkCSS does.
// A comma after a backslash, as in stroke-dasharray: 9\,5, is a comma of
// the value and does not end the part, as in Mermaid.
func classDefCSS(s string, add func(format string, args ...any) error) (map[string]string, error) {
	return readCSS(s, true, true, add)
}

// readCSS reads a style of CSS into the names of Vega, and keeps animation
// when link is true. When escaped is true, a comma after a backslash is a
// comma of a value. CSS ignores a part with no colon, and Mermaid draws
// nothing for it, so zuzu skips it with no issue (D32).
func readCSS(s string, link, escaped bool, add func(format string, args ...any) error) (map[string]string, error) {
	st := map[string]string{}
	family := ""
	// escComma stands for an escaped comma while the style splits.
	const escComma = "\x00"
	if escaped {
		s = strings.ReplaceAll(s, `\,`, escComma)
	}
	for _, part := range strings.FieldsFunc(s, func(r rune) bool { return r == ',' || r == ';' }) {
		part = strings.ReplaceAll(part, escComma, ",")
		k, v, ok := strings.Cut(part, ":")
		if !ok {
			continue
		}
		k, v = strings.TrimSpace(k), strings.TrimSpace(v)
		v = strings.TrimSuffix(strings.TrimSpace(strings.TrimSuffix(v, "!important")), "px")
		if k == "animation" && link {
			st[k] = v
			continue
		}
		switch k {
		case "fill":
			st["fill"], st["fillOpacity"] = v, "1"
		case "stroke":
			st["stroke"] = v
		case "stroke-width":
			st["strokeWidth"] = v
		case "color":
			st["color"] = v
		case "stroke-dasharray":
			st["strokeDash"] = strings.Join(strings.Fields(strings.ReplaceAll(v, ",", " ")), ",")
		case "stroke-dashoffset":
			st["strokeDashOffset"] = v
		case "font-weight":
			st["fontWeight"] = v
		case "font-size":
			st["fontSize"] = v
		case "font-family":
			// The name of a family gives a weight and a style, such as
			// Helvetica-Bold, and zuzu draws the rest of the name in IBM
			// Plex Sans (D32). font-weight and font-style win over it.
			family = v
		case "font-style":
			switch v {
			case "normal", "italic":
				st["fontStyle"] = v
			case "oblique":
				// The bundled fonts slant only as italic.
				st["fontStyle"] = "italic"
			default:
				if err := add("the font-style %s", v); err != nil {
					return nil, err
				}
			}
		case "border", "background":
			// Mermaid puts the style on the shape of SVG of the node,
			// where border and background change nothing.
		default:
			if err := add("the style %s", k); err != nil {
				return nil, err
			}
		}
	}
	weight, style := graph.FontFace(family)
	if _, ok := st["fontWeight"]; !ok && weight != "" {
		st["fontWeight"] = weight
	}
	if _, ok := st["fontStyle"]; !ok && style != "" {
		st["fontStyle"] = style
	}
	return st, nil
}

// classStyle returns the style of a node or a cluster: the class default,
// then each of its classes in order, then each style of own in order. A
// later style wins over an earlier one.
func classStyle(classes map[string]map[string]string, names []string, own ...map[string]string) map[string]string {
	st := maps.Clone(classes["default"])
	if st == nil {
		st = map[string]string{}
	}
	for _, c := range names {
		maps.Copy(st, classes[c])
	}
	for _, o := range own {
		maps.Copy(st, o)
	}
	return st
}

// sectionConfig reads the config of a diagram whose own section of the
// config, such as state or class, sets only the spacing and the look of
// Mermaid, so each setting of it is an issue, except the settings that
// known names, which the caller reads. A diagram of such a kind has
// nothing after its keyword.
func sectionConfig(d *Diagram, is *graph.Issues, section string, known ...string) error {
	cfg := d.Config
	for _, k := range slices.Sorted(maps.Keys(cfg)) {
		v := cfg[k]
		if topSpacing(k) {
			continue
		}
		if ok, err := lookSetting(is, d.Kind, k, v); ok || err != nil {
			if err != nil {
				return err
			}
			continue
		}
		var read []string
		switch {
		case k == section:
			read = known
		case k == "state" && section == "class":
			// A class diagram takes its spaces from the section state,
			// as stateSpacing says.
			read = spacingKeys
		}
		if err := graphSection(is, d.Kind, k, v, read...); err != nil {
			return err
		}
	}
	if strings.TrimSpace(d.Header) != "" {
		return fmt.Errorf("line %d: %q after %s: %w", d.N, d.Header, d.Kind, ErrSyntax)
	}
	return nil
}

// joinQuoted joins a line that opens a text in double quotes or in
// backticks and does not close it with the lines after it, up to the line
// that closes it, with a new line between them.
func joinQuoted(lines []Line) []Line {
	return joinOpen(lines, "\"`")
}

// joinOpen joins a line that opens a text with one of the marks and does
// not close it with the lines after it, up to the line that closes it, with
// a new line between them.
func joinOpen(lines []Line, marks string) []Line {
	open := func(s string) bool {
		for _, m := range marks {
			if strings.Count(s, string(m))%2 == 1 {
				return true
			}
		}
		return false
	}
	var out []Line
	for i := 0; i < len(lines); i++ {
		l := lines[i]
		for open(l.Text) && i+1 < len(lines) {
			i++
			l.Text += "\n" + lines[i].Text
		}
		out = append(out, l)
	}
	return out
}

// readStatements reads the lines of the body of a class diagram or of an
// entity relationship diagram, joined by joinQuoted. It sets line to the
// number of each line, joins the text for a screen reader into acc, and
// passes each other line to body while inBody reports true, or else to
// stmt.
func readStatements(d *Diagram, line *int, acc *[]string, inBody func() bool, body, stmt func(string) error) error {
	lines := joinQuoted(d.Lines)
	for i := 0; i < len(lines); i++ {
		*line = lines[i].N
		t := lines[i].Text
		if inBody() {
			if err := body(t); err != nil {
				return err
			}
			continue
		}
		if accRE.MatchString(t) {
			text, n, ok := ganttAccText(lines, i)
			if !ok {
				return fmt.Errorf("line %d: an accDescr with no end brace: %w", *line, ErrSyntax)
			}
			i = n
			*acc = append(*acc, text)
			continue
		}
		if err := stmt(t); err != nil {
			return err
		}
	}
	return nil
}
