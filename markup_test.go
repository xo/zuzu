package zuzu_test

import (
	"image"
	"strings"
	"testing"

	"github.com/xo/zuzu"
)

// markupSpec is a chart whose texts hold tags, with a config.
func markupSpec(config string) []byte {
	return []byte(`{"$schema": "https://vega.github.io/schema/vega/v5.json", "width": 200, "height": 100, "config": {` + config + `},
"title": {"text": "T <b>bold</b>"},
"data": [{"name": "t", "values": [{"c": "x<sup>2</sup>"}, {"c": "&lt;i>"}]}],
"scales": [{"name": "x", "type": "band", "domain": {"data": "t", "field": "c"}, "range": "width"},
{"name": "c", "type": "ordinal", "domain": {"data": "t", "field": "c"}, "range": "category"}],
"axes": [{"scale": "x", "orient": "bottom", "title": "a <i>ital</i>"}], "legends": [{"fill": "c", "title": "L <u>under</u>"}],
"marks": [{"type": "text", "encode": {"enter": {"x": {"value": 20}, "y": {"value": 50}, "text": {"value": "m <s>struck</s>"},
"stroke": {"value": "white"}, "fill": {"value": "black"}, "tooltip": {"value": "tip <b>b</b>"}}}}]}`)
}

func TestMarkup(t *testing.T) {
	t.Parallel()
	svg := func(src []byte) string {
		c, report, err := zuzu.Parse(src, zuzu.WithStrict(true))
		if err != nil || len(report) != 0 {
			t.Fatalf("expected no issue, got %v and %v", report, err)
		}
		var b strings.Builder
		if _, err := c.SVG(t.Context(), &b); err != nil {
			t.Fatal(err)
		}
		return b.String()
	}
	on := svg(markupSpec(`"zuzu.markup": true`))
	for _, want := range []string{
		`<tspan font-weight="600">bold</tspan>`, `<tspan font-style="italic">ital</tspan>`, `text-decoration="underline">under<`,
		`text-decoration="line-through">struck<`, `font-size="9.167">2</tspan>`, "&lt;i&gt;", "<title>tip b</title>",
	} {
		if !strings.Contains(on, want) {
			t.Errorf("expected %s in the SVG", want)
		}
	}
	if n := strings.Count(on, ">struck<"); n != 2 {
		t.Errorf("expected the halo and the fill of a text with a stroke, got %d texts", n)
	}
	// Without the key, a tag is text.
	off := svg(markupSpec(``))
	if strings.Contains(off, "<tspan") || !strings.Contains(off, "T &lt;b&gt;bold&lt;/b&gt;") {
		t.Error("expected tags as text without zuzu.markup")
	}
}

func TestMarkupValue(t *testing.T) {
	t.Parallel()
	c, _, err := zuzu.Parse(markupSpec(`"zuzu.markup": "yes"`))
	if err != nil {
		t.Fatal(err)
	}
	var b strings.Builder
	report, err := c.SVG(t.Context(), &b)
	if err != nil || len(report) != 1 || !strings.Contains(report[0].Error(), "zuzu.markup") {
		t.Errorf("expected one issue of zuzu.markup, got %v and %v", report, err)
	}
}

// TestMarkupImage checks that the image draws each style: a chart differs
// from the same chart with that style alone taken out.
func TestMarkupImage(t *testing.T) {
	t.Parallel()
	draw := func(text string) *image.RGBA {
		src := `{"$schema": "https://vega.github.io/schema/vega/v5.json", "width": 90, "height": 30, "config": {"zuzu.markup": true},
"marks": [{"type": "text", "encode": {"enter": {"x": {"value": 5}, "y": {"value": 20}, "fontSize": {"value": 16}, "text": {"value": "` + text + `"}}}}]}`
		c, _, err := zuzu.Parse([]byte(src))
		if err != nil {
			t.Fatal(err)
		}
		img, _, err := c.Image(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		out := image.NewRGBA(img.Bounds())
		for y := range img.Bounds().Dy() {
			for x := range img.Bounds().Dx() {
				out.Set(x, y, img.At(x, y))
			}
		}
		return out
	}
	plain := draw("a text")
	for _, tag := range []string{"b", "i", "u", "s", "sub", "sup"} {
		if got := draw("a <" + tag + ">text</" + tag + ">"); string(got.Pix) == string(plain.Pix) {
			t.Errorf("the tag %s draws as plain text", tag)
		}
	}
}
