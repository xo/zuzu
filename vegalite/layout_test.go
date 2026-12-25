package vegalite

import "testing"

// TestFacetLayout checks the layout of a facet against the layout that
// vega-lite.js compiles for the same spec: the offset of a title of the
// facet, the anchor end of a title at the bottom, the align none of cells
// along one channel with an independent scale, the band of the headers of
// a facet of facets, and a spacing of the rows alone.
func TestFacetLayout(t *testing.T) {
	t.Parallel()
	const data = `"data": {"values": [{"a": "A", "b": "x", "c": "p", "v": 1}, {"a": "B", "b": "y", "c": "q", "v": 2}]}`
	for _, c := range []struct {
		name, src, want string
	}{
		{
			"column", `"mark": "bar", "encoding": {"column": {"field": "a"}, "x": {"field": "b"}, "y": {"field": "v", "type": "quantitative"}}`,
			`{"align":"all","bounds":"full","columns":{"signal":"length(data('column_domain'))"},"offset":{"columnTitle":10},"padding":20}`,
		},
		{
			"row and column", `"mark": "point", "encoding": {"row": {"field": "a"}, "column": {"field": "b"}, "y": {"field": "v", "type": "quantitative"}}`,
			`{"align":"all","bounds":"full","columns":{"signal":"length(data('column_domain'))"},"offset":{"columnTitle":10,"rowTitle":10},"padding":20}`,
		},
		{
			"title at the bottom", `"mark": "bar", "encoding": {"column": {"field": "a", "header": {"orient": "bottom"}}, "x": {"field": "b"}, "y": {"field": "v", "type": "quantitative"}}`,
			`{"align":"all","bounds":"full","columns":{"signal":"length(data('column_domain'))"},"offset":{"columnTitle":10},"padding":20,"titleAnchor":{"column":"end"}}`,
		},
		{
			"independent", `"mark": "bar", "encoding": {"column": {"field": "a"}, "x": {"field": "b"}, "y": {"field": "v", "type": "quantitative"}}, "resolve": {"scale": {"x": "independent"}}`,
			`{"align":"none","bounds":"full","columns":{"signal":"length(data('column_domain'))"},"offset":{"columnTitle":10},"padding":20}`,
		},
		{
			"independent across", `"mark": "bar", "encoding": {"row": {"field": "a"}, "x": {"field": "b"}, "y": {"field": "v", "type": "quantitative"}}, "resolve": {"scale": {"x": "independent"}}`,
			`{"align":"all","bounds":"full","columns":1,"offset":{"rowTitle":10},"padding":20}`,
		},
		{
			"spacing of the rows", `"mark": "bar", "spacing": {"row": 1}, "encoding": {"row": {"field": "a"}, "x": {"field": "b"}, "y": {"field": "v", "type": "quantitative"}}`,
			`{"align":"all","bounds":"full","columns":1,"offset":{"rowTitle":10},"padding":{"column":20,"row":1}}`,
		},
		{
			"facet of facets", `"facet": {"column": {"field": "a"}}, "spec": {"facet": {"column": {"field": "b"}}, "spec": {"mark": "point", "encoding": {"y": {"field": "v", "type": "quantitative"}}}}`,
			`{"align":"all","bounds":"full","columns":{"signal":"length(data('column_domain'))"},"headerBand":{"column":0.5},"offset":{"columnTitle":10},"padding":20}`,
		},
	} {
		m := compileMap(t, `{`+data+`, `+c.src+`}`)
		if got := asJSON(m["layout"]); got != c.want {
			t.Errorf("%s: the layout is\n%s, want\n%s", c.name, got, c.want)
		}
	}
}

// TestSharedBandSize checks the scale and the size that the views of a
// concatenation share for a discrete channel of position. A width that a
// view gives is the range of the scale, as vega-lite.js compiles it, and
// without one the scale has a step. When only a later view gives a width,
// vega-lite.js names a step that it does not define, and zuzu takes the
// width.
func TestSharedBandSize(t *testing.T) {
	t.Parallel()
	const (
		fixedRange = `[0,{"signal":"width"}]`
		stepRange  = `{"step":{"signal":"x_step"}}`
	)
	for _, c := range []struct {
		name, first, second string
		width, want         string
		step                bool
	}{
		{"both", `"width": 200,`, `"width": 200,`, `200`, fixedRange, false},
		{"none", ``, ``, `null`, stepRange, true},
		{"the first", `"width": 200,`, ``, `200`, fixedRange, false},
		{"the second", ``, `"width": 200,`, `200`, fixedRange, false},
		{"two widths", `"width": 200,`, `"width": 100,`, `200`, fixedRange, false},
		{"a step", `"width": {"step": 30},`, `"width": {"step": 30},`, `null`, stepRange, true},
	} {
		const view = ` "height": 50, "mark": "bar", "encoding": {"x": {"field": "x", "type": "ordinal"}, "y": {"field": "v", "type": "quantitative"}}}`
		m := compileMap(t, `{"resolve": {"scale": {"x": "shared"}}, "data": {"values": [{"x": "a", "v": 1}]},
			"vconcat": [{`+c.first+view+`, {`+c.second+view+`]}`)
		if got := asJSON(m["width"]); got != c.width {
			t.Errorf("%s: the width is %s, want %s", c.name, got, c.width)
		}
		scales, _ := m["scales"].([]any)
		for _, s := range scales {
			if s, _ := s.(map[string]any); s["name"] == "x" && asJSON(s["range"]) != c.want {
				t.Errorf("%s: the range is %s, want %s", c.name, asJSON(s["range"]), c.want)
			}
		}
		step := false
		signals, _ := m["signals"].([]any)
		for _, s := range signals {
			s, _ := s.(map[string]any)
			step = step || s["name"] == "x_step"
			if s["name"] == "width" && !c.step {
				t.Errorf("%s: a signal sets the width too", c.name)
			}
		}
		if step != c.step {
			t.Errorf("%s: a signal of the step is %v, want %v", c.name, step, c.step)
		}
	}
}
