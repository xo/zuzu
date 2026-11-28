# D62. A scheme names a font, and WithFonts gives fonts from a file system

Status: Decided. Amends D16, D32, D35 and D58.

On 2026-11-29 the maintainers answered the section "Let a scheme name a
font" of the backlog, which D35 part 11 and D58 part 1 left open. The
section held three items: a scheme that names a font, the option
`WithFonts`, and a fallback to the fonts of the system.

## The answers

1. `WithFonts(fs.FS)` gives a set of font files. A text whose font in the
   spec names a family of the set draws in that family. The font of a
   text is the property `font` of its mark, or a font that the theme or a
   scheme names. The layout measures the text in the family. The SVG names
   the family and embeds it, as it embeds the font of `WithFont` (D43).
   The PNG of `Image` draws with it. Another text draws as before, in the
   font of `WithFont` or in IBM Plex Sans. `WithFonts` is a `SharedOption`
   of `Parse` and of a render, as `WithFont` is, and the set of the render
   wins. This amends D16 part 2, so that a caller can give fonts beyond
   the bundled font.
2. The fonts of `WithFonts` also draw a character that IBM Plex Sans, the
   font of `WithFont` and the font of `WithEmoji` do not have. Such a
   character draws, and the report no longer names it. This amends D32
   part 6. zuzu reads no file of its own (hard rule 7). It reads only the
   `fs.FS` that the caller gives.
3. The optional package `text/system` returns the font folders of the
   platform as an `fs.FS`, which a caller gives to `WithFonts`, such as
   `zuzu.WithFonts(system.Fonts())`. Only a caller that calls it reads the
   fonts of the system. It knows the usual folders of Linux, macOS and
   Windows, and skips a folder that does not exist. It builds with TinyGo
   for `wasip1`, where it returns an empty file system. No test depends on
   the fonts of the machine (hard rule 6, D16).
4. A scheme can name one of the four kinds of font that zuzu bundles in
   optional packages: the monospace of `text/mono`, the humanist sans of
   `text/humanist`, the serif of `text/serif` and the rounded sans of
   `text/rounded`. A text of a chart in that scheme draws in that font
   when the caller gives it, with `WithFont` or `WithFonts`, and in IBM
   Plex Sans when the caller does not, as D16 says. This does the part of
   D35 part 11 that D58 part 1 left in the backlog. No scheme names a font
   now, because no source of `docs/SCHEMES.md` names one of the four
   kinds.

## How zuzu does it

5. `text.Set` holds the files of an `fs.FS`. It reads nothing when it is
   made. On its first use, it reads the table directory and the tables
   that name the faces of each font file once. It reads a whole file only
   when a text draws in a face of the file. It reads the `cmap` of the
   faces in order only when a character needs a font, and keeps what it
   read. `WithFonts` makes one `Set`, so a caller makes the option once
   and gives it to `Parse` and to each render.
6. A `Set` visits the files in the order of `fs.WalkDir`, which sorts the
   names of each folder. When two faces have the same family, weight,
   style and width, the first one in this order counts. A family with a
   face of the normal width leaves out its faces of other widths. So the
   same files give the same output (hard rule 6).
7. A `Set` takes the files that okage reads. The code of okage v0.22.0
   loads `.ttf`, `.otf`, `.ttc` and `.otc` from a folder, and converts
   WOFF, WOFF2 and EOT when it loads the bytes of a font. So a `Set` takes
   the files whose names end in `.ttf`, `.otf`, `.ttc`, `.otc`, `.woff`,
   `.woff2` or `.eot`, as `text.NewFallback` takes these formats (D34).
8. The font of a text is a list of families, such as
   `Georgia, 'DejaVu Serif', serif`. The text draws in the first family
   of the list that the set has. IBM Plex Sans and a generic family, such
   as `serif`, end the search. A text that names no family of the set
   draws in the font of the kind that the scheme names, when the set has
   its family, and else in IBM Plex Sans. IBM Plex Sans is the default, so
   a text that names it, such as the label of an axis, also draws in the
   font of the scheme. The font of `WithFont`, or of a look drawn by hand,
   wins over all of these.
9. After the layout, zuzu gives such a text the list
   `'Family', 'IBM Plex Sans', sans-serif`. It adds the family of each
   character that only the set has before the generic family. The SVG
   embeds the file of each weight and style that a text draws in as its
   family, and gives each file its weight and style when the family has
   more than one file. The PNG of `Image` loads only these files into
   okage, and the files of the fonts that draw a missing character.
10. The theme names a kind of font with `theme.Font`. Its values are
    `theme.FontMono`, `theme.FontHumanist`, `theme.FontSerif` and
    `theme.FontRounded`, and `Font.Family` gives the family of each. The
    method `Font` of a scheme gives its kind, and `WithFont` gives a copy
    of the scheme that names a kind. The package `theme` does not import
    the packages of the fonts, so that a program holds a font only when it
    imports its package.

## The answers to the questions of the work

On 2026-11-29 the maintainers also answered the questions that the work
on this decision raised.

11. The font of `WithFont` wins over the kind of font that a scheme
    names, as part 8 says.
12. By default, the SVG does not embed a font of `WithFonts` that draws
    only a character that the other fonts do not have. The text names its
    family, so a viewer that has the font draws the character. The render
    option `WithEmbedCoverFonts(true)` embeds such a font, as the SVG
    embeds the font of `WithFont`. The PNG of `Image` draws the character
    in both cases. A family that the font of a text names, and that the
    set gives, is always embedded, as part 1 says. The option belongs to
    the render and not to `svg.Write`, because only the render knows which
    fonts draw a missing character, and `svg.WithFont` embeds the fonts
    that the render gives it (D24, hard rule 9).
13. A text that names IBM Plex Sans takes the font of the scheme, because
    IBM Plex Sans is the default font, as part 8 says.
14. A kind of Mermaid that lays out when it parses, such as a sequence or
    a pie, measures its labels in the font that draws them at the render.
    The chart keeps the source of such a kind, the font that the parse
    measured in and the set of the parse. When the font of the render
    differs, the render parses the source again with the fonts of the
    render and draws the new spec, and the chart does not change. The font
    of the render is the font of a look drawn by hand, or of `WithFont`,
    or else the font that the scheme of the render names and the set
    gives. A set of the render that differs from the set of the parse lays
    the kind out again too. A render whose fonts match the parse lays out
    nothing again, so a caller that gives the fonts to `Parse` pays for
    one layout. This also amends rule 6 of "Looks" in `docs/API.md`: a
    render in another look with its own font lays the kind out again in
    that font.
15. The warning `ErrNoLookFont` names the font that the text draws in,
    such as the font of the scheme, and not always IBM Plex Sans.
16. The method `WithFont` of a scheme stays, and `docs/API.md` holds it.
17. The order of the folders of `text/system` and the rule that a caller
    makes the option `WithFonts` once stay as part 5 and part 3 say. The
    doc comments of `system.Fonts` and of `WithFonts` say both.

## The cost

On an AMD Ryzen 9 9950X with 3,260 files in its font folders, 2.3 GB, a
`Set` of `system.Fonts()` read 449 families in 462 ms on the first run,
and in 50 ms when the files were in the cache of the operating system. The
index takes 0.6 MB. A character that no face has reads the `cmap` of each
of the 3,012 faces once, in 120 ms, and the set then keeps 4 MB. A chart
with a text in DejaVu Serif and two characters of CJK rendered to SVG in
110 ms, and to SVG and PNG in 190 ms, with a new option each time. The SVG
held 18 MB, because it embedded the font of CJK that draws the two
characters. Since part 12, the SVG names that font and does not embed it
by default.
