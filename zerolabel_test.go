package zuzu

import (
	"bytes"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/xo/zuzu/vega"
)

// zeroSpec returns a line of Vega-Lite whose y axis runs from -0.6 to 1.4,
// with properties for its axis and its config.
func zeroSpec(axis, config string) string {
	return `{"$schema": "https://vega.github.io/schema/vega-lite/v6.json", "width": 300, "height": 130, "mark": "line", "config": {` + config + `},
		"data": {"values": [{"x": 1, "v": -0.55}, {"x": 2, "v": 0.1}, {"x": 3, "v": 1.35}]},
		"encoding": {"x": {"field": "x", "type": "ordinal"}, "y": {"field": "v", "type": "quantitative", "axis": {` + axis + `}}}}`
}

// zeroLabels draws a spec and returns the labels of its axes of numbers,
// the number of its grid lines, and the report.
func zeroLabels(t *testing.T, src string, popts []Option, ropts ...RenderOption) ([]string, int, Report) {
	t.Helper()
	c, _, err := Parse([]byte(src), popts...)
	if err != nil {
		t.Fatal(err)
	}
	s, report, err := c.Render(t.Context(), append([]RenderOption{WithLocation(time.UTC)}, ropts...)...)
	if err != nil {
		t.Fatal(err)
	}
	var labels []string
	for _, m := range marksOf(s, "axis-label") {
		for i := range m.Items {
			if text := strings.Join(m.Items[i].Text, ""); strings.Contains(text, ".") {
				labels = append(labels, text)
			}
		}
	}
	lines := 0
	for _, m := range marksOf(s, "axis-grid") {
		lines += len(m.Items)
	}
	return labels, lines, report
}

// TestZeroLabel checks WithZeroLabel and the key zuzu.zeroLabel, and which
// of them wins: the axis, the config of its axes, the config of the chart,
// the render and the parse, in this order (D66).
func TestZeroLabel(t *testing.T) {
	t.Parallel()
	ends, zero := []string{"−0.6", "0.4", "1.4"}, []string{"−0.5", "0.0", "0.5", "1.0"}
	const on, off = `"zuzu.zeroLabel": true`, `"zuzu.zeroLabel": false`
	for _, c := range []struct {
		name, axis, config string
		popts              []Option
		ropts              []RenderOption
		want               []string
	}{
		{"the default", ``, ``, nil, nil, ends},
		{"the parse", ``, ``, []Option{WithZeroLabel(true)}, nil, zero},
		{"the render", ``, ``, nil, []RenderOption{WithZeroLabel(true)}, zero},
		{"the render over the parse", ``, ``, []Option{WithZeroLabel(true)}, []RenderOption{WithZeroLabel(false)}, ends},
		{"the chart", ``, on, nil, nil, zero},
		{"the chart over the render", ``, off, nil, []RenderOption{WithZeroLabel(true)}, ends},
		{"the axes over the chart", ``, off + `, "axis": {` + on + `}`, nil, nil, zero},
		{"the axis", on, ``, nil, nil, zero},
		{"the axis over the chart", off, on, nil, nil, ends},
		{"a signal", `"zuzu.zeroLabel": {"expr": "1 < 2"}`, ``, nil, nil, zero},
		{"a tickCount wins", on + `, "tickCount": 2, "format": ".1f"`, ``, nil, nil, []string{"0.0", "1.0"}},
		{"values win", on + `, "values": [0.5, 1.5], "format": ".1f"`, ``, nil, nil, []string{"0.5"}},
	} {
		got, lines, _ := zeroLabels(t, zeroSpec(c.axis, c.config), append([]Option{WithStrict(true)}, c.popts...), c.ropts...)
		if c.name == "values win" {
			got = got[:min(1, len(got))]
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("%s: the labels are %q, want %q", c.name, got, c.want)
		}
		if slices.Equal(c.want, zero) && lines < len(zero) {
			t.Errorf("%s: the axis has %d grid lines for %d labels", c.name, lines, len(zero))
		}
	}
}

// TestZeroLabelDomains checks the labels of the domains of a Vega spec with
// WithZeroLabel. An axis keeps its labels when zero has one, and when its
// domain does not cross zero.
func TestZeroLabelDomains(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		domain    string
		off, with []string
	}{
		{`[-15, 25]`, []string{"−15", "−5", "5", "15", "25"}, []string{"−10", "0", "10", "20"}},
		{`[25, -15], "zero": false`, []string{"25", "15", "5", "−5", "−15"}, []string{"20", "10", "0", "−10"}},
		{`[-1, 5]`, []string{"−1", "1", "3", "5"}, []string{"−1", "0", "1", "2", "3", "4", "5"}},
		{`[-100, 100]`, []string{"−100", "−50", "0", "50", "100"}, []string{"−100", "−50", "0", "50", "100"}},
		{`[50, 500], "zero": false`, []string{"50", "200", "350", "500"}, []string{"50", "200", "350", "500"}},
		{`[0, 45000]`, []string{"0", "15,000", "30,000", "45,000"}, []string{"0", "15,000", "30,000", "45,000"}},
	} {
		src := `{"width": 100, "height": 200, "scales": [{"name": "y", "type": "linear", "domain": ` + c.domain + `, "range": "height"}],
			"axes": [{"scale": "y", "orient": "left"}]}`
		for _, zero := range []bool{false, true} {
			chart, _, err := Parse([]byte(src), WithDialect(Vega), WithStrict(true))
			if err != nil {
				t.Fatal(err)
			}
			s, _, err := chart.Render(t.Context(), WithZeroLabel(zero))
			if err != nil {
				t.Fatal(err)
			}
			var got []string
			for _, m := range marksOf(s, "axis-label") {
				for i := range m.Items {
					got = append(got, m.Items[i].Text...)
				}
			}
			want := c.off
			if zero {
				want = c.with
			}
			if !slices.Equal(got, want) {
				t.Errorf("%s with %v: the labels are %q, want %q", c.domain, zero, got, want)
			}
		}
	}
}

// TestZeroLabelIssue checks that a zuzu.zeroLabel that is not true or false
// is an issue, and that the chart then draws with the option of the caller.
func TestZeroLabelIssue(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ name, axis, config string }{
		{"the chart", ``, `"zuzu.zeroLabel": "yes"`},
		{"the axes", ``, `"axis": {"zuzu.zeroLabel": 1}`},
		{"the axis", `"zuzu.zeroLabel": "yes"`, ``},
	} {
		src := zeroSpec(c.axis, c.config)
		got, _, report := zeroLabels(t, src, nil, WithZeroLabel(true))
		if want := []string{"−0.5", "0.0", "0.5", "1.0"}; !slices.Equal(got, want) {
			t.Errorf("%s: the labels are %q, want %q", c.name, got, want)
		}
		if !strings.Contains(fmt.Sprint(report), "zuzu.zeroLabel") {
			t.Errorf("%s: the report %v does not name the key", c.name, report)
		}
		chart, _, err := Parse([]byte(src), WithStrict(true))
		if err == nil {
			_, err = chart.SVG(t.Context(), &bytes.Buffer{})
		}
		if !errors.Is(err, vega.ErrUnsupported) {
			t.Errorf("%s: the strict mode gives %v, want an unsupported feature", c.name, err)
		}
	}
}
