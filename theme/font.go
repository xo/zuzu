package theme

// Font is a kind of font that zuzu bundles in an optional package, which a
// scheme can name, as "Type" in docs/STYLE.md says (D35 part 11, D58 part
// 1, D62). A text of a chart in the scheme draws in the font of the kind
// when the caller gives that font, with zuzu.WithFont or zuzu.WithFonts,
// and in IBM Plex Sans when the caller does not. The zero Font names no
// font.
type Font string

// The kinds of font that a scheme can name. The package theme does not
// import the packages of the fonts, so that a program holds a font only
// when it imports its package.
const (
	// FontMono is the monospace, IBM Plex Mono of the package text/mono.
	FontMono Font = "mono"
	// FontHumanist is the humanist sans, Inter of the package
	// text/humanist.
	FontHumanist Font = "humanist"
	// FontSerif is the serif, IBM Plex Serif of the package text/serif.
	FontSerif Font = "serif"
	// FontRounded is the rounded sans, Nunito of the package text/rounded.
	FontRounded Font = "rounded"
)

// Family returns the family of the font of the kind, such as IBM Plex Mono
// for FontMono. It returns an empty string for the zero Font, and for a
// kind that zuzu does not have.
func (f Font) Family() string {
	switch f {
	case FontMono:
		return "IBM Plex Mono"
	case FontHumanist:
		return "Inter"
	case FontSerif:
		return "IBM Plex Serif"
	case FontRounded:
		return "Nunito"
	}
	return ""
}

// Font returns the kind of font that the scheme names, or the zero Font
// when it names none. No scheme that zuzu ships names a font now.
func (s Scheme) Font() Font {
	return s.font
}

// WithFont returns a copy of the scheme that names a kind of font. The
// zero Font names none.
func (s Scheme) WithFont(f Font) Scheme {
	s.font = f
	return s
}
