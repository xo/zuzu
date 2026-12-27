package zuzu

import (
	"strings"
	"testing"
)

// TestMarkdownAlwaysOn checks the setting markdownAlwaysOn of Mermaid 13:
// at the top of the config, in the section of the kind, which wins, and its
// default in a kind that reads markdown in every label and in one that does
// not.
func TestMarkdownAlwaysOn(t *testing.T) {
	t.Parallel()
	const (
		flow  = "flowchart LR\n  a[\"x **y**\"] -->|\"x **y**\"| b\n"
		pie   = "pie\n  \"x **y**\" : 1\n"
		state = "stateDiagram-v2\n  a : x **y**\n"
		c4    = "c4-beta\nperson a \"x **y**\"\n"
	)
	tests := []struct {
		name, config, body string
		read               bool
	}{
		{"flowchart, default", "", flow, false},
		{"flowchart, on", "  markdownAlwaysOn: true\n", flow, true},
		{"flowchart, section on", "  flowchart:\n    markdownAlwaysOn: true\n", flow, true},
		{"flowchart, section off", "  markdownAlwaysOn: true\n  flowchart:\n    markdownAlwaysOn: false\n", flow, false},
		{"pie, on", "  markdownAlwaysOn: true\n", pie, true},
		{"pie, section on", "  pie:\n    markdownAlwaysOn: true\n", pie, true},
		{"state, default", "", state, true},
		{"state, off", "  markdownAlwaysOn: false\n", state, false},
		{"state, section off", "  state:\n    markdownAlwaysOn: false\n", state, false},
		{"state, section on", "  markdownAlwaysOn: false\n  state:\n    markdownAlwaysOn: true\n", state, true},
		{"c4-beta, on", "  c4beta:\n    markdownAlwaysOn: true\n", c4, true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			src := test.body
			if test.config != "" {
				src = "---\nconfig:\n" + test.config + "---\n" + src
			}
			out, report, err := svgOf(t, src, true)
			if err != nil || len(report) > 0 {
				t.Fatalf("expected no issue, got: %v %v", err, report)
			}
			if stars := strings.Contains(out, "**"); stars == test.read {
				t.Errorf("expected the marks to read: %t, got stars: %t", test.read, stars)
			}
		})
	}
	if _, report, err := svgOf(t, "---\nconfig:\n  markdownAlwaysOn: maybe\n---\n"+flow, false); err != nil || len(report) == 0 {
		t.Errorf("expected an issue for a value that is not true or false, got: %v %v", report, err)
	}
}
