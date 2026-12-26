package shape

import (
	"math"
	"strings"
	"testing"

	"github.com/xo/zuzu/scene"
	"github.com/xo/zuzu/text"
)

func TestReadMarkup(t *testing.T) {
	t.Parallel()
	tests := []struct {
		src, plain, again string
	}{
		{"plain a < b && c", "plain a < b && c", ""},
		{"a <b>b</b> c", "a b c", "a <b>b</b> c"},
		{"<b>a<i>b</b>c</i>", "abc", "<b>a</b><b><i>b</i></b><i>c</i>"},
		{"<u>open", "open", "<u>open</u>"},
		{"x</b> y", "x y", ""},
		{"H<sub>2</sub>O x<sup>2</sup>", "H2O x2", "H<sub>2</sub>O x<sup>2</sup>"},
		{"&lt;b> <s>&amp;lt;</s> <x>", "<b> &lt; <x>", "&lt;b> <s>&amp;lt;</s> <x>"},
		{"<b></b>", "", ""},
		{"<b class='x'>", "<b class='x'>", ""},
	}
	for _, test := range tests {
		plain, runs := ReadMarkup(test.src)
		if plain != test.plain {
			t.Errorf("%q: expected the text %q, got %q", test.src, test.plain, plain)
		}
		if got := WriteMarkup(runs); got != test.again {
			t.Errorf("%q: expected the markup %q, got %q", test.src, test.again, got)
		}
		if got, runs := ReadMarkup(EscapeMarkup(test.src)); got != test.src || runs != nil {
			t.Errorf("%q: escaped, it reads as %q %v", test.src, got, runs)
		}
	}
}

func TestLayRuns(t *testing.T) {
	t.Parallel()
	m := text.NewEstimate()
	it := &scene.Item{Text: scene.Lines{"a  <b>b</b> x<sup>2</sup> ", "<u>c</u>"}, FontSize: 12, FontWeight: "600"}
	SetMarkup(it)
	p := TextOf(it, m).Pieces
	if len(p) != 2 || len(p[0]) != 4 || !p[1][0].Underline {
		t.Fatalf("expected two lines, with four pieces and one, got %v", p)
	}
	x := 0.0
	for i, w := range []int{400, 600, 400, 400} {
		if p[0][i].Font.Weight != w || math.Abs(p[0][i].X-x) > 1e-9 {
			t.Errorf("piece %d: expected the weight %d at %v, got %+v", i, w, x, p[0][i])
		}
		x += p[0][i].W
	}
	if p[0][0].Text != "a " || p[0][3].Y >= 0 || p[0][3].Font.Size >= 12 {
		t.Errorf("expected one space after a, and a small 2 above the line, got %+v", p[0])
	}
	if p[1][0].Font.Weight != 400 {
		t.Errorf("expected a light second line, got %+v", p[1][0])
	}
}

func TestCutRuns(t *testing.T) {
	t.Parallel()
	m := text.NewEstimate()
	for _, dir := range []string{"ltr", "rtl"} {
		it := &scene.Item{Text: scene.Lines{"one <b>two three</b> four"}, Limit: 60, Dir: dir}
		SetMarkup(it)
		full := it.Text[0]
		Cut(it, m)
		if it.Text[0] == full || it.Limit != 0 {
			t.Errorf("%s: expected a cut text, got %q", dir, it.Text[0])
		}
		var joined strings.Builder
		for _, r := range it.Runs[0] {
			joined.WriteString(r.Text)
		}
		if joined.String() != it.Text[0] {
			t.Errorf("%s: the runs hold %q, and the text is %q", dir, joined.String(), it.Text[0])
		}
		if w := RunsWidth(it.Runs[0], text.Font{Size: 11, Weight: 400}, true, m); w > 60 || w < 40 {
			t.Errorf("%s: expected a width of at most 60, got %v", dir, w)
		}
	}
}
