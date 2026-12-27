package zuzu

import "testing"

// TestBareKeywords checks that a keyword without -beta reads as the one
// with it, as in Mermaid 13.
func TestBareKeywords(t *testing.T) {
	t.Parallel()
	tests := map[string]string{
		"agentflow":     " LR\n  a --> b\n",
		"architecture":  "\n  service a(server)[A]\n",
		"cynefin":       "\n  clear\n    \"One\"\n",
		"cynefin:":      "\n  clear\n    \"One\"\n",
		"radar":         "\n  axis a, b, c\n  curve x{1, 2, 3}\n",
		"radar:":        "\n  axis a, b, c\n  curve x{1, 2, 3}\n",
		"railroad":      "\n  a = terminal(\"b\") ;\n",
		"railroad-ebnf": "\n  a = \"b\" ;\n",
		"railroad-abnf": "\n  a = \"b\" ;\n",
		"railroad-peg":  "\n  a <- \"b\" ;\n",
		"swimlane":      " LR\n  subgraph s\n    a --> b\n  end\n",
		"treeView":      "\n  src\n    main.go\n",
		"usecase":       "\n  actor A\n  A --> B\n",
		"venn":          "\n  set A\n",
		"wardley":       "\n  component A [0.5, 0.5]\n",
	}
	for word, body := range tests {
		beta := word + "-beta"
		if word[len(word)-1] == ':' {
			beta = word[:len(word)-1] + "-beta:"
		}
		exp, _, err := svgOf(t, beta+body, true)
		if err != nil {
			t.Fatalf("%s: %v", beta, err)
		}
		if bare, _, err := svgOf(t, word+body, true); err != nil || bare != exp {
			t.Errorf("%s: expected the same drawing as %s, got: %v", word, beta, err)
		}
	}
}
