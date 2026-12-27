package mermaid

import (
	"cmp"
	"maps"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/xo/zuzu/graph"
	"github.com/xo/zuzu/text"
)

// The sizes of the look of zuzu in a JSON diagram, in pixels.
const (
	// jsPadX and jsPadY are the spaces around the text of a row, jsHeadY
	// the space over and under a header, and jsGap the space between a key
	// and its value.
	jsPadX  = 9.0
	jsPadY  = 4.5
	jsHeadY = 5.5
	jsGap   = 14.0
	// jsRadius is the radius of the corners of a box, and jsPort of the
	// dot of a row that leads to a box.
	jsRadius = 6.0
	jsPort   = 3.0
	// jsSwatch is the side of the square of a color, and jsSwatchGap the
	// space after it.
	jsSwatch    = 9.0
	jsSwatchGap = 5.0
	// jsSibling is the space between two boxes side by side.
	jsSibling = 16.0
	// jsTurn is the space between a box and the first line across a gap
	// between two ranks, and jsTrack between two lines.
	jsTurn  = 18.0
	jsTrack = 7.0
	// jsClear is the space between a box and a line that goes by it.
	jsClear = 8.0
	// jsEntry is the space between the line of a key and the line of an
	// alias where they meet a box.
	jsEntry = 7.0
)

// jsFoldMark is the mark of a value that is folded.
const jsFoldMark = "•••"

// The tones of a value, which are also the styles of its text.
const (
	jsToneText   = "text"
	jsToneNumber = "number"
	jsToneBool   = "boolean"
	jsToneNull   = "null"
	jsToneMuted  = "muted"
)

// The fonts of a JSON diagram.
var (
	jsFont     = text.Font{Family: text.Family, Size: 11, Weight: 400}
	jsHeadFont = text.Font{Family: text.Family, Size: 11, Weight: boldWeight}
)

// jsColorRE matches a value that is a color, which has a swatch.
var jsColorRE = regexp.MustCompile(`^#(?:[0-9a-fA-F]{3}|[0-9a-fA-F]{6})$`)

// jsStyled returns a font with the size, the weight and the slant of the
// styles of the source. A later style wins.
func jsStyled(f text.Font, paints ...map[string]any) text.Font {
	for _, p := range paints {
		if v, ok := p["fontSize"].(float64); ok && v > 0 {
			f.Size = v
		}
		if w, ok := p["fontWeight"].(string); ok {
			f.Weight = min(text.Weight(w), boldWeight)
		}
		if v, ok := p["fontStyle"].(string); ok {
			f.Italic = v == "italic"
		}
	}
	return f
}

// jsRow is a row of a box: a key and a value. y is the top of the row in
// its box.
type jsRow struct {
	n     *jsNode
	key   string
	keyed bool
	font  text.Font
	lines []string
	tone  string
	mark  bool
	color string
	y, h  float64
	// kids are the boxes that the row leads to.
	kids []*jsBox
	// alias reports whether the row leads to the boxes of the target of
	// an alias.
	alias bool
	// p is the place of the port of the row across the ranks.
	p float64
}

// jsBox is a box of a JSON diagram, for an object or an array. A place
// along the ranks is its rank, and a place across them is at.
type jsBox struct {
	n      *jsNode
	head   string
	font   text.Font
	folded bool
	depth  int
	rows   []*jsRow
	w, h   float64
	headH  float64
	keyW   float64
	// before and after are the spaces beside the box for the lines that go
	// down from its sides, when the ranks go down.
	before, after float64
	at            float64
	order         []*jsBox
	x, y          float64
}

// jsPoint is a point: a place along the ranks and a place across them.
type jsPoint struct{ along, across float64 }

// jsLine is a line of the drawing.
type jsLine struct {
	pts   []jsPoint
	alias bool
}

// jsLayout lays out a JSON diagram as a tree of boxes in ranks, one rank
// for each depth. It works along and across the ranks, and turns the
// result into the direction of the diagram at the end.
type jsLayout struct {
	j     *jsDiagram
	m     text.Measurer
	down  bool
	flip  bool
	ranks [][]*jsBox
	// boxes are the boxes that an alias of a value leads to.
	boxes  map[*jsNode][]*jsBox
	start  []float64
	size   []float64
	lines  []jsLine
	limit  float64
	rows   map[string][]any
	length float64
}

// newJSLayout lays out a JSON diagram.
func newJSLayout(j *jsDiagram) *jsLayout {
	l := &jsLayout{
		j: j, m: j.c.d.estimate(), boxes: map[*jsNode][]*jsBox{}, rows: map[string][]any{},
		limit: scaleWrap("json", "", j.maxWidth),
		down:  j.direction == "TB" || j.direction == "BT",
		flip:  j.direction == "BT" || j.direction == "RL",
	}
	root := l.box(j.root, "$", j.c.d.labels().styledLine(j.c.d.Title), 0, false)
	l.measure()
	l.place(root)
	l.settle(root, 0)
	l.route()
	l.write()
	return l
}

// box builds the box of a value and the boxes under it. name is the name
// of the value in the headers of its items, and head its header. open
// reports whether a fold keeps the box and what is under it open.
func (l *jsLayout) box(n *jsNode, name, head string, depth int, open bool) *jsBox {
	b := &jsBox{n: n, head: head, font: jsStyled(jsHeadFont, n.paint), depth: depth}
	l.add(b)
	if !n.holds() {
		r := &jsRow{n: n, font: jsStyled(jsFont, n.paint)}
		l.value(r)
		b.rows = []*jsRow{r}
		return b
	}
	for i, it := range n.items {
		r := &jsRow{n: it, key: strconv.Itoa(i), keyed: true, font: jsStyled(jsFont, n.paint)}
		if !it.holds() {
			// The style of an object or an array is of its box, and not
			// of its row.
			r.font = jsStyled(r.font, it.paint)
		}
		own, childHead := r.key, name+"["+r.key+"]"
		if n.kind == jsObject {
			r.key = plain(jsOneLine(n.keys[i]))
			if r.key == "" {
				r.key = `""`
			}
			own, childHead = r.key, r.key
		}
		b.rows = append(b.rows, r)
		l.value(r)
		switch {
		case !it.holds():
		case it.fans():
			l.fan(r, own, depth+1, open || it.open)
		case l.hidden(it, depth+1, open):
			r.mark = true
		default:
			r.kids = []*jsBox{l.box(it, own, childHead, depth+1, open || it.open)}
		}
	}
	return b
}

// fan builds the boxes of the items of an array with no box of its own. An
// item that a statement folds has a box with only its header. When
// json.collapseDepth folds every item, the row of the array has the mark
// in their place.
func (l *jsLayout) fan(r *jsRow, name string, depth int, open bool) {
	r.mark = r.n.folded || !slices.ContainsFunc(r.n.items, func(it *jsNode) bool {
		return it.folded || !l.hidden(it, depth, open)
	})
	if r.mark {
		return
	}
	for i, it := range r.n.items {
		index := strconv.Itoa(i)
		head := name + "[" + index + "]"
		if l.hidden(it, depth, open) {
			b := &jsBox{n: it, head: head, font: jsStyled(jsHeadFont, it.paint), depth: depth, folded: true}
			l.add(b)
			r.kids = append(r.kids, b)
		} else {
			r.kids = append(r.kids, l.box(it, index, head, depth, open || it.open))
		}
		l.boxes[r.n] = append(l.boxes[r.n], r.kids[i])
	}
}

// add puts a box in its rank.
func (l *jsLayout) add(b *jsBox) {
	for len(l.ranks) <= b.depth {
		l.ranks = append(l.ranks, nil)
	}
	l.ranks[b.depth] = append(l.ranks[b.depth], b)
	l.boxes[b.n] = append(l.boxes[b.n], b)
}

// hidden reports whether the box of a value at a depth is folded.
func (l *jsLayout) hidden(n *jsNode, depth int, open bool) bool {
	return n.folded || !n.open && !open && l.j.depth >= 0 && depth > l.j.depth
}

// value sets the text and the tone of the value of a row.
func (l *jsLayout) value(r *jsRow) {
	n, suffix := r.n, ""
	if n.kind == jsAlias {
		suffix = "*" + n.text
		if n.target.holds() {
			r.lines, r.tone, r.alias = []string{plain(suffix)}, jsToneMuted, true
			return
		}
		n, suffix = n.target, " ("+suffix+")"
	}
	switch n.kind {
	case jsObject, jsArray:
		r.lines, r.tone = []string{n.summary() + suffix}, jsToneMuted
		return
	case jsNull:
		r.tone = jsToneNull
	case jsBool:
		r.tone = jsToneBool
	case jsNumber:
		r.tone = jsToneNumber
	default:
		r.tone = jsToneText
		if jsColorRE.MatchString(n.text) {
			r.color = n.text
		}
	}
	r.lines = jsWrap(plain(n.text+suffix), r.font, l.limit, l.m)
}

// jsWrap returns the lines of a value, no wider than limit. A word wider
// than a line breaks between two characters.
func jsWrap(s string, f text.Font, limit float64, m text.Measurer) []string {
	var out []string
	for part := range strings.SplitSeq(strings.ReplaceAll(s, "\t", "    "), "\n") {
		if part == "" {
			// A line with no character has no height in a text of SVG.
			part = "\u00a0"
		}
		if m.Width(f, part) <= limit {
			out = append(out, keepSpaces(part))
			continue
		}
		line := ""
		for word := range strings.SplitSeq(part, " ") {
			if next := line + " " + word; line != "" && m.Width(f, next) <= limit {
				line = next
				continue
			}
			if line != "" {
				out = append(out, keepSpaces(line))
			}
			line = word
			for m.Width(f, line) > limit {
				n := jsFit(line, f, limit, m)
				if n == len(line) {
					break
				}
				out = append(out, line[:n])
				line = line[n:]
			}
		}
		out = append(out, keepSpaces(line))
	}
	return out
}

// jsFit returns the length in bytes of the longest start of a word that is
// no wider than limit, and at least one character.
func jsFit(s string, f text.Font, limit float64, m text.Measurer) int {
	_, lo := utf8.DecodeRuneInString(s)
	ends := make([]int, 0, len(s))
	for i := range s {
		if i > lo {
			ends = append(ends, i)
		}
	}
	// The width grows with the length, so the search halves the ends.
	k, _ := slices.BinarySearchFunc(ends, limit, func(end int, limit float64) int {
		if m.Width(f, s[:end]) <= limit {
			return -1
		}
		return 1
	})
	if k == 0 {
		return lo
	}
	return ends[k-1]
}

// measure sets the size of each box and of its rows.
func (l *jsLayout) measure() {
	for _, rank := range l.ranks {
		for _, b := range rank {
			if b.head != "" {
				b.headH = lh(b.font) + 2*jsHeadY
				b.w = l.m.Width(b.font, b.head) + 2*jsPadX
				if b.folded {
					b.w += jsGap/2 + l.m.Width(b.font, jsFoldMark)
				}
			}
			y, valueW := b.headH, 0.0
			for _, r := range b.rows {
				if r.keyed {
					b.keyW = max(b.keyW, l.m.Width(r.font, r.key)+jsGap)
				}
				w := 0.0
				for _, t := range r.lines {
					w = max(w, l.m.Width(r.font, t))
				}
				if r.color != "" {
					w += jsSwatch + jsSwatchGap
				}
				if r.mark {
					w += jsGap/2 + l.m.Width(r.font, jsFoldMark)
				}
				valueW = max(valueW, w)
				r.y, r.h = y, float64(len(r.lines))*lh(r.font)+2*jsPadY
				y += r.h
			}
			b.h = y
			if len(b.rows) > 0 {
				b.w = max(b.w, b.keyW+valueW+2*jsPadX)
			}
			b.w = math.Ceil(b.w)
		}
	}
}

// sizes returns the size of a box along the ranks and across them.
func (l *jsLayout) sizes(b *jsBox) (along, across float64) {
	if l.down {
		return b.h, b.w
	}
	return b.w, b.h
}

// entry returns the place across the ranks where the line of a key meets a
// box, from the start of the box: the middle of its header, or of its top.
func (l *jsLayout) entry(b *jsBox) float64 {
	if l.down {
		return b.w / 2
	}
	if b.headH > 0 {
		return b.headH / 2
	}
	return b.rows[0].h / 2
}

// span is the part of a rank that a tree takes across the ranks.
type span struct{ lo, hi float64 }

// place lays out the tree under a box, and returns the part of each rank
// that it takes, from the start of the box. The place at of each box
// under it is from the start of its parent. The trees of two children move
// as close as the boxes in each rank allow, in the order of the children.
func (l *jsLayout) place(b *jsBox) []span {
	kids := map[*jsBox][]span{}
	for _, r := range b.rows {
		for _, k := range r.kids {
			kids[k] = l.place(k)
		}
	}
	l.ports(b, kids)
	var tree []span
	for i, k := range b.order {
		own := kids[k]
		if i > 0 {
			shift := math.Inf(-1)
			for d := range min(len(tree), len(own)) {
				shift = max(shift, tree[d].hi+jsSibling-own[d].lo)
			}
			k.at = shift
		}
		for d, s := range own {
			s = span{s.lo + k.at, s.hi + k.at}
			if d < len(tree) {
				tree[d] = span{min(tree[d].lo, s.lo), max(tree[d].hi, s.hi)}
			} else {
				tree = append(tree, s)
			}
		}
	}
	_, across := l.sizes(b)
	if len(b.order) > 0 {
		// The middle of the ports is across from the middle of the
		// children, so the line to a single child is straight.
		first, last := b.order[0], b.order[len(b.order)-1]
		mid := (first.at + l.entry(first) + last.at + l.entry(last)) / 2
		want := across / 2
		if !l.down {
			lo, hi := math.Inf(1), math.Inf(-1)
			for _, r := range b.rows {
				if len(r.kids) > 0 {
					lo, hi = min(lo, r.p), max(hi, r.p)
				}
			}
			want = (lo + hi) / 2
		}
		for _, k := range b.order {
			k.at += want - mid
		}
		for d := range tree {
			tree[d] = span{tree[d].lo + want - mid, tree[d].hi + want - mid}
		}
	}
	return append([]span{{-b.before, across + b.after}}, tree...)
}

// ports sets the place of the port of each row and the order of the
// children of a box. When the ranks go across, a port is at the right or
// the left of its row, and the children keep the order of the rows. When
// they go down or up, a line leaves the left or the right side of its row
// and goes along the box, and the row that is further from the children
// leads to a child further out, so that no two lines cross.
func (l *jsLayout) ports(b *jsBox, kids map[*jsBox][]span) {
	if !l.down {
		for _, r := range b.rows {
			r.p = r.y + r.h/2
			b.order = append(b.order, r.kids...)
		}
		return
	}
	var lead []*jsRow
	var widths []float64
	total := 0.0
	for _, r := range b.rows {
		if len(r.kids) == 0 {
			continue
		}
		w := 0.0
		for _, k := range r.kids {
			lo, hi := math.Inf(1), math.Inf(-1)
			for _, s := range kids[k] {
				lo, hi = min(lo, s.lo), max(hi, s.hi)
			}
			w += hi - lo + jsSibling
		}
		lead, widths, total = append(lead, r), append(widths, w), total+w
	}
	// The first rows go to the left, up to the half of the width.
	split, best, sum := 0, math.Inf(1), 0.0
	for i := range len(lead) - 1 {
		sum += widths[i]
		if d := math.Abs(total - 2*sum); d < best {
			split, best = i+1, d
		}
	}
	left := slices.Clone(lead[:split])
	var right []*jsRow
	for _, r := range b.rows {
		if (len(r.kids) > 0 || l.leads(r)) && !slices.Contains(left, r) {
			right = append(right, r)
		}
	}
	if l.flip {
		slices.Reverse(left)
	} else {
		slices.Reverse(right)
	}
	for i, r := range left {
		r.p = -float64(len(left)-i) * jsTrack
		b.order = append(b.order, r.kids...)
	}
	for i, r := range right {
		r.p = b.w + float64(i+1)*jsTrack
		b.order = append(b.order, r.kids...)
	}
	b.before, b.after = float64(len(left))*jsTrack, float64(len(right))*jsTrack
}

// leads reports whether a row is an alias to a value with a box.
func (l *jsLayout) leads(r *jsRow) bool {
	return r.alias && len(l.boxes[r.n.target]) > 0
}

// settle turns the place of each box from its parent into a place in the
// drawing.
func (l *jsLayout) settle(b *jsBox, from float64) {
	b.at += from
	for _, k := range b.order {
		l.settle(k, b.at)
	}
}

// jsLink is a line from a port to the boxes on one side of it, in the gap
// after a rank.
type jsLink struct {
	from  float64
	to    []float64
	lo    float64
	hi    float64
	track int
}

// tracks gives each link of a gap between two ranks a line across it, so
// that no two of them cross. The links are in the order of their ports,
// which is the order of their boxes. Of the links that go to lower places,
// a later one that overlaps an earlier one turns after it, and of the links
// that go to higher places an earlier one does. It returns the number of
// lines.
func tracks(up, down []*jsLink) int {
	// Two lines in one place that are nearer than near look like one.
	const near = 2.0
	n := 0
	slices.Reverse(down)
	for _, links := range [][]*jsLink{up, down} {
		for i, a := range links {
			for _, b := range links[:i] {
				if a.lo <= b.hi+near && b.lo <= a.hi+near {
					a.track = max(a.track, b.track+1)
				}
			}
			n = max(n, a.track+1)
		}
	}
	return n
}

// jsPassage is a line of an alias that goes by the boxes of some ranks.
type jsPassage struct {
	first, last int
	at          float64
}

// jsReach is an alias of a row to one box.
type jsReach struct {
	b, to *jsBox
	r     *jsRow
	exit  int
	pass  float64
}

// route sets the place of each rank, and draws the line from each row to
// its boxes. The line of an alias has a line across each gap for itself.
// It goes through the gap after its rank, by the boxes of the ranks
// between it and the box that it leads to, and through the gap before that
// box.
func (l *jsLayout) route() {
	// gap i is before rank i, so the last gap is after the last rank.
	count := make([]int, len(l.ranks)+1)
	type tree struct {
		b     *jsBox
		r     *jsRow
		links []*jsLink
	}
	var trees []tree
	var reaches []*jsReach
	for d, rank := range l.ranks {
		var up, down []*jsLink
		slices.SortStableFunc(rank, func(a, b *jsBox) int { return cmp.Compare(a.at, b.at) })
		for _, b := range rank {
			rows := slices.Clone(b.rows)
			slices.SortStableFunc(rows, func(a, b *jsRow) int { return cmp.Compare(a.p, b.p) })
			for _, r := range rows {
				r.p += b.at
				if l.leads(r) {
					for _, to := range l.boxes[r.n.target] {
						reaches = append(reaches, &jsReach{b: b, to: to, r: r})
					}
				}
				low, high := &jsLink{from: r.p, lo: r.p, hi: r.p}, &jsLink{from: r.p, lo: r.p, hi: r.p}
				for _, k := range r.kids {
					e := k.at + l.entry(k)
					a := high
					if e < r.p {
						a = low
					}
					a.to, a.lo, a.hi = append(a.to, e), min(a.lo, e), max(a.hi, e)
				}
				t := tree{b: b, r: r}
				if len(low.to) > 0 {
					up, t.links = append(up, low), append(t.links, low)
				}
				if len(high.to) > 0 {
					if high.hi > high.lo {
						down = append(down, high)
					}
					t.links = append(t.links, high)
				}
				if len(t.links) > 0 {
					trees = append(trees, t)
				}
			}
		}
		count[d+1] = tracks(up, down)
	}
	var used []jsPassage
	enter := map[*jsBox]int{}
	for _, a := range reaches {
		if a.to.depth != a.b.depth+1 {
			a.exit = count[a.b.depth+1]
			count[a.b.depth+1]++
			p := jsPassage{first: a.b.depth + 1, last: a.to.depth - 1}
			if a.to.depth <= a.b.depth {
				p.first, p.last = a.to.depth, a.b.depth
			}
			p.at = l.passage(p, a.r.p, l.aliasEntry(a.to), used)
			a.pass, used = p.at, append(used, p)
		}
	}
	for _, a := range reaches {
		if _, ok := enter[a.to]; !ok {
			enter[a.to] = count[a.to.depth]
			count[a.to.depth]++
		}
	}
	// A gap holds its lines. The gap before the first rank and the gap
	// after the last one take no space when no line goes there.
	l.start, l.size = make([]float64, len(l.ranks)), make([]float64, len(l.ranks))
	gaps := make([]float64, len(count))
	pos := 0.0
	for d := range count {
		gaps[d] = pos
		if d > 0 && d < len(l.ranks) || count[d] > 0 {
			pos += 2*jsTurn + float64(max(count[d]-1, 0))*jsTrack
		}
		if d == len(l.ranks) {
			break
		}
		l.start[d] = pos
		for _, b := range l.ranks[d] {
			along, _ := l.sizes(b)
			l.size[d] = max(l.size[d], along)
		}
		pos += l.size[d]
	}
	l.length = pos
	line := func(gap, track int) float64 { return gaps[gap] + jsTurn + float64(track)*jsTrack }
	for _, t := range trees {
		from := l.port(t.b, t.r)
		for _, k := range t.links {
			turn := line(t.b.depth+1, k.track)
			for _, e := range k.to {
				l.line(false, append(slices.Clone(from), jsPoint{turn, k.from}, jsPoint{turn, e}, jsPoint{l.start[t.b.depth+1], e}))
			}
		}
	}
	// The lines of the aliases of one box join in the last gap, and go
	// on as one line. So no dash draws over another one.
	joins := map[*jsBox][]jsLine{}
	var targets []*jsBox
	for _, a := range reaches {
		pts, across := l.port(a.b, a.r), a.r.p
		if a.to.depth != a.b.depth+1 {
			exit := line(a.b.depth+1, a.exit)
			pts = append(pts, jsPoint{exit, across}, jsPoint{exit, a.pass})
			across = a.pass
		}
		if joins[a.to] == nil {
			targets = append(targets, a.to)
		}
		joins[a.to] = append(joins[a.to], jsLine{pts: append(pts, jsPoint{line(a.to.depth, enter[a.to]), across})})
	}
	for _, to := range targets {
		l.join(joins[to], jsPoint{line(to.depth, enter[to]), l.aliasEntry(to)}, l.start[to.depth])
	}
}

// join adds the lines of the aliases of one box. Each line ends on the last
// line across the gap before the box. The line that is furthest on each
// side goes on to turn, and the first of the two goes on to the box, which
// starts at the place end.
func (l *jsLayout) join(lines []jsLine, turn jsPoint, end float64) {
	last := func(i int) float64 { return lines[i].pts[len(lines[i].pts)-1].across }
	low, high := -1, -1
	for i := range lines {
		switch at := last(i); {
		case at <= turn.across && (low < 0 || at < last(low)):
			low = i
		case at > turn.across && (high < 0 || at > last(high)):
			high = i
		}
	}
	for i, ln := range lines {
		if i == low || i == high {
			ln.pts = append(ln.pts, turn)
		}
		if i == low || low < 0 && i == high {
			ln.pts = append(ln.pts, jsPoint{end, turn.across})
		}
		l.line(true, ln.pts)
	}
}

// aliasEntry returns the place across the ranks where the line of an alias
// meets a box, beside the line of its key.
func (l *jsLayout) aliasEntry(b *jsBox) float64 {
	return b.at + l.entry(b) + jsEntry
}

// port returns the start of a line at the side of a row of a box. When the
// ranks go down, the line leaves the side first and then turns down.
func (l *jsLayout) port(b *jsBox, r *jsRow) []jsPoint {
	start := l.start[b.depth]
	if !l.down {
		return []jsPoint{{start + b.w, b.at + r.y + r.h/2}}
	}
	y := r.y + r.h/2
	if l.flip {
		y = b.h - y
	}
	side := b.at
	if r.p > b.at {
		side += b.w
	}
	return []jsPoint{{start + y, side}, {start + y, r.p}}
}

// passage returns the place across the ranks at which a line goes by the
// boxes of its ranks with the least way from one place to another. It
// keeps clear of the boxes and of the other lines.
func (l *jsLayout) passage(p jsPassage, from, to float64, used []jsPassage) float64 {
	if p.first > p.last {
		return from
	}
	var shut []span
	for d := p.first; d <= p.last; d++ {
		for _, b := range l.ranks[d] {
			_, across := l.sizes(b)
			shut = append(shut, span{b.at - b.before - jsClear, b.at + across + b.after + jsClear})
		}
	}
	for _, u := range used {
		if u.first <= p.last && p.first <= u.last {
			shut = append(shut, span{u.at - jsTrack, u.at + jsTrack})
		}
	}
	// The parts of the ranks that are shut join, in order, and the line
	// goes at an end of one of them, or straight from one end.
	slices.SortFunc(shut, func(a, b span) int { return cmp.Compare(a.lo, b.lo) })
	var joined []span
	for _, s := range shut {
		if n := len(joined); n > 0 && s.lo < joined[n-1].hi {
			joined[n-1].hi = max(joined[n-1].hi, s.hi)
		} else {
			joined = append(joined, s)
		}
	}
	open := func(at float64) bool {
		return !slices.ContainsFunc(joined, func(s span) bool { return at > s.lo && at < s.hi })
	}
	places := make([]float64, 0, 2+2*len(joined))
	for _, at := range []float64{from, to} {
		if open(at) {
			places = append(places, at)
		}
	}
	for _, s := range joined {
		places = append(places, s.lo, s.hi)
	}
	best, least := from, math.Inf(1)
	for _, at := range places {
		if way := math.Abs(at-from) + math.Abs(at-to); way < least {
			best, least = at, way
		}
	}
	return best
}

// line adds a line, without the points that change nothing.
func (l *jsLayout) line(alias bool, pts []jsPoint) {
	var out []jsPoint
	for _, p := range pts {
		if n := len(out); n > 0 && out[n-1] == p {
			continue
		}
		if n := len(out); n > 1 && (out[n-1].along == p.along && out[n-2].along == p.along || out[n-1].across == p.across && out[n-2].across == p.across) {
			out[n-1] = p
			continue
		}
		out = append(out, p)
	}
	l.lines = append(l.lines, jsLine{pts: out, alias: alias})
}

// xy turns a point into the direction of the diagram.
func (l *jsLayout) xy(p jsPoint) (float64, float64) {
	if l.flip {
		p.along = l.length - p.along
	}
	if l.down {
		return p.across, p.along
	}
	return p.along, p.across
}

// write writes the rows of the marks. The drawing starts at 0 across the
// ranks.
func (l *jsLayout) write() {
	low := math.Inf(1)
	for _, rank := range l.ranks {
		for _, b := range rank {
			low = min(low, b.at-b.before)
		}
	}
	for _, ln := range l.lines {
		for _, p := range ln.pts {
			low = min(low, p.across)
		}
	}
	for _, ln := range l.lines {
		var path strings.Builder
		for i, p := range ln.pts {
			p.across -= low
			x, y := l.xy(p)
			path.WriteString([]string{"L", "M"}[btoi(i == 0)] + num(x) + "," + num(y))
		}
		set := "edges"
		if ln.alias {
			set = "aliases"
		}
		l.rows[set] = append(l.rows[set], map[string]any{"path": path.String()})
	}
	for d, rank := range l.ranks {
		for i, b := range rank {
			along, _ := l.sizes(b)
			start := l.start[d]
			if l.flip {
				start += along
			}
			b.x, b.y = l.xy(jsPoint{start, b.at - low})
			l.writeBox(b, strconv.Itoa(d)+"."+strconv.Itoa(i))
		}
	}
}

// btoi returns 1 for true and 0 for false.
func btoi(b bool) int {
	if b {
		return 1
	}
	return 0
}

// jsTextKeys and jsLineKeys are the fields of the style of a text and of
// an outline.
var (
	jsTextKeys = []string{"textColor", "fontWeight", "fontStyle"}
	jsLineKeys = []string{"stroke", "strokeWidth", "strokeDash"}
)

// row adds a row to a set of rows, with the fields keys of each style of
// the source.
func (l *jsLayout) row(set string, row map[string]any, keys []string, paints ...map[string]any) {
	for _, p := range paints {
		copyKeys(row, p, keys...)
	}
	l.rows[set] = append(l.rows[set], row)
}

// writeBox writes the rows of a box: its body, its header, its rows and
// its outline.
func (l *jsLayout) writeBox(b *jsBox, id string) {
	key := strconv.Itoa(b.depth % hashColors)
	st := b.n.paint
	at := func(row map[string]any) map[string]any {
		row["id"], row["key"] = id, key
		return row
	}
	whole := roundRect(b.x, b.y, b.w, b.h, jsRadius, jsRadius)
	l.row("boxes", at(map[string]any{"path": whole}), []string{"fill"}, st)
	if b.headH > 0 {
		bottom := 0.0
		if b.folded {
			bottom = jsRadius
		}
		if st["fill"] == nil {
			l.row("heads", at(map[string]any{"path": roundRect(b.x, b.y, b.w, b.headH, jsRadius, bottom)}), nil)
		}
		x, y := b.x+jsPadX, b.y+b.headH/2
		l.row("headLabels", at(map[string]any{"x": x, "y": y, "text": b.head, "fontSize": b.font.Size}), jsTextKeys, st)
		if b.folded {
			l.row("marks", at(map[string]any{"x": b.x + b.w - jsPadX, "y": y, "text": jsFoldMark, "fontSize": b.font.Size}), jsTextKeys, st)
		} else {
			l.row("headRules", at(map[string]any{"x": b.x, "x2": b.x + b.w, "y": b.y + b.headH}), []string{"stroke"}, st)
		}
	}
	for i := range b.rows {
		l.writeRow(b, i, id, at)
	}
	l.row("outlines", at(map[string]any{"path": whole}), jsLineKeys, st)
	for _, r := range b.rows {
		if len(r.kids) == 0 && !l.leads(r) {
			continue
		}
		x := b.x + b.w
		if l.down && r.p < b.at || !l.down && l.flip {
			x = b.x
		}
		l.row("ports", at(map[string]any{"x": x, "y": b.y + r.y + r.h/2}), []string{"stroke"}, st)
	}
}

// writeRow writes a row of a box: its fill, its key, its value and the line
// over it.
func (l *jsLayout) writeRow(b *jsBox, i int, id string, at func(map[string]any) map[string]any) {
	r := b.rows[i]
	paints := []map[string]any{b.n.paint}
	y := b.y + r.y
	if r.keyed && !r.n.holds() {
		own := r.n.paint
		if b.n.colored && !r.n.colored {
			// The color of the box wins over the color that reads on the
			// fill of the row.
			own = maps.Clone(own)
			delete(own, "textColor")
		}
		paints = append(paints, own)
		top, bottom := 0.0, 0.0
		if i == 0 && b.headH == 0 {
			top = jsRadius
		}
		if i == len(b.rows)-1 {
			bottom = jsRadius
		}
		if r.n.paint["fill"] != nil || r.n.paint["stroke"] != nil {
			l.row("rowBoxes", at(map[string]any{"path": roundRect(b.x, y, b.w, r.h, top, bottom)}), append([]string{"fill"}, jsLineKeys...), r.n.paint)
		}
	}
	if i > 0 {
		l.row("rules", at(map[string]any{"x": b.x, "x2": b.x + b.w, "y": y}), []string{"stroke"}, b.n.paint)
	}
	mid := y + r.h/2
	if r.keyed {
		l.row("keys", at(map[string]any{"x": b.x + jsPadX, "y": mid, "text": r.key, "fontSize": r.font.Size}), jsTextKeys, paints...)
	}
	x := b.x + jsPadX + b.keyW
	if r.color != "" {
		l.row("swatches", at(map[string]any{"x": x, "y": mid - jsSwatch/2, "fill": r.color}), nil)
		x += jsSwatch + jsSwatchGap
	}
	l.row(r.tone+"Values", at(map[string]any{
		"row": id + "." + strconv.Itoa(i), "x": x, "y": graph.FirstLine(mid, len(r.lines), lh(r.font), "middle"),
		"lines": anyStrings(r.lines), "fontSize": r.font.Size, "lineHeight": lh(r.font),
	}), jsTextKeys, paints...)
	if r.mark {
		l.row("marks", at(map[string]any{"x": b.x + b.w - jsPadX, "y": mid, "text": jsFoldMark, "fontSize": r.font.Size}), jsTextKeys, paints...)
	}
}

// roundRect returns the path of a rectangle whose top corners have one
// radius and whose bottom corners have another.
func roundRect(x, y, w, h, top, bottom float64) string {
	var b strings.Builder
	move := func(cmd string, v ...float64) {
		b.WriteString(cmd)
		for i, f := range v {
			if i > 0 {
				b.WriteByte(' ')
			}
			b.WriteString(num(f))
		}
	}
	arc := func(r, x, y float64) {
		if r > 0 {
			move("A", r, r, 0, 0, 1, x, y)
		}
	}
	move("M", x+top, y)
	move("L", x+w-top, y)
	arc(top, x+w, y+top)
	move("L", x+w, y+h-bottom)
	arc(bottom, x+w-bottom, y+h)
	move("L", x+bottom, y+h)
	arc(bottom, x, y+h-bottom)
	move("L", x, y+top)
	arc(top, x+top, y)
	return b.String() + "Z"
}

// spec writes the rows of the layout as a Vega spec. Each set of rows is a
// data set, and each mark draws one set in a style of a diagram (D31). The
// boxes of a rank take one color of the scheme, in the order of the ranks.
func (l *jsLayout) spec() map[string]any {
	field := func(f string) map[string]any { return map[string]any{"field": f} }
	value := func(v any) map[string]any { return map[string]any{"value": v} }
	color := map[string]any{"scale": "color", "field": "key"}
	var data, marks []any
	// mark draws a set of rows. A row takes the paint that the source gives
	// it, in the fields keys, over the paint of the look.
	mark := func(typ, set, style string, keys []string, enc map[string]any) {
		rows := l.rows[set]
		if len(rows) == 0 {
			return
		}
		jsRound(rows)
		data = append(data, map[string]any{"name": set, "values": rows})
		marks = append(marks, sigMarks(&data, set, rows, keys, map[string]string{"textColor": "fill"}, func() map[string]any {
			return map[string]any{"type": typ, "style": []any{style}, "encode": map[string]any{"update": maps.Clone(enc)}}
		})...)
	}
	path := func(enc map[string]any) map[string]any {
		enc["path"] = field("path")
		return enc
	}
	rule := func(width, opacity float64) map[string]any {
		return map[string]any{
			"x": field("x"), "x2": field("x2"), "y": field("y"), "y2": field("y"),
			"stroke": color, "strokeOpacity": value(opacity), "strokeWidth": value(width), "strokeCap": value("butt"),
		}
	}
	label := func(lines, align string, weight int, look map[string]any) map[string]any {
		enc := map[string]any{
			"x": field("x"), "y": field("y"), "text": field(lines), "fontSize": field("fontSize"),
			"fontWeight": value(weight), "align": value(align), "baseline": value("middle"),
		}
		maps.Copy(enc, look)
		return enc
	}
	mark("path", "edges", graph.StyleEdge, nil, path(map[string]any{}))
	mark("path", "aliases", graph.StyleEdge, nil, path(map[string]any{"strokeDash": value([]any{4, 3})}))
	mark("path", "boxes", graph.StyleEdgeLabelBox, []string{"fill"}, path(map[string]any{"fillOpacity": value(1)}))
	mark("path", "heads", graph.StyleNode, nil, path(map[string]any{
		"fill": map[string]any{"scale": "tint", "field": "key"}, "strokeWidth": value(0),
	}))
	mark("rule", "rules", graph.StyleEdge, []string{"stroke"}, rule(1, 0.25))
	mark("path", "rowBoxes", graph.StyleNode, append([]string{"fill"}, jsLineKeys...), path(map[string]any{
		"fill": value("transparent"), "stroke": value("transparent"), "strokeWidth": value(1),
	}))
	mark("rule", "headRules", graph.StyleEdge, []string{"stroke"}, rule(1.25, 1))
	mark("path", "outlines", graph.StyleNode, jsLineKeys, path(map[string]any{
		"fill": value("transparent"), "stroke": color, "strokeWidth": value(1.25),
	}))
	mark("symbol", "ports", graph.StyleEdgeLabelBox, []string{"stroke"}, map[string]any{
		"x": field("x"), "y": field("y"), "size": value(4 * jsPort * jsPort), "fillOpacity": value(1),
		"stroke": color, "strokeWidth": value(1.25),
	})
	mark("rect", "swatches", graph.StyleNode, nil, map[string]any{
		"x": field("x"), "y": field("y"), "width": value(jsSwatch), "height": value(jsSwatch), "cornerRadius": value(2),
		"fill": field("fill"), "stroke": color, "strokeWidth": value(0.75),
	})
	mark("text", "headLabels", graph.StyleNodeLabel, jsTextKeys, label("text", "left", jsHeadFont.Weight, nil))
	mark("text", "keys", graph.StyleEdgeLabel, jsTextKeys, label("text", "left", jsFont.Weight, nil))
	// The values of each tone are a set, because the tones take the text
	// colors of two styles and the colors of the scheme.
	for _, t := range []struct {
		tone, style string
		look        map[string]any
	}{
		{jsToneText, graph.StyleNodeLabel, nil},
		{jsToneNumber, graph.StyleNodeLabel, map[string]any{"fill": map[string]any{"scale": "tone", "value": jsToneNumber}}},
		{jsToneBool, graph.StyleNodeLabel, map[string]any{"fill": map[string]any{"scale": "tone", "value": jsToneBool}}},
		{jsToneNull, graph.StyleEdgeLabel, map[string]any{"fontStyle": value("italic")}},
		{jsToneMuted, graph.StyleEdgeLabel, nil},
	} {
		enc := label("lines", "left", jsFont.Weight, t.look)
		enc["lineHeight"] = field("lineHeight")
		mark("text", t.tone+"Values", t.style, jsTextKeys, enc)
	}
	mark("text", "marks", graph.StyleEdgeLabel, jsTextKeys, label("text", "right", jsFont.Weight, nil))
	domain := make([]any, hashColors)
	for i := range domain {
		domain[i] = strconv.Itoa(i)
	}
	w, h := 0.0, 0.0
	for _, rank := range l.ranks {
		for _, b := range rank {
			w, h = max(w, b.x+b.w), max(h, b.y+b.h)
		}
	}
	return map[string]any{
		"width":    math.Ceil(w),
		"height":   math.Ceil(h),
		"autosize": "pad",
		"padding":  8,
		"data":     data,
		"scales": []any{
			map[string]any{"name": "color", "type": "ordinal", "domain": domain, "range": "category"},
			graph.TintScale("tint", domain),
			map[string]any{"name": "tone", "type": "ordinal", "domain": []any{jsToneNumber, jsToneBool}, "range": "category"},
		},
		"marks": marks,
	}
}

// jsRound rounds the places of a set of rows to a hundredth of a pixel.
func jsRound(rows []any) {
	for _, r := range rows {
		m, _ := r.(map[string]any)
		for _, k := range []string{"x", "y", "x2", "y2"} {
			if v, ok := m[k].(float64); ok {
				m[k] = math.Round(v*100) / 100
			}
		}
	}
}
