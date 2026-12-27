package dataflow

import "fmt"

// DiagramEnv is an Env that gives the size of the whole diagrams inside
// the nodes of a diagram (D68). The transform zuzu.diagram needs it.
type DiagramEnv interface {
	// Diagram returns the width and the height of the drawing of a diagram
	// by its key, or false for a key that the spec does not hold.
	Diagram(key string) (float64, float64, bool)
}

// diagramOf gives each row with a key in its field diagram the size of the
// drawing of that diagram, in the fields mediaWidth and mediaHeight, which
// the layout reads.
func diagramOf(p *params, rows []Row) ([]Row, error) {
	env, _ := p.env.(DiagramEnv)
	out := make([]Row, 0, len(rows))
	for _, r := range rows {
		o := clone(r)
		out = append(out, o)
		key := strOf(r["diagram"])
		if key == "" {
			continue
		}
		if env == nil {
			return nil, fmt.Errorf("the diagram %q: %w", key, ErrParam)
		}
		w, h, ok := env.Diagram(key)
		if !ok {
			return nil, fmt.Errorf("the diagram %q, which zuzu.diagrams does not hold: %w", key, ErrParam)
		}
		// A diagram that draws nothing still has a panel.
		o["mediaWidth"], o["mediaHeight"] = max(w, 1), max(h, 1)
	}
	return out, nil
}
