package theme

import (
	"regexp"
	"testing"
)

// TestTheKindsOfFontMatchTheStyle checks the kinds of font that a scheme
// can name against their table in "Type" of docs/STYLE.md (D62).
func TestTheKindsOfFontMatchTheStyle(t *testing.T) {
	t.Parallel()
	rows := regexp.MustCompile("(?m)^\\| `([a-z]+)` \\| ([A-Za-z ]+) \\| `text/([a-z]+)` \\|$").FindAllStringSubmatch(style(t), -1)
	kinds := []Font{FontMono, FontHumanist, FontSerif, FontRounded}
	if len(rows) != len(kinds) {
		t.Fatalf("docs/STYLE.md has %d kinds of font, expected %d", len(rows), len(kinds))
	}
	for i, row := range rows {
		k := kinds[i]
		if string(k) != row[1] || k.Family() != row[2] || row[3] != row[1] {
			t.Errorf("row %d: the package has %s, %s, and docs/STYLE.md has %s, %s, text/%s", i, k, k.Family(), row[1], row[2], row[3])
		}
	}
	if Font("").Family() != "" || Font("cursive").Family() != "" {
		t.Error("a Font that zuzu does not have names a family")
	}
}

// TestASchemeNamesAFont checks that no scheme names a font, as no source
// names one of the four kinds, and that WithFont names one in a copy (D62).
func TestASchemeNamesAFont(t *testing.T) {
	t.Parallel()
	for _, name := range Schemes() {
		if s, _ := Lookup(name); s.Font() != "" {
			t.Errorf("the scheme %s names the font %s", name, s.Font())
		}
	}
	s := Harbor.WithFont(FontSerif)
	if s.Font() != FontSerif || Harbor.Font() != "" || s.Name() != Harbor.Name() {
		t.Errorf("WithFont: got %s and %s", s.Font(), Harbor.Font())
	}
	if New(Light, s).Category[0] != New(Light, Harbor).Category[0] {
		t.Error("a font changes the colors of a scheme")
	}
}
