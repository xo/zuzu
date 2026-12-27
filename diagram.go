package zuzu

import (
	"bytes"
	"encoding/json/v2"
	"regexp"
	"strings"

	"github.com/xo/zuzu/graph"
	"github.com/xo/zuzu/graph/dot"
	"github.com/xo/zuzu/graph/mermaid"
	"github.com/xo/zuzu/text"
	"github.com/xo/zuzu/theme"
	"github.com/xo/zuzu/vega"
	"github.com/xo/zuzu/vegalite"
)

// schemaRE finds the $schema of a spec of JSON.
var schemaRE = regexp.MustCompile(`"\$schema"\s*:\s*"([^"]*)"`)

// Sniff returns the dialect of a source from its first bytes, as a
// detector of a type of file does: DOT or Mermaid from the first word, and
// Vega or Vega-Lite from a $schema in the first bytes. It needs no more
// than the first 512 bytes, and returns false when they do not decide.
func Sniff(prefix []byte) (Dialect, bool) {
	if d := sniffDiagram(prefix); d != 0 {
		return d, true
	}
	s := bytes.TrimSpace(prefix)
	if !bytes.HasPrefix(s, []byte("{")) {
		return 0, false
	}
	m := schemaRE.FindSubmatch(s)
	switch {
	case m == nil:
		return 0, false
	case bytes.Contains(m[1], []byte("/vega-lite/")):
		return VegaLite, true
	case bytes.Contains(m[1], []byte("/vega/")):
		return Vega, true
	}
	return 0, false
}

// sniffDiagram returns the dialect of a source of DOT or Mermaid from its
// first word, after the front matter, the directives and the comments of
// Mermaid, or 0 for neither (D31).
func sniffDiagram(src []byte) Dialect {
	s := string(bytes.TrimSpace(src))
	if strings.HasPrefix(s, "{") || strings.HasPrefix(s, "[") {
		return 0
	}
	// Front matter of Mermaid, between two lines of ---. DOT and JSON
	// never start with ---, so the front matter needs no end in a prefix.
	// Comments and directives of Mermaid can go before it.
	marks := true
	for s != "" {
		line, rest, _ := strings.Cut(s, "\n")
		t := strings.TrimSpace(line)
		if t == "---" && marks {
			return Mermaid
		}
		if strings.HasPrefix(t, "%%{") {
			// A directive can run over more lines.
			if _, after, ok := strings.Cut(s, "}%%"); ok {
				s = after
				continue
			}
		}
		marks = marks && (t == "" || strings.HasPrefix(t, "%%"))
		switch {
		case t == "" || strings.HasPrefix(t, "%%") || strings.HasPrefix(t, "//") || strings.HasPrefix(t, "#"):
			s = rest
			continue
		case strings.HasPrefix(t, "/*"):
			if i := strings.Index(s, "*/"); i >= 0 {
				s = s[i+2:]
				continue
			}
			return 0
		}
		f := strings.Fields(t)
		// A keyword of DOT can have a brace or a quoted name right after
		// it, with no space, as in digraph{a->b}.
		word := strings.ToLower(f[0])
		if i := strings.IndexAny(word, `{"`); i > 0 {
			switch kw := word[:i]; kw {
			case "strict", "digraph", "graph":
				return DOT
			}
		}
		switch {
		case word == "strict" || word == "digraph":
			return DOT
		case word == "graph":
			// graph TD is Mermaid. A graph of Mermaid takes only a
			// direction, so graph name, graph "" and graph { are DOT,
			// with the brace on this line or a later one. A bare graph
			// is Mermaid, unless a brace follows it.
			if len(f) > 1 {
				if isDirection(f[1]) {
					return Mermaid
				}
				return DOT
			}
			if strings.HasPrefix(strings.TrimSpace(rest), "{") {
				return DOT
			}
			return Mermaid
		case mermaidKinds[strings.TrimSuffix(f[0], ";")], word == "ishikawa", word == "ishikawa-beta":
			return Mermaid
		}
		return 0
	}
	return 0
}

// isDirection reports whether a word is a direction of a flowchart.
func isDirection(w string) bool {
	switch strings.ToUpper(strings.TrimSuffix(w, ";")) {
	case "TB", "TD", "BT", "LR", "RL":
		return true
	}
	return false
}

// mermaidKinds are the first words of the kinds of diagram of Mermaid.
var mermaidKinds = map[string]bool{
	"flowchart": true, "flowchart-elk": true, "sequenceDiagram": true, "classDiagram": true, "classDiagram-v2": true, "stateDiagram": true,
	"stateDiagram-v2": true, "erDiagram": true, "journey": true, "gantt": true, "pie": true, "quadrantChart": true,
	"requirementDiagram": true, "gitGraph": true, "gitGraph:": true, "mindmap": true, "timeline": true, "sankey": true, "sankey-beta": true,
	"xychart": true, "xychart-beta": true, "block": true, "block-beta": true, "packet": true, "packet-beta": true,
	"kanban": true, "architecture-beta": true, "radar-beta": true, "treemap": true, "treemap-beta": true,
	"C4Context": true, "C4Container": true, "C4Component": true, "C4Dynamic": true, "C4Deployment": true,
	"zenuml": true, "venn-beta": true, "ishikawa": true, "ishikawa-beta": true, "wardley-beta": true,
	"treeView-beta": true, "eventmodeling": true, "swimlane-beta": true, "cynefin-beta": true, "usecase-beta": true,
	"agentflow-beta": true, "railroad-beta": true, "info": true,
	"c4-beta": true,
	"json":    true, "json-beta": true, "yaml": true, "yaml-beta": true,
	"agentflow": true, "architecture": true, "cynefin": true, "cynefin:": true, "cynefin-beta:": true, "radar": true,
	"radar:": true, "radar-beta:": true, "railroad": true, "railroad-ebnf": true, "railroad-abnf": true, "railroad-peg": true,
	"swimlane": true, "treeView": true, "usecase": true, "venn": true, "wardley": true,
	"railroad-ebnf-beta": true, "railroad-abnf-beta": true, "railroad-peg-beta": true,
}

// parseDiagram reads a source of DOT or Mermaid and compiles it into a
// chart.
func parseDiagram(src []byte, d Dialect, o options) (*Chart, Report, error) {
	if d != DOT {
		return readMermaid(func() (*mermaid.Diagram, error) { return mermaid.Read(string(src)) }, o)
	}
	g, report, err := dot.Parse(string(src), o.strict)
	if err != nil {
		return nil, report, err
	}
	return graphChart(g, nil, report, o)
}

// readMermaid compiles a diagram of Mermaid into a chart. read reads its
// source up to its kind: a whole source, or a diagram inside a node (D68).
func readMermaid(read func() (*mermaid.Diagram, error), o options) (*Chart, Report, error) {
	md, err := read()
	if err != nil {
		return nil, nil, err
	}
	md.Math, md.Emoji, md.Fonts, md.Now = o.math, o.emoji, o.fonts, o.now
	md.Font = parseFont(md, o)
	if mermaid.IsChart(md.Kind) {
		c, report, err := mermaidChart(md, o)
		if c != nil {
			c.laid = &laidOut{read: read, font: md.Font, fonts: o.fonts}
		}
		return c, report, err
	}
	g, report, err := mermaid.Graph(md, o.strict)
	if err != nil {
		return nil, report, err
	}
	return graphChart(g, md, report, o)
}

// graphChart compiles a graph into a chart. md is its source of Mermaid,
// or nil for a graph of DOT, and report the report of its reader.
func graphChart(g *graph.Graph, md *mermaid.Diagram, report Report, o options) (*Chart, Report, error) {
	spec, err := graph.Compile(g)
	if err != nil {
		return nil, report, err
	}
	var inner map[string]*Chart
	if md != nil {
		addLook(spec, md)
		var more Report
		inner, more, err = compileBlocks(spec, md, o)
		report = addIssues(report, more)
		if err != nil {
			return nil, report, err
		}
	}
	c, _, err := FromVega(spec)
	if err != nil {
		return nil, report, err
	}
	c.opts = o
	c.report = report
	c.diagram = true
	// The diagrams inside the nodes keep how they laid out their labels.
	c.diagrams = inner
	return c, report, nil
}

// mermaidChart compiles a chart of Mermaid, through Vega-Lite or Vega.
func mermaidChart(md *mermaid.Diagram, o options) (*Chart, Report, error) {
	b, lite, report, err := mermaid.Chart(md, o.strict)
	if err != nil {
		return nil, report, err
	}
	var spec *vega.Spec
	if lite {
		vl, err := vegalite.Parse(b)
		if err != nil {
			return nil, report, err
		}
		var more Report
		spec, more, err = vegalite.Compile(vl, vegalite.WithStrict(o.strict))
		report = append(report, more...)
		if err != nil {
			return nil, report, err
		}
	} else if spec, err = vega.Parse(b); err != nil {
		return nil, report, err
	}
	addLook(spec, md)
	c, _, err := FromVega(spec)
	if err != nil {
		return nil, report, err
	}
	c.opts = o
	c.report = report
	c.diagram = true
	return c, report, nil
}

// addLook puts the mode or the scheme that the theme of a Mermaid diagram
// asks for in the config of its spec, as zuzu.mode or zuzu.scheme (D32).
// The runtime takes it where the caller of a render sets no mode or no
// scheme. It also puts there the ELK layout that the diagram names, as
// zuzu.layout (D44).
func addLook(spec *vega.Spec, md *mermaid.Diagram) {
	for _, cfg := range []vega.Config{mermaid.Look(md), mermaid.LayoutConfig(md)} {
		for k, v := range cfg {
			if spec.Config == nil {
				spec.Config = vega.Config{}
			}
			spec.Config[k] = v
		}
	}
}

// parseFont returns the font in which a kind of Mermaid that lays out
// when it compiles measures its text: the font of WithLookFont for the
// look of the parse, the look of WithLook or else the look of the source,
// such as look: handDrawn, and else the font of WithFont, or nil (D40 part
// 1, D58).
func parseFont(md *mermaid.Diagram, o options) *text.Fallback {
	l := o.look
	if !o.hasLook {
		var name string
		if raw, ok := mermaid.LookConfig(md)[theme.ConfigLook]; ok {
			_ = json.Unmarshal(raw, &name)
		}
		l = theme.Look(name)
	}
	if f := o.lookFonts[l]; l.HandDrawn() && f != nil {
		return f
	}
	return o.font
}
