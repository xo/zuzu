package zuzu

import (
	"bytes"
	"errors"
	"image/color"
	"math/rand/v2"
	"strings"
	"testing"

	"github.com/xo/zuzu/graph/mermaid"
	"github.com/xo/zuzu/scene"
	"github.com/xo/zuzu/text/excalifont"
	"github.com/xo/zuzu/text/serif"
	"github.com/xo/zuzu/theme"
	"github.com/xo/zuzu/vega"
)

// innerSource is a flowchart with a diagram inside a node, and one inside
// that (D68).
const innerSource = `flowchart LR
  user[User] --> checkout
  mermaid checkout["Checkout"] {
    flowchart TB
      cart[Cart] --> pay
      mermaid pay["Payment"] {
        sequenceDiagram
          Shop->>Bank: charge
      }
  }
  checkout --> done
  mermaid done {
    pie
      "a" : 1
      "b" : 2
  }
`

// innerSVG draws a source or a spec as SVG.
func innerSVG(t *testing.T, src []byte, opts ...RenderOption) string {
	t.Helper()
	c, report, err := Parse(src, WithStrict(true))
	if err != nil {
		t.Fatalf("parsing: %v (%v)", err, report)
	}
	var b bytes.Buffer
	if report, err = c.SVG(t.Context(), &b, opts...); err != nil || len(report) > 0 {
		t.Fatalf("drawing: %v (%v)", err, report)
	}
	return b.String()
}

// sceneTexts returns the lines of every text of a mark.
func sceneTexts(m *scene.Mark) []string {
	var out []string
	for i := range m.Items {
		out = append(out, m.Items[i].Text...)
		for j := range m.Items[i].Items {
			out = append(out, sceneTexts(&m.Items[i].Items[j])...)
		}
	}
	return out
}

// TestANodeHoldsAWholeDiagram draws diagrams inside nodes, and checks that
// the spec holds all of them: a render of the spec that a caller saves and
// reads again gives the same bytes.
func TestANodeHoldsAWholeDiagram(t *testing.T) {
	t.Parallel()
	c, _, err := Parse([]byte(innerSource), WithStrict(true))
	if err != nil {
		t.Fatal(err)
	}
	s, _, err := c.Render(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	got := strings.Join(sceneTexts(&s.Root), "|")
	for _, want := range []string{"User", "Checkout", "Cart", "Payment", "Shop", "Bank", "charge", "33%"} {
		if !strings.Contains(got, want) {
			t.Errorf("the scene has no text %q: %s", want, got)
		}
	}
	if strings.Contains(got, "done") {
		t.Errorf("a diagram with no title draws its id: %s", got)
	}
	spec, err := vega.Write(c.Spec())
	if err != nil {
		t.Fatal(err)
	}
	if a, b := innerSVG(t, []byte(innerSource)), innerSVG(t, spec); a != b {
		t.Error("the saved spec draws in another way")
	}
	if a, b := innerSVG(t, []byte(innerSource)), innerSVG(t, []byte(innerSource)); a != b {
		t.Error("two renders differ")
	}
}

// TestAnInnerDiagramTakesTheLook checks that the fonts, the mode, the look
// and the background of a render reach a diagram inside a node.
func TestAnInnerDiagramTakesTheLook(t *testing.T) {
	t.Parallel()
	src := []byte(innerSource)
	plain := innerSVG(t, src)
	light, dark := theme.New(theme.Light, theme.Zuzu), theme.New(theme.Dark, theme.Zuzu)
	if got := innerSVG(t, src, WithMode(theme.Dark)); strings.Contains(got, light.Text) || !strings.Contains(got, dark.Text) {
		t.Error("a color of the light mode draws in the dark mode")
	}
	if got := innerSVG(t, append([]byte("---\nconfig:\n  theme: dark\n---\n"), src...)); strings.Contains(got, light.Text) {
		t.Error("the theme of the source does not reach the inner diagram")
	}
	if got := innerSVG(t, src, WithFont(serif.Font())); got == plain || strings.Contains(got, `font-family="IBM Plex Sans"`) {
		t.Error("the font of the render does not reach the inner diagram")
	}
	if got := innerSVG(t, src, WithLook(theme.LookExcalidraw), WithLookFont(theme.LookExcalidraw, excalifont.Font())); got == plain {
		t.Error("the look does not change the drawing")
	}
	// The panel keeps the background of the theme under a transparent one.
	if got := innerSVG(t, src, WithBackground(color.Transparent)); !strings.Contains(got, `fill="`+light.Background+`"`) {
		t.Error("the panel has no background")
	}
	fixed := WithRandom(func() rand.Source { return rand.NewPCG(1, 2) })
	if a, b := innerSVG(t, src, fixed), innerSVG(t, src, fixed); a != b {
		t.Error("two renders with the same random numbers differ")
	}
	c, _, err := Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := c.Image(t.Context()); err != nil {
		t.Error(err)
	}
	s, _, err := c.Render(t.Context(), WithSize(400, 0))
	if err != nil || s.Width != 400 {
		t.Errorf("the drawing is %v wide, not 400: %v", s.Width, err)
	}
	// The rows of the caller go to the outer spec, not to a dataset of the
	// same name in the inner one.
	if _, _, err := c.Render(t.Context(), WithValues("nodes", []map[string]any{{"key": "x", "label": "x", "lines": []any{"x"}, "shape": "rect"}}), WithValues("edges", nil)); err != nil {
		t.Error(err)
	}
}

// TestAnInnerDiagramFindsItsErrors checks that an error or an issue inside
// a node gives the line of the whole source.
func TestAnInnerDiagramFindsItsErrors(t *testing.T) {
	t.Parallel()
	deep := "flowchart LR\n" + strings.Repeat("mermaid x {\nflowchart LR\n", 5) + "a\n" + strings.Repeat("}\n", 5)
	for _, tt := range []struct{ name, src, want string }{
		{"a mistake", "flowchart LR\n  A --> b\n\n  mermaid b {\n\n    flowchart LR\n      x -->\n  }\n", "line 7:"},
		{"a mistake two levels deep", "flowchart LR\nmermaid b {\nstateDiagram-v2\nmermaid c {\n%% note\nstateDiagram-v2\n a b c\n}\n}\n", "line 7:"},
		{"no end", "flowchart LR\n  A\n  mermaid b {\n    pie\n", "line 3:"},
		{"no kind", "flowchart LR\n  mermaid b {\n   %% nothing\n  }\n", "line 2:"},
		{"another kind", "flowchart LR\n  mermaid b {\n    nothing at all\n  }\n", "unsupported kind"},
		{"too deep", deep, "line 10:"},
		{"the same id", "flowchart LR\n  mermaid b {\n pie\n \"a\" : 1\n}\nmermaid b {\npie\n\"a\" : 1\n}\n", "line 6:"},
		{"a node with a label", "flowchart LR\n  mermaid b {\n pie\n \"a\" : 1\n}\nb[Text]\n", "line 2:"},
		{"a subgraph", "flowchart LR\n  subgraph b\n c\n end\n  mermaid b {\n pie\n \"a\" : 1\n}\n", "line 5:"},
		{"a composite state", "stateDiagram-v2\n  state b {\n c\n }\n  mermaid b {\n pie\n \"a\" : 1\n}\n", "line 5:"},
		{"a choice", "stateDiagram-v2\n  mermaid b {\n pie\n \"a\" : 1\n}\nstate b <<choice>>\n", "line 2:"},
		{"a described state", "stateDiagram-v2\n  mermaid b {\n pie\n \"a\" : 1\n}\nb : text\n", "line 2:"},
		{"a fold of a state", "stateDiagram-v2\n  a --> b\n  b@{ view: collapsed }\n", "line 3:"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			_, _, err := Parse([]byte(tt.src))
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("the error is %v, not with %q", err, tt.want)
			}
			if !errors.Is(err, mermaid.ErrSyntax) && !errors.Is(err, mermaid.ErrKind) {
				t.Errorf("%v is not an error of Mermaid", err)
			}
		})
	}
	_, report, err := Parse([]byte("flowchart LR\n  mermaid b {\n    flowchart LR\n      x@{ shape: nope }\n  }\n"))
	if err != nil || len(report) != 1 || report[0].Path != "line 4" {
		t.Errorf("the report is %v: %v", report, err)
	}
}

// TestAWordMermaidStaysANode checks that a node with the id mermaid draws
// as before.
func TestAWordMermaidStaysANode(t *testing.T) {
	t.Parallel()
	for _, src := range []string{
		"flowchart LR\n  mermaid\n", "flowchart LR\n  mermaid[\"T\"]\n", "flowchart LR\n  mermaid --> B\n", "stateDiagram-v2\n  mermaid --> B\n",
	} {
		if got := innerSVG(t, []byte(src)); strings.Contains(got, "zuzu.diagram") {
			t.Errorf("%q holds a diagram", src)
		}
	}
}

// TestAFoldedDiagramDoesNotRead checks that a folded diagram draws its
// title and its kind, and that zuzu reads nothing inside it.
func TestAFoldedDiagramDoesNotRead(t *testing.T) {
	t.Parallel()
	for _, src := range []string{
		"flowchart LR\n  A --> b\n  mermaid b[\"The title\"] {\n    ---\n    title: x\n    ---\n    notAKind\n      ->> not a message\n  }\n  b@{ view: collapsed }\n",
		"stateDiagram-v2\n  b@{ view: collapsed }\n  A --> b\n  mermaid b[\"The title\"] {\n    notAKind\n      ->> not a message\n  }\n",
	} {
		c, _, err := Parse([]byte(src), WithStrict(true))
		if err != nil {
			t.Fatal(err)
		}
		s, _, err := c.Render(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		if got := strings.Join(sceneTexts(&s.Root), "|"); !strings.Contains(got, "The title") || !strings.Contains(got, "notAKind") || strings.Contains(got, "message") {
			t.Errorf("the folded diagram draws %s", got)
		}
		if _, ok := c.Spec().Config[theme.ConfigDiagrams]; ok {
			t.Error("the spec holds the folded diagram")
		}
	}
}

// TestAnInnerDiagramTakesTheConfig checks that a diagram inside a node
// takes the config around it, changes the sections of the diagrams, and
// changes nothing else.
func TestAnInnerDiagramTakesTheConfig(t *testing.T) {
	t.Parallel()
	count := func(src string) int {
		c, _, err := Parse([]byte(src), WithStrict(true))
		if err != nil {
			t.Fatal(err)
		}
		s, _, err := c.Render(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		n := 0
		for _, l := range sceneTexts(&s.Root) {
			if strings.Contains(l, "Ann") {
				n++
			}
		}
		return n
	}
	host := "---\nconfig:\n  json:\n    collapseDepth: %\n---\nflowchart LR\n  mermaid b {\n"
	body := "    json\n    {\n      \"a\": {\n        \"b\": \"Ann\"\n      }\n    }\n  }\n"
	own := "    ---\n    config:\n      json:\n        collapseDepth: %\n    ---\n"
	set := func(s, v string) string { return strings.ReplaceAll(s, "%", v) }
	if n := count(set(host, "0") + body); n != 0 {
		t.Errorf("with the setting of the host, Ann draws %d times, not folded", n)
	}
	if n := count(set(host, "0") + set(own, "1") + body); n != 1 {
		t.Errorf("with a setting of its own, Ann draws %d times, not once", n)
	}
	if n := count("flowchart LR\n  mermaid b {\n    %%{init: {\"json\": {\"collapseDepth\": 0}}}%%\n" + body); n != 0 {
		t.Errorf("with a directive of its own, Ann draws %d times, not folded", n)
	}
	// Neither diagram reports the section of the other.
	innerSVG(t, []byte("---\nconfig:\n  flowchart:\n    curve: linear\n  json:\n    collapseDepth: 3\n---\nstateDiagram-v2\n  mermaid a {\n    flowchart LR\n      x --> y\n      mermaid b {\n"+body+"  }\n"))
	src := "flowchart LR\n  A\n  mermaid b {\n    ---\n    config:\n      theme: dark\n      look: handDrawn\n      json:\n        theme: forest\n    ---\n" + body
	c, report, err := Parse([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	if len(report) != 3 || report[0].Path != "line 3" {
		t.Errorf("the report is %v, not three issues at line 3", report)
	}
	var b bytes.Buffer
	if _, err := c.SVG(t.Context(), &b); err != nil {
		t.Fatal(err)
	}
	if b.String() != innerSVG(t, []byte("flowchart LR\n  A\n  mermaid b {\n"+body)) {
		t.Error("the theme or the look of the inner diagram changes the drawing")
	}
}

// TestZuzuDiagramsReadsOnlySpecs checks the config zuzu.diagrams of a spec
// that a caller writes.
func TestZuzuDiagramsReadsOnlySpecs(t *testing.T) {
	t.Parallel()
	head := `{"$schema": "https://vega.github.io/schema/vega/v5.json", "config": {"zuzu.diagrams": %}, "data": [{"name": "t", "values": [{"diagram": "a"}], "transform": [{"type": "zuzu.diagram"}]}]}`
	for name, v := range map[string]string{
		"a list": `[]`, "a wrong spec": `{"a": 1}`, "a missing diagram": `{}`,
		"too deep": strings.Repeat(`{"a": {"config": {"zuzu.diagrams": `, 5) + `{}` + strings.Repeat(`}}}`, 5),
	} {
		c, _, err := Parse([]byte(strings.ReplaceAll(head, "%", v)))
		if err == nil {
			_, _, err = c.Render(t.Context())
		}
		if err == nil {
			t.Errorf("%s is not an error", name)
		}
	}
}
