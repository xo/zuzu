package text_test

import (
	"bytes"
	"io/fs"
	"slices"
	"sync"
	"testing"
	"testing/fstest"

	"github.com/xo/zuzu/text"
	"github.com/xo/zuzu/text/excalifont"
	"github.com/xo/zuzu/text/mono"
)

// bar is a character that Excalifont has and IBM Plex Sans does not, a
// double vertical line.
const bar = "‖"

// setFS returns a file system with IBM Plex Mono and Excalifont in folders,
// a file that is not a font, and a font file with a name that a Set does
// not take.
func setFS() fstest.MapFS {
	return fstest.MapFS{
		"fonts/mono/IBMPlexMono.woff2":         {Data: mono.Font().Source()},
		"fonts/Excalifont-Regular.WOFF2":       {Data: excalifont.Font().Source()},
		"fonts/readme.txt":                     {Data: []byte("not a font")},
		"fonts/broken.ttf":                     {Data: []byte("not a font either")},
		"fonts/Excalifont-Regular.woff2.bak":   {Data: excalifont.Font().Source()},
		"other/IBMPlexMono-Regular.ttf.ignore": {Data: mono.Font().Data()},
	}
}

// TestASetReadsItsFamilies checks the families of a Set, and the font of a
// family in any case (D62).
func TestASetReadsItsFamilies(t *testing.T) {
	t.Parallel()
	s := text.NewSet(setFS())
	if got, want := s.Families(), []string{"Excalifont", mono.Family}; !slices.Equal(got, want) {
		t.Errorf("the families are %v, want %v", got, want)
	}
	f := s.Family("ibm plex MONO")
	if f == nil || f.Family() != mono.Family || len(f.Files()) != 1 || !bytes.Equal(f.Source(), mono.Font().Source()) {
		t.Fatalf("the family %s is %v", mono.Family, f)
	}
	if w, italic := f.Style(); w != 400 || italic {
		t.Errorf("the first face of %s is %d, %v, want 400 upright", mono.Family, w, italic)
	}
	if s.Family("Georgia") != nil || text.NewSet(nil).Family(mono.Family) != nil {
		t.Error("a family that the set does not have has a font")
	}
	if s.Family(mono.Family) != f {
		t.Error("a family makes a new font on each call")
	}
}

// countFS counts the files that it opens, by name.
type countFS struct {
	fs.FS

	mu    sync.Mutex
	opens map[string]int
}

// Open satisfies fs.FS.
func (c *countFS) Open(name string) (fs.File, error) {
	c.mu.Lock()
	c.opens[name]++
	c.mu.Unlock()
	return c.FS.Open(name)
}

// count returns the number of times that a file opened.
func (c *countFS) count(name string) int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.opens[name]
}

// TestASetReadsLazily checks that a Set reads nothing when it is made,
// reads each font file once for the families, and reads a file again only
// when a family of the file is used (D62).
func TestASetReadsLazily(t *testing.T) {
	t.Parallel()
	c := &countFS{FS: setFS(), opens: map[string]int{}}
	s := text.NewSet(c)
	if len(c.opens) != 0 {
		t.Fatalf("NewSet opened %v", c.opens)
	}
	s.Families()
	s.Families()
	const mf, ef = "fonts/mono/IBMPlexMono.woff2", "fonts/Excalifont-Regular.WOFF2"
	if c.count(mf) != 1 || c.count(ef) != 1 || c.count("fonts/readme.txt") != 0 {
		t.Errorf("reading the families opened %v", c.opens)
	}
	f := s.Family("Excalifont")
	if c.count(ef) != 1 {
		t.Errorf("finding a family opened %v", c.opens)
	}
	f.Source()
	f.Data()
	s.Family("Excalifont").Source()
	if c.count(mf) != 1 || c.count(ef) != 2 {
		t.Errorf("reading a family opened %v", c.opens)
	}
}

// TestASetChoosesTheFirstPath checks that of two files with the same
// family and face, the first in the order of the paths counts, whatever
// the order of the map of the file system (hard rule 6, D62).
func TestASetChoosesTheFirstPath(t *testing.T) {
	t.Parallel()
	ttf := excalifont.Font().Data()
	other := append(slices.Clone(ttf), 0, 0, 0, 0)
	for _, tt := range []struct {
		a, b []byte
	}{{ttf, other}, {other, ttf}} {
		s := text.NewSet(fstest.MapFS{"b/x.ttf": {Data: tt.b}, "a/y.ttf": {Data: tt.a}})
		f := s.Family("Excalifont")
		if f == nil || len(f.Files()) != 1 || !bytes.Equal(f.Source(), tt.a) {
			t.Errorf("the family does not take the file a/y.ttf")
		}
	}
}

// TestASetCoversACharacter checks that a Set gives the font of the first
// face that has a character, and that an Estimate with the set measures
// and draws the character, which is then not missing (D62).
func TestASetCoversACharacter(t *testing.T) {
	t.Parallel()
	s := text.NewSet(setFS())
	if f := s.Cover([]rune(bar)[0]); f == nil || f.Family() != "Excalifont" {
		t.Fatalf("the cover of %s is %v", bar, f)
	}
	if f := s.Cover(0x10FFFD); f != nil {
		t.Errorf("a character that no face has is covered by %s", f.Family())
	}
	font := text.Font{Family: text.Family, Size: 11, Weight: 400}
	plain := text.NewEstimate()
	if got := plain.Missing("a" + bar); len(got) != 1 || plain.Width(font, bar) != 0 {
		t.Fatalf("without a set, %s is not missing: %q", bar, got)
	}
	e := text.NewEstimate()
	e.SetFonts(s, nil)
	if got := e.Missing("a" + bar); len(got) != 0 {
		t.Errorf("with a set, %q is missing", got)
	}
	if e.Width(font, bar) <= 0 {
		t.Errorf("with a set, %s measures as nothing", bar)
	}
	cover := e.Covering(text.Family, "a"+bar+bar)
	if len(cover) != 1 || cover[0].Family() != "Excalifont" {
		t.Errorf("the fonts that cover a%s are %v", bar, cover)
	}
	if got := e.Covering(text.Family, "abc"); got != nil {
		t.Errorf("abc needs the fonts %v", got)
	}
}

// TestAnEstimateMeasuresInAFamilyOfTheSet checks that a text that names a
// family of the set measures in it, as with SetMain, that IBM Plex Sans and
// a generic family stop the list, and that another text measures in the
// default font (D62).
func TestAnEstimateMeasuresInAFamilyOfTheSet(t *testing.T) {
	t.Parallel()
	s := text.NewSet(setFS())
	const str = "Grow 12%"
	main := text.NewEstimate()
	main.SetMain(mono.Font())
	want := main.Width(text.Font{Size: 11, Weight: 600}, str)
	plain := text.NewEstimate().Width(text.Font{Size: 11, Weight: 600}, str)
	if want == plain {
		t.Fatal("IBM Plex Mono measures as IBM Plex Sans")
	}
	e := text.NewEstimate()
	e.SetFonts(s, nil)
	for _, tt := range []struct {
		family string
		want   float64
	}{
		{"'IBM Plex Mono', monospace", want},
		{"Georgia, \"ibm plex mono\"", want},
		{"'IBM Plex Sans', 'IBM Plex Mono'", plain},
		{"serif, 'IBM Plex Mono'", plain},
		{"Georgia", plain},
		{"", plain},
	} {
		if got := e.Width(text.Font{Family: tt.family, Size: 11, Weight: 600}, str); got != tt.want {
			t.Errorf("%q: the width is %v, want %v", tt.family, got, tt.want)
		}
	}
	if f := e.Family("Georgia, 'IBM Plex Mono'"); f == nil || f.Family() != mono.Family {
		t.Errorf("the family of Georgia, 'IBM Plex Mono' is %v", f)
	}
	d := text.NewEstimate()
	d.SetFonts(s, s.Family(mono.Family))
	for _, family := range []string{"", text.Family, "Georgia, serif"} {
		if got := d.Width(text.Font{Family: family, Size: 11, Weight: 600}, str); got != want {
			t.Errorf("%q with a default: the width is %v, want %v", family, got, want)
		}
	}
	if got := d.Width(text.Font{Family: "Excalifont", Size: 11, Weight: 600}, str); got == want || got == plain {
		t.Errorf("Excalifont with a default measures as another font: %v", got)
	}
}
