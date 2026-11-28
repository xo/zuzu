package text

import (
	"bytes"
	"io"
	"io/fs"
	"path"
	"slices"
	"sort"
	"strings"
	"sync"

	okagesvg "github.com/xo/okage/svg"
	gotext "github.com/xo/okage/typesetting/font"
	ot "github.com/xo/okage/typesetting/font/opentype"
	"github.com/xo/okage/typesetting/font/opentype/tables"
)

// Set is a set of font files in a file system, such as the fonts that
// zuzu.WithFonts gives, or the font folders of the system that the package
// text/system returns (D62). It is safe for concurrent use.
//
// A Set reads nothing when it is made. On its first use, it reads the name
// table of each font file once, to know the families and the faces that the
// files hold. It reads and parses the whole of a file only when a family of
// the file, or a character that only the file has, is needed. A folder of
// the system can hold thousands of files, so keep a Set and use it again.
//
// A Set takes the files whose names end in .ttf, .otf, .ttc, .otc, .woff,
// .woff2 or .eot, in any case: TrueType, OpenType, their collections and
// the web formats, as NewFallback does. It skips a file or a folder that it
// cannot read, and a file that is not a font.
//
// The order of the files is the order of fs.WalkDir, which visits the
// names of each folder in sorted order. When two faces have the same
// family, weight, style and width, the first in this order counts, and the
// other is left out. So the same files give the same fonts on every call.
type Set struct {
	fsys  fs.FS
	index func() *setIndex

	mu sync.Mutex
	// families holds the font of each family that Family made, by the
	// family in lowercase. A family that the set does not have holds nil.
	families map[string]*Fallback
	// covers holds the characters of each face of the index, in the order
	// of the index. Cover reads the faces in order, and scanned is the
	// number of faces that it read.
	covers  []runeRanges
	scanned int
	// runes holds the font of each character that Cover found, or nil for
	// a character that no face has.
	runes map[rune]*Fallback
}

// NewSet returns the set of the font files of fsys, in its folders too. A
// nil fsys gives an empty set.
func NewSet(fsys fs.FS) *Set {
	s := &Set{fsys: fsys, families: map[string]*Fallback{}, runes: map[rune]*Fallback{}}
	s.index = sync.OnceValue(s.read)
	return s
}

// setIndex holds the faces of the files of a Set, and the faces of each
// family.
type setIndex struct {
	faces []setFace
	// byFamily holds the indices in faces of the faces of each family, by
	// the family in lowercase.
	byFamily map[string][]int
	// names holds each family once, as the first face names it, sorted.
	names []string
}

// setFace is a face of a font file of a Set.
type setFace struct {
	path   string
	index  int
	family string
	aspect gotext.Aspect
}

// fontExt reports whether the name of a file ends in an extension of a
// font that a Set takes.
func fontExt(name string) bool {
	switch strings.ToLower(path.Ext(name)) {
	case ".ttf", ".otf", ".ttc", ".otc", ".woff", ".woff2", ".eot":
		return true
	}
	return false
}

// skipped returns what fs.WalkDir does after a file or a folder that a Set
// cannot read: it skips a folder other than the root, and goes on.
func skipped(d fs.DirEntry, p string) error {
	if d != nil && d.IsDir() && p != "." {
		return fs.SkipDir
	}
	return nil
}

// describe returns the faces of a font file, with their families, weights,
// styles and widths. It reads only the table directory and the tables that
// name a face, where the file can be read at an offset and is TrueType or
// OpenType. It reads a file in a web format whole, and decodes it. It
// returns nil for a file that it cannot read or that is not a font.
func describe(fsys fs.FS, name string) []setFace {
	lds, done := loaders(fsys, name)
	defer done()
	var out []setFace
	var buf []byte
	for i, ld := range lds {
		var desc gotext.Description
		desc, buf = gotext.Describe(ld, buf)
		if desc.Family == "" {
			continue
		}
		out = append(out, setFace{path: name, index: i, family: desc.Family, aspect: desc.Aspect})
	}
	return out
}

// sfnt reports whether a file starts as a TrueType or an OpenType file, or
// a collection of them.
func sfnt(r io.ReaderAt) bool {
	var b [4]byte
	if _, err := r.ReadAt(b[:], 0); err != nil {
		return false
	}
	switch string(b[:]) {
	case "\x00\x01\x00\x00", "OTTO", "true", "typ1", "ttcf":
		return true
	}
	return false
}

// Families returns the families of the set, each once, sorted.
func (s *Set) Families() []string {
	return slices.Clone(s.index().names)
}

// Family returns the font of a family of the set, or nil when the set does
// not have the family. The family matches in any case. The font holds the
// faces of the family, from one file or from several, which Fallback.Files
// returns. A text in the family measures and draws in its face of that
// style with the nearest weight, as the bundled font does.
func (s *Set) Family(family string) *Fallback {
	idx := s.index()
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.family(idx, family)
}

// Cover returns the font of the family of the first face of the set that
// has a glyph for a character, in the order of the files, or nil when no
// face has one. It reads the characters of the faces in order until one has
// the character, and keeps them, so a character that no face has reads each
// face once.
func (s *Set) Cover(r rune) *Fallback {
	idx := s.index()
	s.mu.Lock()
	defer s.mu.Unlock()
	if f, ok := s.runes[r]; ok {
		return f
	}
	var f *Fallback
	for i := range idx.faces {
		if i >= s.scanned {
			s.scan(idx, i)
		}
		if s.covers[i].has(r) {
			f = s.family(idx, idx.faces[i].family)
			break
		}
	}
	s.runes[r] = f
	return f
}

// read reads the families and the faces of the font files of the Set.
func (s *Set) read() *setIndex {
	idx := &setIndex{byFamily: map[string][]int{}}
	if s.fsys == nil {
		return idx
	}
	// seen holds each face by its family, weight, style and width.
	type faceKey struct {
		family string
		aspect gotext.Aspect
	}
	seen := map[faceKey]bool{}
	_ = fs.WalkDir(s.fsys, ".", func(p string, d fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return skipped(d, p)
		case d.IsDir(), !fontExt(p):
			return nil
		}
		for _, f := range describe(s.fsys, p) {
			k := faceKey{strings.ToLower(f.family), f.aspect}
			if seen[k] {
				continue
			}
			seen[k] = true
			idx.byFamily[k.family] = append(idx.byFamily[k.family], len(idx.faces))
			idx.faces = append(idx.faces, f)
		}
		return nil
	})
	for k, ids := range idx.byFamily {
		// A family with a face of the normal width leaves out its faces of
		// other widths, such as a condensed face, so that a text that asks
		// for no width measures in a face of the normal width.
		normal := slices.DeleteFunc(slices.Clone(ids), func(i int) bool {
			return idx.faces[i].aspect.Stretch != gotext.StretchNormal
		})
		if len(normal) > 0 {
			idx.byFamily[k] = normal
		}
		idx.names = append(idx.names, idx.faces[ids[0]].family)
	}
	sort.Strings(idx.names)
	return idx
}

// family returns the font of a family, as Family does. The caller holds
// s.mu.
func (s *Set) family(idx *setIndex, family string) *Fallback {
	k := strings.ToLower(strings.TrimSpace(family))
	if f, ok := s.families[k]; ok {
		return f
	}
	ids := idx.byFamily[k]
	var f *Fallback
	if len(ids) > 0 {
		name := idx.faces[ids[0]].family
		// The faces of a file go in one font, in the order of the index.
		// The font reads its file on its first use.
		var paths []string
		faces := map[string][]int{}
		styles := map[string][]faceStyle{}
		for _, i := range ids {
			fc := idx.faces[i]
			if _, ok := faces[fc.path]; !ok {
				paths = append(paths, fc.path)
			}
			faces[fc.path] = append(faces[fc.path], fc.index)
			styles[fc.path] = append(styles[fc.path], faceStyle{int(fc.aspect.Weight), fc.aspect.Style == gotext.StyleItalic})
		}
		files := make([]*Fallback, 0, len(paths))
		for _, p := range paths {
			file := newFallback(name, func() []byte {
				b, _ := fs.ReadFile(s.fsys, p)
				return b
			}, faces[p])
			file.styles = styles[p]
			files = append(files, file)
		}
		f = files[0]
		if len(files) > 1 {
			f = joinFallbacks(name, files)
		}
	}
	s.families[k] = f
	return f
}

// scan reads the characters of the face i of the index, and of each later
// face of the same file. It reads only the table directory and the cmap of
// each face, where the file can be read at an offset and is TrueType or
// OpenType, and reads and decodes a file in a web format whole. The caller
// holds s.mu.
func (s *Set) scan(idx *setIndex, i int) {
	p := idx.faces[i].path
	lds, done := loaders(s.fsys, p)
	defer done()
	var buf []byte
	for ; s.scanned < len(idx.faces) && idx.faces[s.scanned].path == p; s.scanned++ {
		var rr runeRanges
		if n := idx.faces[s.scanned].index; n < len(lds) {
			var err error
			if buf, err = lds[n].RawTableTo(ot.MustNewTag("cmap"), buf); err == nil {
				if cm, _, err := tables.ParseCmap(buf); err == nil {
					if c, _, err := gotext.ProcessCmap(cm, 0); err == nil {
						rr = rangesOf(c)
					}
				}
			}
		}
		s.covers = append(s.covers, rr)
	}
}

// loaders returns a loader of each face of a font file, and a function
// that closes the file. It reads only the table directory, where the file
// can be read at an offset and is TrueType or OpenType, and reads and
// decodes a file in a web format whole. It returns no loader for a file
// that it cannot read or that is not a font.
func loaders(fsys fs.FS, name string) ([]*ot.Loader, func()) {
	f, err := fsys.Open(name)
	if err != nil {
		return nil, func() {}
	}
	done := func() { _ = f.Close() }
	res, ok := f.(ot.Resource)
	if !ok || !sfnt(res) {
		b, err := io.ReadAll(f)
		if err == nil {
			b, err = okagesvg.ConvertFontData(b)
		}
		if err != nil {
			return nil, done
		}
		res = bytes.NewReader(b)
	}
	lds, err := ot.NewLoaders(res)
	if err != nil {
		return nil, done
	}
	return lds, done
}

// runeRanges holds the characters of a face as sorted ranges, from the
// first to the last character of each.
type runeRanges [][2]rune

// rangesOf returns the characters of a cmap as ranges.
func rangesOf(cm gotext.Cmap) runeRanges {
	if cm == nil {
		return nil
	}
	var rs []rune
	for it := cm.Iter(); it.Next(); {
		r, _ := it.Char()
		rs = append(rs, r)
	}
	slices.Sort(rs)
	var out runeRanges
	for _, r := range rs {
		if n := len(out); n > 0 && out[n-1][1]+1 >= r {
			out[n-1][1] = max(out[n-1][1], r)
			continue
		}
		out = append(out, [2]rune{r, r})
	}
	return out
}

// has reports whether the ranges hold a character.
func (rr runeRanges) has(r rune) bool {
	i := sort.Search(len(rr), func(i int) bool { return rr[i][1] >= r })
	return i < len(rr) && rr[i][0] <= r
}
