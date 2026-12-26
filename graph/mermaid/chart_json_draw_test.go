package mermaid_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// jsWant is what a fixture of a JSON diagram draws: its headers, its keys,
// its values, its folds, and the count of its boxes and of its lines.
type jsWant struct {
	heads, keys, values string
	folds, boxes        int
	edges, aliases      int
}

func TestJSONFixtures(t *testing.T) {
	t.Parallel()
	cases := map[string]jsWant{
		"01-object.mmd": {
			heads: "Book|author|tags",
			keys:  "0|1|author|awards|cover|first|inPrint|last|name|pages|price|sequel|tags",
			values: "#c2410c|412|9.50|Dune|Frank|Herbert|[ ]|[2 items]|desert|null|planet|true|" +
				"{2 keys}",
			boxes: 3, edges: 2,
		},
		"02-lists.mmd": {
			heads:  "books|shelves[0]|shelves[1]|sizes|sizes[0]|sizes[1]|staff",
			keys:   "0|0|0|1|1|1|2|books|city|deep|lead|row|row|shelves|sizes|staff",
			values: "1|10|2|20|Emma|Kim|Oslo|Ulysses|[2 items]|[2 items]|[2 items]|[3 items]|tall|true|{1 key}|{1 key}",
			boxes:  8, edges: 7,
		},
		"03-folds.mmd": {
			heads:  "Order|address|buyer|lines[0]|lines[1]",
			keys:   "address|buyer|id|lines|name|note|sku|zip",
			values: "0150|A-1042|Ann|Leave the parcel with the neighbor on the second floor|P-1|[2 items]|{1 key}|{2 keys}",
			folds:  1, boxes: 5, edges: 4,
		},
		"04-yaml.mmd": {
			heads:  "db|defaults|services|web",
			keys:   "config|config|db|defaults|motd|port|port|retries|services|size|web",
			values: "*defaults|*defaults|1e3|3|8080|8080 (*http)|Hello.  Bye.|{1 key}|{2 keys}|{2 keys}|{3 keys}",
			boxes:  5, edges: 4, aliases: 2,
		},
		"05-cycle.mmd": {
			heads:  "next[0]|next[1]|root|self",
			keys:   "again|back|name|next|root|self",
			values: "*root|*self|[2 items]|alpha|{1 key}|{2 keys}",
			boxes:  5, edges: 4, aliases: 2,
		},
	}
	files := fixtures(t, "json")
	if len(files) != len(cases) {
		t.Fatalf("%d fixtures and %d cases", len(files), len(cases))
	}
	for _, path := range files {
		t.Run(filepath.Base(path), func(t *testing.T) {
			t.Parallel()
			src, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			items, report, err := drawDiagram(t, string(src), true)
			if err != nil || len(report) != 0 {
				t.Fatalf("the report %v and the error %v", report, err)
			}
			texts := func(sets ...string) string {
				var out []string
				for _, set := range sets {
					for _, it := range drawnOf(items, set) {
						out = append(out, strings.ReplaceAll(it.text, "\u00a0", ""))
					}
				}
				slices.Sort(out)
				return strings.Join(out, "|")
			}
			// A paint of the source puts the marks of its rows in a set
			// with a number after its name.
			sets := func(name string) []string { return []string{name, name + "1", name + "2"} }
			count := func(name string) int {
				n := 0
				for _, set := range sets(name) {
					n += len(drawnOf(items, set))
				}
				return n
			}
			var values []string
			for _, tone := range []string{"text", "number", "boolean", "null", "muted"} {
				values = append(values, sets(tone+"Values")...)
			}
			got := jsWant{
				heads: texts(sets("headLabels")...), keys: texts(sets("keys")...), values: texts(values...),
				folds: count("marks"), boxes: count("boxes"), edges: count("edges"), aliases: count("aliases"),
			}
			if want := cases[filepath.Base(path)]; got != want {
				t.Errorf("expected\n%+v\ngot\n%+v", want, got)
			}
		})
	}
}
