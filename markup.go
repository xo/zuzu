package zuzu

import (
	"encoding/json/v2"

	"github.com/xo/zuzu/internal/shape"
	"github.com/xo/zuzu/scene"
	"github.com/xo/zuzu/theme"
	"github.com/xo/zuzu/vega"
)

// markupConfig sets whether the text of the chart is text with markup: the
// key zuzu.markup of the config of the spec, or else false (D67).
func (rt *runtime) markupConfig() error {
	raw, ok := rt.chart.spec.Config[theme.Markup]
	if !ok {
		return nil
	}
	if err := json.Unmarshal(raw, &rt.markup); err != nil {
		rt.markup = false
		return rt.issue(vega.ErrUnsupported, "config."+theme.Markup, "the value %s, which is not true or false", raw)
	}
	return nil
}

// readMarkup gives a text item the runs of its text, when the text of the
// chart is text with markup.
func (rt *runtime) readMarkup(it *scene.Item) {
	if rt.markup {
		shape.SetMarkup(it)
	}
}

// plainText returns a text with no markup, for a place that draws one style,
// such as a tooltip.
func (rt *runtime) plainText(s string) string {
	if !rt.markup {
		return s
	}
	return shape.PlainMarkup(s)
}
