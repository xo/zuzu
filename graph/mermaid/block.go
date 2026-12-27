package mermaid

import (
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/xo/zuzu/graph"
)

// Block is a diagram inside a node of a flowchart or of a state diagram of
// Mermaid 13 (D68):
//
//	mermaid login["Login flow"] {
//	  sequenceDiagram
//	    User->>Server: credentials
//	}
type Block struct {
	// ID is the id of the node.
	ID string
	// Title is the title of the node as the source gives it, or empty.
	Title string
	// N is the number of the line that opens the block.
	N int
	// Folded says that the node draws small, with its title and the name
	// of its kind. zuzu does not read the diagram inside it. Graph sets it.
	Folded bool

	// body holds the lines between the braces, without the indent that all
	// of them share. depth is the depth of the block, from 1.
	body  []string
	depth int
	host  *Diagram
}

// maxBlockDepth is the depth to which blocks nest, as in Mermaid 13.
const maxBlockDepth = 4

// blockRE matches the line that opens a block: its id and its title.
var blockRE = regexp.MustCompile(`^mermaid\s+([\p{L}\p{N}_][^\s"\[\](){}<>|;@&]*)\s*(?:\[\s*"([^"]*)"\s*\])?\s*\{$`)

// quotedRE matches a string in double quotes.
var quotedRE = regexp.MustCompile(`"[^"]*"`)

// takeBlocks takes the blocks out of the lines of a host, a flowchart or a
// state diagram. The line that opens a block stays, and the lines after it
// up to its closing brace become blank, so that the others keep their
// numbers. base is the number of lines of the source before the first.
func (d *Diagram) takeBlocks(lines []string, base int) error {
	at := kindLine(lines)
	if at < 0 {
		return nil
	}
	switch f := strings.Fields(lines[at]); strings.TrimSuffix(f[0], ";") {
	case "flowchart", "graph", "flowchart-elk", "stateDiagram", "stateDiagram-v2":
	default:
		return nil
	}
	for i := at + 1; i < len(lines); i++ {
		m := blockRE.FindStringSubmatch(strings.TrimSpace(lines[i]))
		if m == nil {
			continue
		}
		b := &Block{ID: m[1], Title: m[2], N: base + i + 1, depth: d.depth + 1, host: d}
		end := blockEnd(lines, i)
		if end < 0 {
			return fmt.Errorf("line %d: the diagram %s has no end brace: %w", b.N, b.ID, ErrSyntax)
		}
		if b.depth > maxBlockDepth {
			return fmt.Errorf("line %d: the diagram %s is more than %d levels deep: %w", b.N, b.ID, maxBlockDepth, ErrSyntax)
		}
		if slices.ContainsFunc(d.Blocks, func(o *Block) bool { return o.ID == b.ID }) {
			return fmt.Errorf("line %d: a second diagram %s: %w", b.N, b.ID, ErrSyntax)
		}
		b.body = dedent(lines[i+1 : end])
		for k := i + 1; k <= end; k++ {
			lines[k] = ""
		}
		d.Blocks = append(d.Blocks, b)
		i = end
	}
	return nil
}

// kindLine returns the index of the line of the kind of a source, after
// its comments and its directives, or -1 for none.
func kindLine(lines []string) int {
	for i := 0; i < len(lines); i++ {
		t := strings.TrimSpace(lines[i])
		if strings.HasPrefix(t, "%%{") {
			for i < len(lines) && !strings.Contains(lines[i], "}%%") {
				i++
			}
			continue
		}
		if t != "" && !strings.HasPrefix(t, "%%") {
			return i
		}
	}
	return -1
}

// blockEnd returns the index of the line that closes the block that opens
// at a line, or -1. As in Mermaid 13, a line that ends with { opens a
// level, and a line that starts with } closes one. A brace in a string or
// in a comment does not count.
func blockEnd(lines []string, open int) int {
	depth := 1
	for i := open + 1; i < len(lines); i++ {
		t := strings.TrimSpace(lines[i])
		if strings.HasPrefix(t, "%%") {
			continue
		}
		t = strings.TrimSpace(quotedRE.ReplaceAllString(t, `""`))
		if strings.HasPrefix(t, "}") {
			if depth--; depth == 0 {
				return i
			}
		}
		if strings.HasSuffix(t, "{") {
			depth++
		}
	}
	return -1
}

// dedent returns lines without the indent that all of them share, apart
// from the blank lines.
func dedent(lines []string) []string {
	shared, first := "", true
	for _, l := range lines {
		if strings.TrimSpace(l) == "" {
			continue
		}
		in := l[:len(l)-len(strings.TrimLeft(l, " \t"))]
		if first {
			shared, first = in, false
			continue
		}
		n := 0
		for n < len(shared) && n < len(in) && shared[n] == in[n] {
			n++
		}
		shared = shared[:n]
	}
	out := make([]string, len(lines))
	for i, l := range lines {
		out[i] = strings.TrimPrefix(l, shared)
	}
	return out
}

// Read reads the diagram of a block up to its kind. It takes the config of
// the host, and its own config changes only the sections of the diagrams,
// as in Mermaid 13. Each other key is a part that zuzu does not read. The
// theme is that of the host.
func (b *Block) Read() (*Diagram, error) {
	if b.kind() == "" {
		return nil, fmt.Errorf("line %d: the diagram %s has no kind: %w", b.N, b.ID, ErrSyntax)
	}
	d, err := read(slices.Clone(b.body), b.N, b.depth)
	if err != nil {
		return nil, err
	}
	d.Math, d.Emoji, d.Fonts, d.Now = b.host.Math, b.host.Emoji, b.host.Fonts, b.host.Now
	own := d.Config
	d.Config = cloneMap(b.host.inherit)
	// A section that no kind in the block reads stays with the host.
	reads := d.innerSections()
	for _, s := range ownSections(d.Kind) {
		reads[s] = true
	}
	for k, v := range d.Config {
		if _, ok := v.(map[string]any); ok && !reads[k] && k != "themeVariables" && k != "elk" {
			delete(d.Config, k)
		}
	}
	for _, k := range slices.Sorted(maps.Keys(own)) {
		sec, ok := own[k].(map[string]any)
		if !ok || k == "themeVariables" || k == "elk" {
			d.unread = append(d.unread, unread{b.N, fmt.Sprintf("the setting %s in the diagram %s, which takes it from the diagram around it", k, b.ID)})
			delete(own, k)
			continue
		}
		for _, name := range []string{"theme", "look", "layout"} {
			if _, ok := sec[name]; ok {
				d.unread = append(d.unread, unread{b.N, fmt.Sprintf("the setting %s.%s in the diagram %s, which takes it from the diagram around it", k, name, b.ID)})
				delete(sec, name)
			}
		}
	}
	merge(d.Config, own)
	// The theme and the look of the host win over those of the section of
	// the kind in the config of the host.
	section := themeSection(d.Kind)
	if section != themeSection(b.host.Kind) {
		if sec, ok := d.Config[section].(map[string]any); ok {
			delete(sec, "theme")
			delete(sec, "look")
		}
		if name := sourceTheme(b.host); name != "" {
			d.Config["theme"] = name
		}
		if sec, ok := b.host.Config[themeSection(b.host.Kind)].(map[string]any); ok && sec["look"] != nil {
			d.Config["look"] = sec["look"]
		}
	}
	d.share()
	return d, nil
}

// kind returns the first word of the diagram of a block, or empty.
func (b *Block) kind() string {
	i := frontMatter(b.body)
	if i < len(b.body) && strings.TrimSpace(b.body[i]) == "---" {
		for i++; i < len(b.body) && strings.TrimSpace(b.body[i]) != "---"; i++ {
		}
		i++
	}
	if i >= len(b.body) {
		return ""
	}
	at := kindLine(b.body[i:])
	if at < 0 {
		return ""
	}
	return strings.TrimSuffix(strings.Fields(b.body[i+at])[0], ";")
}

// share keeps the config of a host for its blocks, and takes out of the
// config of the host the sections that only the kinds of its blocks read,
// so that the host does not report them.
func (d *Diagram) share() {
	if len(d.Blocks) == 0 {
		return
	}
	d.inherit = cloneMap(d.Config)
	own := ownSections(d.Kind)
	for s := range d.innerSections() {
		if !slices.Contains(own, s) {
			delete(d.Config, s)
		}
	}
}

// innerSections returns the sections of the config that the kinds of the
// blocks of a diagram read, and those of the blocks in them. A block that
// does not read gives none.
func (d *Diagram) innerSections() map[string]bool {
	out := map[string]bool{}
	for _, b := range d.Blocks {
		for _, s := range ownSections(b.kind()) {
			out[s] = true
		}
		if in, err := read(slices.Clone(b.body), b.N, b.depth); err == nil {
			maps.Copy(out, in.innerSections())
		}
	}
	return out
}

// ownSections returns the names of the section of the config of a kind.
func ownSections(kind string) []string {
	return []string{themeSection(kind), configSection(kind)}
}

// cloneMap copies a config with the maps in it.
func cloneMap(m map[string]any) map[string]any {
	out := make(map[string]any, len(m))
	for k, v := range m {
		if c, ok := v.(map[string]any); ok {
			v = cloneMap(c)
		}
		out[k] = v
	}
	return out
}

// draw makes a node draw a block, open or folded. The node keeps its
// styles. A node to which the source gives a label or a shape of its own is
// an error, because the id of a block is unique.
func (b *Block) draw(n *graph.Node, shape string) error {
	if n.Label != b.ID && n.Label != "" || n.Shape != shape || n.Media != nil || len(n.Fields) > 0 {
		return fmt.Errorf("line %d: the diagram %s and a node with the same id: %w", b.N, b.ID, ErrSyntax)
	}
	title := b.host.labels().label(`"` + b.Title + `"`)
	n.Shape = "rounded"
	if b.Folded {
		if title == "" {
			title = b.ID
		}
		n.Label = title
		n.Fields, n.Stack = []graph.Field{{Text: title}, {Text: b.kind()}}, true
		return nil
	}
	n.Label, n.NoLabel, n.Media = title, title == "", &graph.Media{Diagram: b.ID}
	return nil
}
