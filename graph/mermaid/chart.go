package mermaid

import (
	"encoding/json/v2"
	"fmt"
	"slices"
	"strings"

	"github.com/xo/zuzu/graph"
	"github.com/xo/zuzu/vega"
)

// chart is the state of the compile of a chart of Mermaid.
type chart struct {
	d      *Diagram
	issues *graph.Issues
	// line is the number of the line that the compile reads, for the
	// report.
	line int
	// acc holds the texts of accTitle and accDescr, which join into the
	// description of the spec.
	acc []string
}

// add reports a part of the source that zuzu does not draw: an error in
// the strict mode, and a line of the report in the loose mode.
func (c *chart) add(format string, args ...any) error {
	path := "config"
	if c.line > 0 {
		path = fmt.Sprintf("line %d", c.line)
	}
	return c.issues.Add(path, format, args...)
}

// errorf returns an error of the syntax at the current line.
func (c *chart) errorf(format string, args ...any) error {
	return fmt.Errorf("line %d: %s: %w", c.line, fmt.Sprintf(format, args...), ErrSyntax)
}

// compiler compiles the body of a chart into a spec of Vega-Lite, with
// lite true, or of Vega.
type compiler func(c *chart) (spec map[string]any, lite bool, err error)

// charts are the compilers of the charts of Mermaid, by the first word of
// the source (D31).
var charts = map[string]compiler{
	"pie":               pieChart,
	"xychart":           xyChart,
	"xychart-beta":      xyChart,
	"quadrantChart":     quadrantChart,
	"gantt":             ganttChart,
	"journey":           journeyChart,
	"wardley-beta":      wardleyChart,
	"sankey":            sankeyChart,
	"sankey-beta":       sankeyChart,
	"radar-beta":        radarChart,
	"treemap":           treemapChart,
	"treemap-beta":      treemapChart,
	"mindmap":           mindmapChart,
	"architecture-beta": architectureChart,
	"sequenceDiagram":   sequenceChart,
	"gitGraph":          gitGraphChart,
	"block":             blockChart,
	"block-beta":        blockChart,
	"timeline":          timelineChart,
	c4Context:           c4Chart,
	c4Container:         c4Chart,
	c4Component:         c4Chart,
	c4Dynamic:           c4Chart,
	c4Deployment:        c4Chart,
	"ishikawa":          ishikawaChart,
	"ishikawa-beta":     ishikawaChart,
	"cynefin-beta":      cynefinChart,
	"info":              infoChart,
	"kanban":            kanbanChart,
	"packet":            packetChart,
	"packet-beta":       packetChart,

	rrIR: railroadChart, rrEBNF: railroadChart, rrABNF: railroadChart, rrPEG: railroadChart,
	"treeView-beta": treeViewChart,
	"eventmodeling": eventModelChart,
	"zenuml":        zenumlChart,
	"venn-beta":     vennChart,
	"json":          jsonChart,
	"json-beta":     jsonChart,
	"yaml":          jsonChart,
	"yaml-beta":     jsonChart,
}

// IsChart reports whether a kind of diagram is a chart that Chart
// compiles.
func IsChart(kind string) bool {
	_, ok := charts[kind]
	return ok
}

// Chart compiles a chart of Mermaid into the JSON of a spec of Vega-Lite,
// with lite true, or of Vega. The report names each part that zuzu does not
// draw, and in the strict mode such a part is an error.
func Chart(d *Diagram, strict bool) ([]byte, bool, vega.Report, error) {
	comp, ok := charts[d.Kind]
	if !ok {
		return nil, false, nil, fmt.Errorf("%s: %w", d.Kind, ErrKind)
	}
	c := &chart{d: d, issues: &graph.Issues{Strict: strict}}
	if err := d.reportUnread(c.issues); err != nil {
		return nil, false, c.issues.Report, err
	}
	spec, lite, err := comp(c)
	if err != nil {
		return nil, false, c.issues.Report, err
	}
	d.face().apply(spec)
	if lite {
		spec["$schema"] = "https://vega.github.io/schema/vega-lite/v6.json"
	} else {
		spec["$schema"] = "https://vega.github.io/schema/vega/v5.json"
	}
	if _, ok := spec["description"]; !ok {
		if desc := describe(d, c.acc...); desc != "" {
			spec["description"] = desc
		}
	}
	if _, ok := spec["title"]; !ok && d.Title != "" && !untitled(d.Kind) {
		spec["title"] = map[string]any{"text": d.labels().titleText(d.Title), "anchor": "start"}
	}
	b, err := json.Marshal(spec, json.Deterministic(true))
	if err != nil {
		return nil, false, c.issues.Report, fmt.Errorf("writing the spec of a chart: %w", err)
	}
	if b, err = styleSpec(spec, b); err != nil {
		return nil, false, c.issues.Report, fmt.Errorf("writing the labels of a chart: %w", err)
	}
	return b, lite, c.issues.Report, nil
}

// untitled reports whether Mermaid 12.3 draws no title of the front
// matter in a kind of chart: an ishikawa, a kanban, a railroad diagram, a
// tree view, an event model and a C4 diagram. zuzu does not draw it
// either. Such a kind reads the title of the front matter and draws
// nothing for it, so it is no issue (D32). A title statement of the kind
// still draws.
func untitled(kind string) bool {
	switch kind {
	case "ishikawa", "ishikawa-beta", "kanban", rrIR, rrEBNF, rrABNF, rrPEG, "treeView-beta", "eventmodeling":
		return true
	case "json", "json-beta", "yaml", "yaml-beta":
		// The title is the header of the box of the document.
		return true
	}
	return slices.Contains(c4Keywords, kind)
}

// emptyChart returns the spec of Vega of a chart with nothing in it but its
// title and its description, as Mermaid draws a gantt or a user journey
// with no task.
func (m labelMode) emptyChart(title, desc string) map[string]any {
	spec := map[string]any{"width": 0, "height": 0}
	if title != "" {
		spec["title"] = map[string]any{"text": m.titleText(title), "anchor": "start"}
	}
	if desc != "" {
		spec["description"] = desc
	}
	return spec
}

// field splits a line at its first colon into a key and a value, both
// trimmed.
func field(s string) (string, string, bool) {
	k, v, ok := strings.Cut(s, ":")
	return strings.TrimSpace(k), strings.TrimSpace(v), ok
}

// keyword reads a line that starts with a word, as title My chart, and
// returns the rest, trimmed.
func keyword(s, word string) (string, bool) {
	if s == word {
		return "", true
	}
	rest, ok := strings.CutPrefix(s, word+" ")
	return strings.TrimSpace(rest), ok
}
