package mermaid

import (
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

// jsYAML reads the document of a YAML diagram: block and flow maps and
// lists, plain and quoted scalars, block scalars, comments, anchors and
// aliases. A tag, a second document and a key after ? are errors. The
// reader takes one line at a time. When a line holds a value inside
// another one, such as "- a: 1", it blanks the part that it read, and
// reads the rest at its new indent.
type jsYAML struct {
	c       *chart
	lines   []string
	first   int
	i       int
	anchors map[string]*jsNode
}

// The scalars of YAML that are a number, a boolean or null, and the name
// of an anchor.
var (
	yamlNumberRE = regexp.MustCompile(`^(?:[-+]?(?:0b[01]+|0x[0-9a-fA-F]+|0o[0-7]+|(?:\d+(?:\.\d*)?|\.\d+)(?:[eE][-+]?\d+)?|\.(?:inf|Inf|INF))|\.(?:nan|NaN|NAN))$`)
	yamlBoolRE   = regexp.MustCompile(`^(?:true|True|TRUE|false|False|FALSE)$`)
	yamlNullRE   = regexp.MustCompile(`^(?:|~|null|Null|NULL)$`)
	yamlNameRE   = regexp.MustCompile(`^[^\s,\[\]{}]+`)
)

// yaml reads the statements and the document of a YAML diagram.
func (j *jsDiagram) yaml() error {
	c := j.c
	start, err := j.statements(1)
	if err != nil {
		return err
	}
	y := &jsYAML{c: c, first: c.d.N + start, anchors: map[string]*jsNode{}}
	y.lines = append(y.lines, c.d.body[start:]...)
	if y.next() && yamlMark(y.lines[y.i]) == "---" {
		y.i++
	}
	if !y.next() || yamlMark(y.lines[y.i]) != "" {
		c.line = min(y.first+y.i, c.d.N+len(c.d.body)-1)
		return c.errorf("%s with no value", c.d.Kind)
	}
	j.root = &jsNode{}
	if err := y.node(j.root, -1, 0); err != nil {
		return err
	}
	if !y.next() {
		return nil
	}
	switch yamlMark(y.lines[y.i]) {
	case "---":
		return y.errorf("a second document of YAML")
	case "...":
		y.i++
		if !y.next() {
			return nil
		}
	}
	return y.errorf("%q after the document of YAML", strings.TrimSpace(y.lines[y.i]))
}

// yamlMark returns the mark --- or ... that a line holds, or empty.
func yamlMark(l string) string {
	if t := yamlComment(strings.TrimSpace(l)); t == "---" || t == "..." {
		return t
	}
	return ""
}

// errorf returns an error at the current line.
func (y *jsYAML) errorf(format string, args ...any) error {
	y.c.line = y.first + min(y.i, len(y.lines)-1)
	return y.c.errorf(format, args...)
}

// next moves to the next line that is not blank or a comment, and reports
// whether there is one.
func (y *jsYAML) next() bool {
	for ; y.i < len(y.lines); y.i++ {
		if t := strings.TrimSpace(y.lines[y.i]); t != "" && !strings.HasPrefix(t, "#") {
			return true
		}
	}
	return false
}

// at returns the indent and the text of the current line.
func (y *jsYAML) at() (int, string) {
	l := y.lines[y.i]
	return yamlIndent(l), strings.TrimSpace(l)
}

// blank replaces the first n bytes of the text of the current line with
// spaces.
func (y *jsYAML) blank(n int) {
	l := y.lines[y.i]
	in := yamlIndent(l)
	y.lines[y.i] = strings.Repeat(" ", in+utf8.RuneCountInString(l[in:in+n])) + l[in+n:]
}

// ends reports whether the current line has no text left, and then moves
// to the next line.
func (y *jsYAML) ends() bool {
	if t := strings.TrimSpace(y.lines[y.i]); t != "" && !strings.HasPrefix(t, "#") {
		return false
	}
	y.i++
	return true
}

// inside reports whether the current line is inside the value of a parent
// at an indent. The mark of a document ends every value.
func (y *jsYAML) inside(parent int) bool {
	return y.next() && yamlIndent(y.lines[y.i]) > parent && yamlMark(y.lines[y.i]) == ""
}

// node reads the value at the current line into n: a list, a map or a
// scalar. parent is the indent of the value that holds it.
func (y *jsYAML) node(n *jsNode, parent, depth int) error {
	if depth > jsMaxDepth {
		return y.errorf("a value deeper than %d", jsMaxDepth)
	}
	in, t := y.at()
	if strings.HasPrefix(y.lines[y.i][in:], "\t") {
		return y.errorf("a tab in the indent of YAML")
	}
	switch {
	case yamlItem(t):
		return y.list(n, in, depth)
	case t == "?" || strings.HasPrefix(t, "? "):
		return y.errorf("a key of YAML after ?")
	}
	if _, _, ok, err := y.key(t); err != nil {
		return err
	} else if ok {
		return y.dict(n, in, depth)
	}
	return y.value(n, parent, depth)
}

// under reads the value on the lines under a key or a hyphen into n, or
// null when there is none.
func (y *jsYAML) under(n *jsNode, parent, depth int) error {
	if !y.inside(parent) {
		n.kind, n.text = jsNull, "null"
		return nil
	}
	return y.node(n, parent, depth)
}

// list reads a list whose hyphens are at an indent.
func (y *jsYAML) list(n *jsNode, in, depth int) error {
	n.kind = jsArray
	for y.inside(in - 1) {
		at, t := y.at()
		if at != in {
			return y.errorf("the indent of %q", t)
		}
		if !yamlItem(t) {
			// The list ends at a key with its indent.
			return nil
		}
		it := &jsNode{}
		n.items = append(n.items, it)
		y.blank(1)
		read := y.node
		if y.ends() {
			read = y.under
		}
		if err := read(it, in, depth+1); err != nil {
			return err
		}
	}
	return nil
}

// dict reads a map whose keys are at an indent.
func (y *jsYAML) dict(n *jsNode, in, depth int) error {
	n.kind = jsObject
	for y.inside(in - 1) {
		at, t := y.at()
		if at != in {
			return y.errorf("the indent of %q", t)
		}
		k, size, ok, err := y.key(t)
		if err != nil {
			return err
		}
		if !ok {
			return y.errorf("%q, which is not a key of YAML", t)
		}
		it := &jsNode{}
		n.keys, n.items = append(n.keys, k), append(n.items, it)
		y.blank(size)
		if !y.ends() {
			err = y.value(it, in, depth+1)
		} else {
			err = y.member(it, in, depth+1)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// member reads the value on the lines under a key at an indent. A list
// under a key can have the indent of the key.
func (y *jsYAML) member(n *jsNode, in, depth int) error {
	if y.inside(in - 1) {
		if at, t := y.at(); at == in && yamlItem(t) {
			return y.list(n, in, depth)
		}
	}
	return y.under(n, in, depth)
}

// key reads the key at the start of a text, and returns it with the bytes
// up to and with its colon. It reports whether the text starts with a key.
func (y *jsYAML) key(t string) (string, int, bool, error) {
	if t[0] == '"' || t[0] == '\'' {
		n := yamlQuoteLen(t)
		if n < 0 {
			return "", 0, false, nil
		}
		rest := strings.TrimLeft(t[n:], " \t")
		if rest != ":" && !strings.HasPrefix(rest, ": ") && !strings.HasPrefix(rest, ":\t") {
			return "", 0, false, nil
		}
		s, err := y.unquote(t[:n])
		return s, len(t) - len(rest) + 1, true, err
	}
	if strings.ContainsRune("[{|>*!%@`", rune(t[0])) {
		return "", 0, false, nil
	}
	cut := yamlComment(t)
	k, _, ok := yamlKey(cut)
	if !ok {
		return "", 0, false, nil
	}
	size := strings.Index(t[len(k):], ":") + len(k) + 1
	if k == "" || k[0] == '&' && strings.ContainsAny(k, " \t") {
		return "", 0, false, y.errorf("the key %q of YAML", k)
	}
	if k[0] == '&' {
		return "", 0, false, nil
	}
	return k, size, true, nil
}

// value reads the value that starts at the text of the current line into
// n: an anchor and its value, an alias, a block scalar, a flow value, or a
// quoted or a plain scalar. parent is the indent of its key or its hyphen.
func (y *jsYAML) value(n *jsNode, parent, depth int) error {
	_, t := y.at()
	switch t[0] {
	case '&':
		name := yamlNameRE.FindString(t[1:])
		if name == "" {
			return y.errorf("an anchor of YAML with no name")
		}
		y.anchors[name] = n
		y.blank(1 + len(name))
		if y.ends() {
			if parent < 0 {
				return y.under(n, parent, depth)
			}
			return y.member(n, parent, depth)
		}
		if _, t := y.at(); t[0] == '&' || t[0] == '*' {
			return y.errorf("%q after an anchor of YAML", t)
		}
		return y.value(n, parent, depth)
	case '|', '>':
		t = strings.TrimSpace(t)
		if !yamlBlockHeader(t) {
			return y.errorf("the block %q of YAML", t)
		}
		end := y.i + 1
		for end < len(y.lines) && (strings.TrimSpace(y.lines[end]) == "" || yamlIndent(y.lines[end]) > parent && (parent >= 0 || yamlMark(y.lines[end]) == "")) {
			end++
		}
		n.kind, n.text = jsString, strings.TrimSuffix(yamlBlock(t, max(parent, 0), y.lines[y.i+1:end]), "\n")
		y.i = end
		return nil
	case '[', '{', '*', '"', '\'':
		f := &yamlFlow{y: y, s: t + "\n" + strings.Join(y.lines[y.i+1:], "\n")}
		start := y.i
		if err := f.value(n, depth); err != nil {
			y.i = start + strings.Count(f.s[:min(f.i, len(f.s))], "\n")
			return err
		}
		y.i = start + strings.Count(f.s[:f.i], "\n")
		rest, _, _ := strings.Cut(f.s[f.i:], "\n")
		if strings.TrimSpace(rest) != "" && !yamlCommentRE.MatchString(rest) {
			return y.errorf("%q after a value of YAML", strings.TrimSpace(rest))
		}
		y.i++
		return nil
	}
	return y.plain(n, t, parent)
}

// yamlCommentRE matches a comment after a value.
var yamlCommentRE = regexp.MustCompile(`^\s+#`)

// plain reads a plain scalar, which goes on in the lines under it that
// have a larger indent than its parent, up to a comment.
func (y *jsYAML) plain(n *jsNode, t string, parent int) error {
	if err := y.plainStart(t); err != nil {
		return err
	}
	s := yamlComment(t)
	check := func(s string) error {
		if _, _, ok := yamlKey(s); ok {
			return y.errorf("a key of YAML in the text %q", s)
		}
		return nil
	}
	if err := check(s); err != nil {
		return err
	}
	whole := s == t
	var b strings.Builder
	b.WriteString(s)
	y.i++
	blanks := 0
	for k := y.i; whole && k < len(y.lines); k++ {
		l := strings.TrimSpace(y.lines[k])
		if l == "" {
			blanks++
			continue
		}
		if l[0] == '#' || yamlIndent(y.lines[k]) <= parent || yamlMark(y.lines[k]) != "" {
			break
		}
		y.i = k
		cut := yamlComment(l)
		if err := check(cut); err != nil {
			return err
		}
		if blanks > 0 {
			b.WriteString(strings.Repeat("\n", blanks))
		} else {
			b.WriteByte(' ')
		}
		b.WriteString(cut)
		blanks, whole = 0, cut == l
		y.i = k + 1
	}
	n.scalar(b.String())
	return nil
}

// plainStart reports an error for a text that cannot start a plain scalar.
func (y *jsYAML) plainStart(t string) error {
	switch {
	case t[0] == '!':
		return y.errorf("the tag %q of YAML", yamlNameRE.FindString(t))
	case strings.ContainsRune("%@`,]}", rune(t[0])), yamlItem(t), t == "?", strings.HasPrefix(t, "? "):
		return y.errorf("%q, which is not a value of YAML", t)
	}
	return nil
}

// scalar reads a plain scalar: null, a boolean or a number, which draws as
// the source writes it, or a string.
func (n *jsNode) scalar(s string) {
	switch {
	case yamlNullRE.MatchString(s):
		n.kind, n.text = jsNull, "null"
	case yamlBoolRE.MatchString(s):
		n.kind, n.text = jsBool, strings.ToLower(s)
	case yamlNumberRE.MatchString(s):
		n.kind, n.text = jsNumber, s
	default:
		n.kind, n.text = jsString, s
	}
}

// yamlQuoteLen returns the length of the quoted scalar at the start of a
// text, with its quotes, or -1 when it does not end.
func yamlQuoteLen(s string) int {
	q := s[0]
	for i := 1; i < len(s); i++ {
		switch {
		case q == '"' && s[i] == '\\':
			i++
		case q == '\'' && s[i] == '\'' && i+1 < len(s) && s[i+1] == '\'':
			i++
		case s[i] == q:
			return i + 1
		}
	}
	return -1
}

// yamlEscapes are the escapes of one letter of a double quoted scalar, and
// yamlHex the escapes with a number of digits of hex after them.
var (
	yamlEscapes = map[byte]string{
		'0': "\x00", 'a': "\a", 'b': "\b", 't': "\t", 'n': "\n", 'v': "\v", 'f': "\f", 'r': "\r", 'e': "\x1b",
		' ': " ", '"': `"`, '/': "/", '\\': `\`, 'N': "\u0085", '_': "\u00a0", 'L': "\u2028", 'P': "\u2029", '\t': "\t",
	}
	yamlHex = map[byte]int{'x': 2, 'u': 4, 'U': 8}
)

// unquote returns the text of a quoted scalar. The lines of a scalar on
// more than one line join with a space, and a blank line is a new line.
func (y *jsYAML) unquote(s string) (string, error) {
	q, s := s[0], s[1:len(s)-1]
	if strings.Contains(s, "\n") {
		lines := strings.Split(s, "\n")
		for i, l := range lines {
			if i > 0 {
				l = strings.TrimLeft(l, " \t")
			}
			if i < len(lines)-1 {
				l = strings.TrimRight(l, " \t")
			}
			lines[i] = l
		}
		var b strings.Builder
		b.WriteString(lines[0])
		blanks := 0
		for i, l := range lines[1:] {
			switch {
			case l == "" && i < len(lines)-2:
				blanks++
				continue
			case blanks > 0:
				b.WriteString(strings.Repeat("\n", blanks))
			case q == '"' && strings.HasSuffix(lines[i], `\`):
				// A backslash at the end of a line joins the lines with
				// no space. The loop below drops it.
				b.WriteByte('\n')
			default:
				b.WriteByte(' ')
			}
			blanks = 0
			b.WriteString(l)
		}
		s = b.String()
	}
	if q == '\'' {
		return strings.ReplaceAll(s, "''", "'"), nil
	}
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] != '\\' {
			b.WriteByte(s[i])
			continue
		}
		i++
		if i == len(s) {
			break
		}
		if s[i] == '\n' {
			continue
		}
		if e, ok := yamlEscapes[s[i]]; ok {
			b.WriteString(e)
			continue
		}
		n := yamlHex[s[i]]
		if n > 0 && i+n < len(s) {
			if v, err := strconv.ParseUint(s[i+1:i+1+n], 16, 32); err == nil && v <= utf8.MaxRune {
				b.WriteRune(rune(v))
				i += n
				continue
			}
		}
		_, size := utf8.DecodeRuneInString(s[i:])
		return "", y.errorf("the escape %q of YAML", s[i-1:i+size])
	}
	return b.String(), nil
}

// yamlFlow reads a value of YAML that does not read by its indent: a list
// in brackets, a map in braces, an alias or a quoted scalar.
type yamlFlow struct {
	y *jsYAML
	s string
	i int
}

// space moves over spaces, new lines and comments.
func (f *yamlFlow) space() {
	for f.i < len(f.s) {
		switch ch := f.s[f.i]; {
		case ch == ' ' || ch == '\t' || ch == '\n':
			f.i++
		case ch == '#' && (f.i == 0 || strings.ContainsRune(" \t\n", rune(f.s[f.i-1]))):
			for f.i < len(f.s) && f.s[f.i] != '\n' {
				f.i++
			}
		default:
			return
		}
	}
}

// value reads a value into n.
func (f *yamlFlow) value(n *jsNode, depth int) error {
	if depth > jsMaxDepth {
		return f.y.errorf("a value deeper than %d", jsMaxDepth)
	}
	f.space()
	if f.i >= len(f.s) {
		return f.errorf("a list or a map of YAML with no end")
	}
	switch ch := f.s[f.i]; ch {
	case '[', '{':
		return f.items(n, ch, depth)
	case '&':
		name := yamlNameRE.FindString(f.s[f.i+1:])
		if name == "" {
			return f.errorf("an anchor of YAML with no name")
		}
		f.y.anchors[name] = n
		f.i += 1 + len(name)
		return f.value(n, depth)
	case '*':
		name := yamlNameRE.FindString(f.s[f.i+1:])
		target := f.y.anchors[name]
		if target == nil {
			return f.errorf("the alias *%s, which no anchor before it names", name)
		}
		if target == n {
			return f.errorf("the alias *%s after an anchor of YAML", name)
		}
		n.kind, n.text, n.target = jsAlias, name, target
		f.i += 1 + len(name)
		return nil
	case '"', '\'':
		// A text in quotes is on one line, as in JSON. Only a block has
		// lines of its own.
		s, err := f.quoted()
		n.kind, n.text = jsString, jsOneLine(s)
		return err
	}
	s, err := f.word()
	if err != nil {
		return err
	}
	n.scalar(s)
	return nil
}

// quoted reads a quoted scalar.
func (f *yamlFlow) quoted() (string, error) {
	size := yamlQuoteLen(f.s[f.i:])
	if size < 0 {
		return "", f.errorf("a quoted text of YAML with no end")
	}
	s, err := f.y.unquote(f.s[f.i : f.i+size])
	f.i += size
	return s, err
}

// word reads a plain scalar in brackets or braces. It ends at a comma, at a
// bracket, at a colon with a space after it, and at a comment.
func (f *yamlFlow) word() (string, error) {
	start := f.i
	for ; f.i < len(f.s); f.i++ {
		ch := f.s[f.i]
		if strings.IndexByte(",[]{}", ch) >= 0 || ch == '#' && f.i > start && strings.IndexByte(" \t\n", f.s[f.i-1]) >= 0 ||
			ch == ':' && (f.i+1 == len(f.s) || strings.IndexByte(" \t\n,[]{}", f.s[f.i+1]) >= 0) {
			break
		}
	}
	s := strings.Join(strings.Fields(f.s[start:f.i]), " ")
	if s == "" {
		return "", nil
	}
	return s, f.y.plainStart(s)
}

// items reads a list in brackets or a map in braces.
func (f *yamlFlow) items(n *jsNode, open byte, depth int) error {
	n.kind = jsArray
	end := byte(']')
	if open == '{' {
		n.kind, end = jsObject, '}'
	}
	f.i++
	for {
		f.space()
		if f.i >= len(f.s) {
			return f.errorf("a list or a map of YAML with no end")
		}
		if f.s[f.i] == end {
			f.i++
			return nil
		}
		if f.s[f.i] == ',' {
			return f.errorf("a comma of YAML with no value before it")
		}
		it := &jsNode{}
		if open == '[' {
			if err := f.value(it, depth+1); err != nil {
				return err
			}
			if err := f.pair(it, depth); err != nil {
				return err
			}
		} else {
			k, err := f.key()
			if err != nil {
				return err
			}
			n.keys = append(n.keys, k)
			if err := f.member(it, depth); err != nil {
				return err
			}
		}
		n.items = append(n.items, it)
		f.space()
		switch {
		case f.i < len(f.s) && f.s[f.i] == ',':
			f.i++
		case f.i < len(f.s) && f.s[f.i] != end:
			return f.errorf("%q in a list or a map of YAML", string(f.s[f.i]))
		}
	}
}

// key reads a key of a map in braces.
func (f *yamlFlow) key() (string, error) {
	if ch := f.s[f.i]; ch == '"' || ch == '\'' {
		return f.quoted()
	}
	s, err := f.word()
	if err == nil && s == "" {
		return "", f.errorf("a key of YAML with no text")
	}
	return s, err
}

// member reads the colon and the value after a key in braces. A key with
// no colon has the value null.
func (f *yamlFlow) member(n *jsNode, depth int) error {
	n.kind, n.text = jsNull, "null"
	f.space()
	if f.i >= len(f.s) || f.s[f.i] != ':' {
		return nil
	}
	f.i++
	f.space()
	if f.i < len(f.s) && strings.IndexByte(",}]", f.s[f.i]) >= 0 {
		return nil
	}
	return f.value(n, depth+1)
}

// pair turns an item of a list into a map with one key when a colon comes
// after it, as in [a: 1].
func (f *yamlFlow) pair(n *jsNode, depth int) error {
	at := f.i
	f.space()
	if f.i >= len(f.s) || f.s[f.i] != ':' {
		f.i = at
		return nil
	}
	if n.kind == jsObject || n.kind == jsArray || n.kind == jsAlias {
		return f.errorf("a key of YAML that is not a text")
	}
	it := &jsNode{}
	k := n.text
	*n = jsNode{kind: jsObject, keys: []string{k}, items: []*jsNode{it}}
	return f.member(it, depth+1)
}

// errorf returns an error at the place of the reader. The value of the
// document adds the lines that the reader passed.
func (f *yamlFlow) errorf(format string, args ...any) error {
	at := f.y.i
	f.y.i += strings.Count(f.s[:min(f.i, len(f.s))], "\n")
	err := f.y.errorf(format, args...)
	f.y.i = at
	return err
}
