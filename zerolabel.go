package zuzu

import (
	"encoding/json/v2"
	"fmt"

	"github.com/xo/zuzu/theme"
	"github.com/xo/zuzu/vega"
)

// WithZeroLabel sets whether each axis of numbers that crosses zero has a
// label at zero (D66). By default, the labels stand at both ends of the
// axis, and zero can have none, such as -0.6, 0.4 and 1.4. With the option,
// such an axis takes the ticks of Vega, such as -0.5, 0, 0.5 and 1. An axis
// that already has a label at zero, an axis that does not cross zero, and
// an axis with a tickCount or with values do not change.
//
// The key zuzu.zeroLabel of an axis or of the config of a spec wins over
// the option.
//
// It is an option of Parse too. The chart keeps the setting of Parse, and
// the setting of a render wins over it.
func WithZeroLabel(zero bool) SharedOption {
	return zeroLabelOption{zero: zero}
}

// zeroLabelOption is the option of WithZeroLabel.
type zeroLabelOption struct {
	zero bool
}

// applyParse satisfies Option.
func (z zeroLabelOption) applyParse(o *options) {
	o.zeroLabel = &z.zero
}

// applyRender satisfies RenderOption.
func (z zeroLabelOption) applyRender(o *renderOptions) {
	o.zeroLabel = &z.zero
}

// readZeroLabel sets whether the axes of the chart label zero: the key
// zuzu.zeroLabel of the config, or else the option of the render, or else
// the option of the parse.
func (rt *runtime) readZeroLabel() error {
	switch {
	case rt.opts.zeroLabel != nil:
		rt.zeroLabel = *rt.opts.zeroLabel
	case rt.chart.opts.zeroLabel != nil:
		rt.zeroLabel = *rt.chart.opts.zeroLabel
	}
	raw, ok := rt.chart.spec.Config[theme.ZeroLabel]
	if !ok {
		return nil
	}
	var zero bool
	if err := json.Unmarshal(raw, &zero); err != nil {
		return rt.issue(vega.ErrUnsupported, "config."+theme.ZeroLabel, "the value %s, which is not true or false", raw)
	}
	rt.zeroLabel = zero
	return nil
}

// axisZeroLabel reports whether an axis labels zero: the key zuzu.zeroLabel
// of its properties, or else the setting of the chart.
func (s *scope) axisZeroLabel(props map[string]any, path string) (bool, error) {
	v, ok := props[theme.ZeroLabel]
	if !ok {
		return s.rt.zeroLabel, nil
	}
	if zero, ok := v.(bool); ok {
		return zero, nil
	}
	return s.rt.zeroLabel, s.rt.issue(vega.ErrUnsupported, path, "the value %s of %s, which is not true or false", fmt.Sprint(v), theme.ZeroLabel)
}
