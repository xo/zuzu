package dataflow

import (
	"reflect"
	"testing"
)

// TestTurnHTMLRows checks that the rows of a title of HTML turn by -90
// degrees around the place of the title: a run moves and takes the angle,
// a rule turns its ends, a box swaps its width and its height, and the
// gradient of a box turns with it. An angle of 0 leaves the rows as they
// are.
func TestTurnHTMLRows(t *testing.T) {
	t.Parallel()
	rows := func() []Row {
		return []Row{
			{"kind": "htmlRun", "x": 13.0, "y": 21.0},
			{"kind": "htmlRule", "x": 10.0, "y": 25.0, "x2": 30.0, "y2": 25.0},
			{"kind": "htmlBox", "x": 10.0, "y": 20.0, "width": 40.0, "height": 10.0, "fill": map[string]any{
				"gradient": "linear", "x1": 0.0, "y1": 0.5, "x2": 1.0, "y2": 0.5,
			}},
			{"kind": "htmlDeco", "x": 12.0, "y": 28.0, "width": 6.0, "height": 1.0, "fill": "#000"},
			{"kind": "htmlBox", "x": 10.0, "y": 20.0, "width": 4.0, "height": 2.0, "fill": map[string]any{
				"gradient": "radial", "x1": 1.0, "y1": 0.5, "r1": 0.0, "x2": 0.5, "y2": 0.5, "r2": 0.75,
			}},
		}
	}
	same := rows()
	turnHTMLRows(same, 10, 20, 0)
	if !reflect.DeepEqual(same, rows()) {
		t.Errorf("an angle of 0 changed the rows to %v", same)
	}
	// A point 3 along the title and 1 across it moves 3 up and 1 to the
	// right, as a text with the angle -90 reads from the bottom to the top.
	got := rows()
	turnHTMLRows(got, 10, 20, -90)
	exp := []Row{
		{"kind": "htmlRun", "x": 11.0, "y": 17.0, "angle": -90.0},
		{"kind": "htmlRule", "x": 15.0, "y": 20.0, "x2": 15.0, "y2": 0.0},
		{"kind": "htmlBox", "x": 10.0, "y": -20.0, "width": 10.0, "height": 40.0, "fill": map[string]any{
			"gradient": "linear", "x1": 0.5, "y1": 1.0, "x2": 0.5, "y2": 0.0,
		}},
		{"kind": "htmlDeco", "x": 18.0, "y": 12.0, "width": 1.0, "height": 6.0, "fill": "#000"},
		// The focus of a radial gradient keeps a little off 0, which
		// reads as the center.
		{"kind": "htmlBox", "x": 10.0, "y": 16.0, "width": 2.0, "height": 4.0, "fill": map[string]any{
			"gradient": "radial", "x1": 0.5, "y1": 0.001, "r1": 0.0, "x2": 0.5, "y2": 0.5, "r2": 0.75,
		}},
	}
	for i := range exp {
		if !reflect.DeepEqual(got[i], exp[i]) {
			t.Errorf("row %d: expected %v, got %v", i, exp[i], got[i])
		}
	}
}
