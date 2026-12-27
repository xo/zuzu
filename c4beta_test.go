package zuzu

import (
	"math"
	"testing"

	"github.com/xo/zuzu/expr"
)

// TestStyledLabelPlace checks that a label in more than one style sits in
// the body of its shape, as a label in one style does.
func TestStyledLabelPlace(t *testing.T) {
	t.Parallel()
	rows := layoutRows(t, "flowchart LR\n  a[(\"`one **two**`\")]\n")
	node, run := rows["node a"], rows["htmlRun a"]
	if node == nil || run == nil {
		t.Fatalf("expected a node and a run, got %v", rows)
	}
	if ty := expr.Number(node["textY"]); ty == expr.Number(node["y"]) || math.Abs(expr.Number(run["y"])-ty) > 6 {
		t.Errorf("expected the run near the middle of the body %v, got %v", ty, run["y"])
	}
}

// TestC4BetaLegend checks the rows of the legend under a diagram.
func TestC4BetaLegend(t *testing.T) {
	t.Parallel()
	c, _, err := Parse([]byte("c4-beta\nperson a \"A\"\nsoftwareSystem b \"B\" :::external\na --> b\n"), WithStrict(true))
	if err != nil {
		t.Fatal(err)
	}
	v, _, err := c.NewView(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	rows, err := v.Data("layout")
	if err != nil {
		t.Fatal(err)
	}
	var labels []any
	low, prev := 0.0, 0.0
	for _, r := range rows {
		switch r["kind"] {
		case "node":
			low = math.Max(low, expr.Number(r["y"])+expr.Number(r["height"])/2)
		case "legendTitle", "legend":
			labels = append(labels, r["label"])
			y := expr.Number(r["textY"])
			if y <= low || y <= prev {
				t.Errorf("expected the row %v under the diagram and the row before it, got %v", r["label"], y)
			}
			prev = y
		}
	}
	if len(labels) != 3 || labels[0] != "Legend" || labels[1] != "Person" || labels[2] != "External Software System" {
		t.Errorf("expected a title and two rows, got %v", labels)
	}
}
