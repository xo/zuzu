package zuzu

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"maps"
	"math/rand/v2"
	"slices"
	"strings"

	"github.com/xo/zuzu/graph/mermaid"
	"github.com/xo/zuzu/scene"
	"github.com/xo/zuzu/theme"
	"github.com/xo/zuzu/vega"
)

// maxDiagramDepth is the depth to which the diagrams of zuzu.diagrams
// nest, as the blocks of Mermaid 13 do (D68).
const maxDiagramDepth = 4

// readDiagrams reads the specs of zuzu.diagrams in the config of the spec,
// the whole diagrams inside the nodes of a diagram (D68).
func (c *Chart) readDiagrams() error {
	raw, ok := c.spec.Config[theme.ConfigDiagrams]
	if !ok {
		return nil
	}
	if c.opts.depth >= maxDiagramDepth {
		return fmt.Errorf("the config %s is more than %d levels deep: %w", theme.ConfigDiagrams, maxDiagramDepth, vega.ErrInvalidSpec)
	}
	var specs map[string]jsontext.Value
	if err := json.Unmarshal(raw, &specs); err != nil {
		return fmt.Errorf("the config %s: %w: %w", theme.ConfigDiagrams, vega.ErrInvalidSpec, err)
	}
	c.diagrams = make(map[string]*Chart, len(specs))
	for _, key := range slices.Sorted(maps.Keys(specs)) {
		spec, err := vega.Parse(specs[key])
		if err != nil {
			return fmt.Errorf("the diagram %s: %w", key, err)
		}
		in := &Chart{spec: spec, opts: c.opts, diagram: true}
		in.opts.depth++
		if err := in.readDiagrams(); err != nil {
			return fmt.Errorf("the diagram %s: %w", key, err)
		}
		c.diagrams[key] = in
	}
	return nil
}

// compileBlocks compiles the diagrams inside the nodes of a diagram of
// Mermaid, and returns them by the ids of their nodes. It puts their specs
// in the config of the spec (D68). A folded one stays out.
func compileBlocks(spec *vega.Spec, md *mermaid.Diagram, o options) (map[string]*Chart, Report, error) {
	var report Report
	charts, specs := map[string]*Chart{}, map[string]jsontext.Value{}
	for _, b := range md.Blocks {
		if b.Folded {
			continue
		}
		c, more, err := readMermaid(b.Read, o)
		report = append(report, more...)
		if err != nil {
			return nil, report, fmt.Errorf("the diagram %s: %w", b.ID, err)
		}
		// The report of the whole diagram holds the issues.
		c.report = nil
		raw, err := vega.Write(c.spec)
		if err != nil {
			return nil, report, err
		}
		charts[b.ID], specs[b.ID] = c, raw
	}
	if len(specs) == 0 {
		return nil, report, nil
	}
	raw, err := json.Marshal(specs, json.Deterministic(true))
	if err != nil {
		return nil, report, err
	}
	if spec.Config == nil {
		spec.Config = vega.Config{}
	}
	spec.Config[theme.ConfigDiagrams] = raw
	return charts, report, nil
}

// addIssues adds the issues of a diagram inside a node to the report of the
// diagram around it. Both read the same config, so an issue that the
// report holds stays out.
func addIssues(report, more Report) Report {
	for _, is := range more {
		if !slices.ContainsFunc(report, func(o vega.Issue) bool { return o.Path == is.Path && o.Message == is.Message }) {
			report = append(report, is)
		}
	}
	return report
}

// drawDiagrams draws the whole diagrams inside the nodes, in the order of
// their keys, with the options and the look of the render (D68).
func (rt *runtime) drawDiagrams() error {
	if len(rt.chart.diagrams) == 0 {
		return nil
	}
	o := rt.opts
	o.inner = true
	o.values, o.resultSets, o.width, o.height = nil, nil, 0, 0
	o.mode, o.hasMode = rt.theme.Mode(), true
	o.scheme, o.hasScheme = rt.scheme, true
	o.look, o.hasLook = rt.drawLook, true
	o.seed, o.hasSeed = rt.lookSeed, true
	o.random = func() rand.Source { return rand.NewPCG(rt.rand.Uint64(), rt.rand.Uint64()) }
	rt.diagrams = make(map[string]*scene.Scene, len(rt.chart.diagrams))
	for _, key := range slices.Sorted(maps.Keys(rt.chart.diagrams)) {
		_, s, report, err := rt.chart.diagrams[key].run(rt.ctx, []RenderOption{renderFunc(func(to *renderOptions) { *to = o })})
		rt.report = addIssues(rt.report, report)
		if err != nil {
			return fmt.Errorf("the diagram %s: %w", key, err)
		}
		for _, credit := range s.Credits {
			if !strings.Contains(strings.Join(rt.credits, "\n"), credit) {
				rt.credits = append(rt.credits, credit)
			}
		}
		rt.diagrams[key] = s
	}
	return nil
}

// Diagram returns the size of the drawing of a diagram inside a node.
func (e *dataEnv) Diagram(key string) (float64, float64, bool) {
	s, ok := e.s.rt.diagrams[key]
	if !ok {
		return 0, 0, false
	}
	return s.Width, s.Height, true
}

// innerDiagram returns the marks of the whole diagram that a group draws,
// or nil.
func (rt *runtime) innerDiagram(st *itemState) []scene.Mark {
	key, ok := st.values[theme.Diagram].(string)
	if !ok {
		return nil
	}
	s, ok := rt.diagrams[key]
	if !ok {
		return nil
	}
	return []scene.Mark{s.Root}
}
