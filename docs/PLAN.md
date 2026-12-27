# zuzu Plan

This document holds the plan for `github.com/xo/zuzu`. The decisions are in
[`decisions/`](decisions/README.md), one file each (D4). The open questions
for the maintainers are at the end of this file.

The plan and the rules came before any code (D3), so this file is the place
to change the design. A change to the plan is a decision first.

## Purpose

zuzu is a pure Go package that draws charts and diagrams (D1). A caller
gives it a declarative spec. A spec is a JSON document that says what to
draw from which data, and not how to draw it. zuzu reads the spec, computes
the data, the scales and the layout, and writes the result.

The spec follows Vega and Vega-Lite (D6). Vega is a declarative grammar for
charts, and Vega-Lite is a shorter grammar that compiles to Vega. Both are
JSON, and both run in JavaScript today. zuzu reads the same JSON in Go, so a
spec written for the Vega tools works with zuzu, as far as zuzu supports it.

These are the requirements of the maintainers, as given on 2026-11-10:

1. The package is pure Go, and so are its outside packages where a choice
   exists. There is no other limit on imports (D5).
2. The first output is SVG. okage, the pure Go port of resvg, rasterizes the
   SVG (D10). okage is at `github.com/xo/okage`, and its package `svg` takes
   SVG data.
3. A second renderer draws with the primitives of okage directly, if that is
   faster than writing SVG and parsing it again (D11).
4. Styles are simple to apply, with a light and a dark theme from the start,
   and color schemes that swap apart from the mode (D14).
5. zuzu draws its own look, at the quality of nivo and visx, and does not
   reproduce the look of Vega (D12). [`STYLE.md`](STYLE.md) holds the rules,
   and the targets in [`targets/`](targets/README.md) show them (D13).
6. A spec can use an expression language, as Vega does, and a script beyond
   it through the same interface (D9 and [`EXPRESSIONS.md`](EXPRESSIONS.md)).
7. Later, live data goes to a web browser, where an HTML and JavaScript
   component updates the chart. So a canvas renderer must be possible (D19).
8. Later, the DOT language of Graphviz and the syntax of Mermaid compile
   into the same representation (D18).
9. Much later, `usql` makes a chart from the result of a query (D20).

## What came before

The `xo` namespace has tried this before, in five ways. Each one taught
something that this plan uses.

| Repository | What it did | What it taught |
| --- | --- | --- |
| `vegagoja` | ran vega.js and vega-lite.js in goja, a JavaScript engine in pure Go | the specs and the reference SVGs it made are the corpus for D17. It also shows the cost of a JavaScript engine |
| `echartsgoja` | ran ECharts in goja | the same, for the options of ECharts |
| `chartfmt` | made charts for `usql` from a result set, through the two above and `xo/resvg` | the shape of what `usql` asks for. `usql` measured the stack at 12 MB (usql backlog W13) |
| `blahvega` | generated Go types from the JSON schema of Vega-Lite with quicktype | generated types are too many and too loose. zuzu writes its types by hand |
| `graphvizzero` | ran Graphviz compiled to WebAssembly in wazero | a WebAssembly runtime is not pure Go in the sense of D5 |

`xo/resvg` wrapped resvg through cgo. okage replaced it in `usql` on
2026-11-10.

## The survey

[`survey/libraries.html`](survey/libraries.html) is a survey of the 20 most
popular chart libraries and four diagram tools, with their stars, their
downloads and the number of chart types of each, as measured on 2026-11-09.
It holds the answers of three other models to one question: does the look of
a chart decide which library people choose, or do its features? All three
said the features, the license and the fit with the rest of a project decide
it, and that a good look is a minimum that every winner meets.

[`survey/compare.html`](survey/compare.html) draws the same real data with
zuzu and 14 other libraries, side by side, in a light and a dark theme. Open
it to see what each library draws without help, what needs a plugin, and what
the caller must prepare first. [`survey/README.md`](survey/README.md) says how
to open it.

## The targets

[`targets/index.html`](targets/index.html), which the script in `targets/`
writes, shows the look that zuzu aims for, in 33 charts from tier 0 to tier 3,
each in the light and the dark mode, and four of them in each of the thirteen
color schemes. The targets came before any code (D13), from the same real data as
the survey, and they render in okage with no error. [`STYLE.md`](STYLE.md)
holds the rules they follow. They can change, and once code exists, a change
to them is a decision.

## Architecture

zuzu has four stages. Each stage hands the next one a value that can be
written as JSON, so that each boundary can be tested alone and sent over a
network.

```text
 Vega-Lite ──compile──┐
 Vega ────────────────┼──► spec ──run──► scene graph ──render──► SVG ──okage svg──► image
 DOT, Mermaid ─parse──┘   (Vega     (data, scales,     │
 usql result ─infer───┘    shape)    layout)           ├──draw──► okage Pixmap
                                                       └──send──► browser canvas
```

1. A front end reads an input language and produces a spec. The spec is a
   Go value in the shape of a Vega spec: data, transforms, scales,
   projections, axes, legends, marks and signals. A Vega spec is read as it
   is. A Vega-Lite spec is compiled to it, as the JavaScript compiler of
   Vega-Lite does. DOT and Mermaid compile to it too (D18).
2. The runtime runs the spec. It loads the data, runs the transforms,
   evaluates the expressions, builds the scales, measures the text and
   lays out the axes, the legends and the groups.
3. The result is a scene graph (D8). A scene graph is a tree of groups and
   marks, where each mark holds items with their final positions, sizes and
   colors. zuzu uses the shape of the scene graph of Vega, which Vega writes
   as JSON with `sceneToJSON`. So the marks and the data bound to them can be
   compared with vega.js, while the look and the layout belong to zuzu (D12,
   D17).
4. A renderer writes the scene graph. The SVG writer comes first (D10). The
   direct okage renderer and the browser renderer read the same scene graph
   (D11, D19).

The spec and the scene graph are the two intermediate representations. The
spec says what to draw, and the scene graph says where each shape is.

### Packages

The names below follow D21. A package is named with one
short word, and an exported name does not repeat its package.

| Package | What it holds |
| --- | --- |
| `zuzu` | the API a caller uses: render a spec to SVG or to an image, with functional options for the theme, the size, the fonts and the logger |
| `vega` | the Go types of a Vega spec, read from and written to JSON |
| `vegalite` | the Go types of a Vega-Lite spec and the compiler to `vega` |
| `expr` | the expression language: the parser, the tree, the evaluator and the functions (D9) |
| `script` | the evaluator that runs scripts in goja, which a program imports only if it wants it (D9). It is not built yet (D33) |
| `format` | the formats of numbers and times, with the syntax of d3-format and d3-time-format, the tables of each locale (D27), the units of time and the dates that JavaScript reads |
| `dataflow` | the data sources and the transforms |
| `scale` | the scales, and the interpolation of a color ramp |
| `internal/color` | the colors of CSS and their spaces: RGB, HSL, CIELAB and HCL, which `scale` and `expr` share |
| `geo` | the projections and the geographic paths |
| `layout` | the axes, the legends, the titles, the size of a view and the grid of a facet |
| `scene` | the scene graph and its JSON form (D8) |
| `text` | the measurement of text, behind an interface (D11), and the set of the font files of a file system (D62) |
| `text/emoji` | Noto Color Emoji, which a caller imports and passes with `WithEmoji` (D32) |
| `text/excalifont` | Excalifont, the font of the look like Excalidraw, which a caller imports and gives to zuzu (D40) |
| `text/mono`, `text/humanist`, `text/serif`, `text/rounded` | IBM Plex Mono, Inter, IBM Plex Serif and Nunito, the four kinds of font of D35 part 11, which a caller imports and gives to zuzu with `WithFont` or `WithFonts`, and which a scheme can name (D58, D62) |
| `text/system` | the font folders of the platform as one file system, which a caller imports and gives to zuzu with `WithFonts` (D62) |
| `text/math` | STIX Two Math from okage, the font of the math of KaTeX, which a caller imports and gives to zuzu with `WithMath` (D36) |
| `internal/rough` | the copy of rough-go, Rough.js 4.6.6 in Go, which draws a shape as if by hand (D39, docs/UPSTREAM.md) |
| `internal/dagre` | the copy of dagro, dagre 3.1.1 in Go, which the transform `zuzu.dagre` lays out with. Its package keeps the name `dagro` of upstream (D39, D44, D45, docs/UPSTREAM.md) |
| `elk` | a separate module under EPL-2.0: the layout engine of ELK, which a caller makes available to zuzu with `WithLayoutEngine`, the adapter that maps the graph and the options of Mermaid onto ELK in `elk/internal/adapter`, and the copy of elk-go in `elk/internal/elkgo` (D39 part 13, D44, D45) |
| `internal/sketch` | the pass from scene to scene that draws a look drawn by hand with `internal/rough`, which `Render` runs after the layout (D39, D40) |
| `theme` | the modes and the color schemes, and the Vega config they make (D14, D15, D58) |
| `svg` | the SVG writer |
| `raster` | the direct okage renderer (D11) |
| `internal/shape` | the geometry of the items as path data, which `svg` writes and `raster` parses, so that both draw the same shapes |
| `graph` | the graph model and the layered layout, with `dot` and `mermaid` below it (D18, D31) |
| `icon` | the reader of icons of Iconify and of SVG, and the cleaning of an SVG (D31) |
| `icons` | the bundled packs of icons, one package each below it, each with its license (D31) |
| `web` | the browser component, which embeds its JavaScript (D19). It is not built yet, and phase 8 builds it |
| `test/` | a separate module with the corpus, the vega.js oracle and the comparisons (D17) |
| `cmd/zuzu` | a separate module: the command `zuzu`, which draws a file of Mermaid, DOT, Vega or Vega-Lite as SVG, PNG or PDF, and holds every bundled font, icon pack and layout engine (D65) |

`svg` is also the name of the package of okage that zuzu imports. Inside
zuzu, the package of okage is imported as
`okagesvg "github.com/xo/okage/svg"` (D21).

### The API

[`API.md`](API.md) holds the public API (D24): `zuzu.Parse` and
a `Chart` that is safe for concurrent use, a `View` for live data, two kinds
of functional option, a loader for data (D25), a report for the loose mode
(D26), and sentinel errors. The maintainers accepted it on 2026-11-10.

### Dependencies

Each outside package of the module that a user imports has a row here, with
the reason (D5). A package that only the test module uses is not listed.

| Package | Pure Go | Why |
| --- | --- | --- |
| `github.com/xo/okage` | yes | rasterizes SVG (D10), and draws the direct renderer and measures text (D11). Its package `html` reads the labels of HTML of DOT (D31). Its package `typesetting/font`, a copy of the font parser of go-text, reads the advance widths of the bundled font for the estimate of `text` (D11, D36). zuzu requires v0.28.0. It brings `golang.org/x/image` |

The module also embeds files that are not Go packages:

| Files | License | Why |
| --- | --- | --- |
| IBM Plex Sans, weights 400, 500 and 600, upright and italic | SIL Open Font License 1.1 | the bundled font (D16) |
| Noto Color Emoji 2.057, the CBDT build, in `text/emoji` | SIL Open Font License 1.1 | the color emoji of a package that a caller imports (D32) |
| Excalifont 1.000, one file in WOFF2 of 52 KB from Excalidraw, in `text/excalifont` | SIL Open Font License 1.1, with no Reserved Font Name | the font of the look like Excalidraw, in a package that a caller imports (D40) |
| IBM Plex Mono 2.3 in `text/mono`, Inter 4.001 in `text/humanist`, IBM Plex Serif 2.6 in `text/serif` and Nunito 3.602 in `text/rounded`, each one collection in WOFF2 of the weights 400, 500 and 600, upright and italic | SIL Open Font License 1.1. IBM Plex reserves the name Plex | the monospace, the humanist sans, the serif and the rounded sans, each in a package that a caller imports (D35 part 11, D58) |
| the colors of the named schemes of Vega 6.4.5, as Go values in `scale/schemes_data.go` | BSD-3-Clause for vega-scale 8.1.6, ISC for d3-scale-chromatic 3.1.1, and Apache 2.0 for the colors of ColorBrewer, in `scale/LICENSE-schemes.txt` | a scheme that a spec names draws in its own colors (D46) |

The color schemes are Go values in `theme/theme.go` and `theme/schemes.go`,
and the module embeds no file of a scheme (D33). The colors of the schemes
in `theme/schemes.go` come from the styles of `github.com/xo/transit/styles`,
which only the test module requires (D58). They are under MIT, BSD-2-Clause,
BSD-3-Clause or Apache 2.0, and `theme/licenses/` holds the license of each
source.

The module also holds copies of Go code from other projects, which
`docs/UPSTREAM.md` lists with their licenses: rough-go under MIT in
`internal/rough`, and dagro under MIT in `internal/dagre`.

The module `github.com/xo/zuzu/elk`, apart from the module that a user
imports, holds a copy of elk-go under EPL-2.0 in `elk/internal/elkgo`, with
three files under Apache-2.0 and one under BSD-3-Clause. It imports only the
standard library and `github.com/xo/zuzu`, and it adds about 5 MB to a
build of TinyGo for WebAssembly. The module `github.com/xo/zuzu` does not
import it.

The module of the command, `github.com/xo/zuzu/cmd/zuzu`, adds
`github.com/xo/ox`, which reads its command line, and `github.com/xo/ox/yaml`
with `github.com/goccy/go-yaml`, which read its config file (D65). Both are
pure Go. The module that a user imports does not import them. The command
holds the module of ELK, so its binary ships code under the EPL-2.0, and its
archives and packages hold the license files of each package in it.

The test module adds Node.js with vega.js and vega-lite.js as the oracle
(D17). vega.js is also the oracle of the expression language (D33).

## The Vega subset

All of Vega is large. Its signals react to events from a mouse or a keyboard,
and its dataflow updates only what changed. That is a program in a browser,
and zuzu draws a chart once. So the first target is static Vega (D7). A
static spec has data, transforms, scales, marks, axes, legends and signals
whose value is a constant or an expression. It has no event streams.

Of the 87 Vega specs in the corpus, 25 bind a signal to an event. Those 25
are out of the first target, and the report says so for each one. Events are
not in the first release, and can come at a later date (D7). Vega-Lite
adds signals for a selection or a parameter that a person changes. A
Vega-Lite spec without either is in the first target.

zuzu never drops a feature that it does not support without a word (D26).
In the strict mode, an unsupported feature is an error. In the loose mode,
zuzu draws the rest and returns a report of what it skipped. D32 makes two
exceptions for Mermaid: a hint of how to draw, such as `layout: elk`, and
a part that Mermaid reads and draws nothing for. `look: handDrawn` selects
the look like Excalidraw (D40).

## Expressions and scripting

Vega has an expression language. It is a small subset of JavaScript
expressions, such as `datum.price * 2` or
`datum.open < datum.close ? 'up' : 'down'`. A spec uses it in a filter, a
formula, a signal, a test in an encoding and a label expression. zuzu needs
the same language, and [`EXPRESSIONS.md`](EXPRESSIONS.md) holds the design.

The maintainers accepted choice C on 2026-11-10 (D9). A native evaluator in
Go runs every expression, with its own library of the functions of Vega. An
interface stands between the runtime and the evaluator. goja, which is pure
Go, stands behind the same interface in an optional package that runs
scripts beyond the expression language, which is not built yet. A program
that does not import that package does not link goja. vega.js in Node.js,
in the test module, is the oracle that finds each difference from
JavaScript (D33). The browser component runs the same expressions as
JavaScript.

An expression of an encoding reads `item` as vega.js gives it (D59). zuzu
applies the properties of each set of an encode in the order of the spec,
enter before update, as vega.js does. So an expression reads `item.x` and
each other property that an earlier property set. After each set, it reads
the place and the size that `x2`, `xc`, `y2` and `yc` give. `item.mark`
gives the kind, the name, the role, the group and the items of the mark,
also in an encoding of a guide and of the root group. `item.items` gives
the marks of a group item. An item of a guide gives the text and the place
that the layout of zuzu gives it. A property that an encode of the spec
names is undefined until the encode sets it, as in vega.js. The place is
in the frame of Vega for the parts of an axis. zuzu does not know that
frame for a legend or a title, so the place of their items goes in the
report, as does the size of an item of a guide. `item.bounds` is a known
difference and goes in the report. vega.js gives the bounds only from an
earlier pulse, after it draws the item, and zuzu draws a chart once.

A tooltip shows its value as vega.js shows it without a plugin (D61). A
tooltip whose value is the item itself shows the fields of the item in
the order that vega.js sets them. The defaults of the config show the
theme of zuzu (D12). A tooltip whose value is another part of the scene,
or the item of a guide or of the root group, goes in the report.

## Rendering

### SVG

The SVG writer comes first (D10). Its output is deterministic: the same scene
graph and the same fonts give the same bytes. The tests compare SVG files
against golden files, and a golden file is a file that holds the expected
output.

### okage through SVG

okage renders SVG data with `svg.Renderer`. One renderer, or one
`svg.FontDatabase`, is made once and shared, because it loads the fonts of
the system on its first call, in about 55 ms (okage D36). The renderer is
safe for concurrent use. `Chart.Image` passes the logger of
`WithRenderLogger`, or else of `WithLogger`, to its renderer through
`svg.WithLogger`.

### okage directly

The okage peer measured the cost of the round trip on 2026-11-10, on an AMD
Ryzen 9 9950X, with a chart of 800 by 500 pixels that has 300 rectangles,
two axis lines and 10 runs of text:

| Step | Without text | With 10 runs of text |
| --- | --- | --- |
| parse the SVG | 0.39 ms | 0.89 ms |
| parse and render | 5.9 ms | 8.6 ms |

The parse is 7 to 10 percent of the total, and the rasterization is the rest.
A direct renderer saves about that much, and it skips the SVG writer. It
helps a program that draws many charts, and D11 builds it only when a
measurement on the corpus shows the gain. The measurement on the corpus, in
phase 6, found a larger gain.

The direct renderer draws with the root package of okage: `Pixmap.FillPath`,
`Pixmap.StrokePath` and `Pixmap.FillRect` with a `Paint`, `path.PathBuilder`
for the geometry, a `Transform`, and a `Mask` for a clip. These are the API of
the tiny-skia port, which is stable.

The tree of `svg` has no public constructors, and no builder is planned. A
builder differs from usvg, so it needs a decision of the okage
maintainers. zuzu does not ask for one.

### Text

Text is the hard part, for the layout and for the direct renderer. The layout
needs the width of each label before it places an axis or a legend. The
direct renderer needs the outlines of the glyphs.

The layout, the shaping and the fallback of fonts in okage are private.
zuzu does not parse SVG to measure text, because that defeats the purpose of
a direct renderer (D11). Instead, the okage peer writes the API that zuzu
needs, at the time that zuzu needs it: a way to measure a string in a font
and a size, and a way to get the outlines of its glyphs, with the same fonts,
fallback and shaping as the package `svg` of okage. The SVG output comes
first. Until the API exists, the measurement sits behind an interface in the
package `text`, and its first implementation estimates a width from the
characters of the string. A cache keyed by the text, the font and the size
holds each result. okage v0.3.0 gave `ShapeText` (okage D37), and the
direct renderer draws text with it, as phase 6 says. The layout still
measures with the estimate.

The fonts decide the output. A test that must give the same bytes on every
machine uses fonts that the test brings, and never the fonts of the system.
zuzu bundles IBM Plex Sans (D16), which the targets use. The package
`text/emoji` bundles Noto Color Emoji, which a caller passes with
`WithEmoji` (D32). The package `text/excalifont` bundles Excalifont, which
a caller gives to zuzu with `WithLookFont` for the look like Excalidraw
(D40). The packages `text/mono`, `text/humanist`, `text/serif` and
`text/rounded` bundle four other fonts, which a caller gives to zuzu with
`WithFont` (D58). A scheme can name one of the four kinds (D62).
`WithFonts` gives zuzu the font files of a file system, such as the font
folders of the platform that the package `text/system` returns. A text
whose font names a family of the set draws in it, and the set draws each
character that no other font has (D62). Only a caller that gives
`WithFonts` the fonts of the system draws with them.

### The browser

A browser component comes later (D19). The scene graph is JSON, so a server
can send it, or the changes to it, over a stream. A small JavaScript renderer
draws it on a canvas, and the Go module embeds that JavaScript with
`go:embed`. The JavaScript is an asset that the browser runs. It is not code
that the Go module runs, so it does not conflict with D5.

There are two ways to split the work, and the choice is open question 4:

1. The server runs the spec and sends the scene graph. The browser only
   draws. The chart in the browser then matches the SVG of the server.
2. The server sends the spec and the changes to the data, and vega.js runs in
   the browser. The browser then has all of the interaction of Vega.

## Themes

A theme is a mode and a color scheme (D14). The mode, light or dark, sets the
neutral colors: the background, the text, the grid and the axes. The scheme
sets the colors of the data: ten categorical colors, the ramps, and a color
for a rise and for a fall. A caller swaps either one, and any scheme works
in either mode. [`STYLE.md`](STYLE.md) holds the tokens of both. The
`theme` of a source of Mermaid selects the dark mode or a scheme with the
colors of that theme, unless the caller gives a mode or a scheme (D32).

Many more schemes come from the styles of the package `styles` of transit:
the styles of chroma and the popular editor themes, each with its source
and under a license that MIT allows (D15, D58). The command
`test/cmd/schemes` writes them. A scheme from a style brings the background
and the text of that style for its mode, and a family of a light and a dark
style brings them for both modes. [`SCHEMES.md`](SCHEMES.md) lists them.
The targets draw two of the families, `catppuccin` and `solarized`.

Both parts become one Vega `config` object (D14). The config of Vega already
holds every default that a theme sets: the background, the fonts, the axes,
the legends, the title, the default for each kind of mark, and the color
ranges for categories, ordered values, ramps, diverging values and heat maps.
The order of precedence is: the mode and the scheme, then the `config` of
the spec, then the encoding of a mark. A theme of vega-themes, such as
`ggplot2`, is a JSON config, so zuzu reads it as it is.

The default look is the look of zuzu, not the look of Vega (D12). Some rules
of the look are not config values in Vega, such as the round corners of a
bar, a label at the end of a line, or a halo behind a label. Those are the
defaults of the zuzu renderer, and a theme can turn each one off.

`theme.Theme.Config` gives the config of a theme. The runtime applies the
config of every mark and of each type of mark to each property that an
encoding does not set, with no fill and no stroke when the encoding sets
either, and then the styles of the mark, as Vega does. The compiler of
Vega-Lite writes no color for a mark with no color of its own. It names a
style of the theme instead: `zuzu.fill`, `zuzu.stroke` or `zuzu.text`. It
also names `zuzu.point` for a point and `zuzu.bar.vertical` or
`zuzu.bar.horizontal` for a bar. The style of a bar holds
`zuzu.cornerRadiusEnd`, the radius of the end of the bar away from zero,
which the runtime gives only to the last bar of each stack. A spec turns it
off with `{"config": {"style": {"zuzu.bar.vertical":
{"zuzu.cornerRadiusEnd": 0}}}}`. A point of Vega-Lite is filled, as
`docs/STYLE.md` draws it, and `"filled": false` keeps it hollow. A point
smaller than 20 square pixels has no ring, because the ring covers it.

The config of the theme also names these rules of `docs/STYLE.md`, each a
property whose name starts with `zuzu.`, which a spec turns off with its
config:

- `zuzu.area` fills an area that stacks on no other with a gradient of its
  color, from 0.32 at its line to 0.02 at its base, draws a line of 2 on
  top, and marks its highest point with its value, and with its month when
  x is a time. `zuzu.area.stacked` draws the layers of a stacked area at
  0.88, with a line of the background between them.
- `zuzu.curve` draws a line or an area of Vega-Lite along x as a monotone
  curve.
- `zuzu.stackGap` opens a gap of 1.5 between the bars of a stack.
- The parts of a box plot of Vega-Lite take the color of their box: the
  box at the fill opacity of the theme with an outline of 1.5 and round
  corners of 5, the whiskers at 1.5, and the median at 2.5.
- `zuzu.largestFirst` draws the largest of a mark of symbols with sizes
  first, so that the small ones stay on top.
- `zuzu.endLabel` names the series of a line whose stroke comes from a
  scale at its last point, with a dot, in its color. The names move apart
  so that they do not overlap, and a legend of the stroke alone is left out
  when each of its values has a name. A closed line, such as the line of a
  radar, gets no name, and the legend names it (D35).
- `zuzu.reference` dashes a rule of Vega-Lite with one place, a reference
  line, and names its value where it starts. A mark of many rules draws
  data and keeps its look.
- `zuzu.hierarchy` draws the nodes of a hierarchy, the rows with depth and
  children that its transforms write, as the targets do. A rect of a group
  is its color at 0.14 with round corners of 6 and its name at the top
  left, and a rect of a leaf its color at 0.85 with corners of 3 and its
  name inside where it fits. A circle of a group is a tint, at 0.16 with an
  outline at the first depth and at 0.45 below, a leaf is at 0.85, and the
  root is the color of a panel. An arc is at 1, 0.7 and 0.42 by depth. A
  spec with a text mark of its own keeps its names.
- `zuzu.total` writes the total of a donut of Vega-Lite in its center, up
  to a size of 28.
- `zuzu.sankey` draws the links of `zuzu.sankeylinks` at 0.32 and the nodes
  of `zuzu.sankey` with round corners of 3.

The marks that these rules add have roles that start with `zuzu-`, and the
conformance check leaves them out, as it leaves out the guides.

The config of a spec also styles the guides, over the look of zuzu, as the
config of Vega does: `axis`, `axisX`, `axisY`, the axis of each orient and
`axisBand` style the labels, the title, the grid and the domain of an axis,
with the properties of the axis over them. `legend` styles the labels and
the title of a legend, and gives its orient, its direction, its columns,
its offset, its symbol and the length of its gradient. `title` styles the
title, `range` replaces a named range of the theme, and `background`
replaces the background. The compiler of Vega-Lite passes these parts of
its config on.

On 2026-11-11 the guides read these settings of a spec, where zuzu chose
the rules that Vega leaves to its renderer (D12):

- A legend with no `orient` is a row above the plot area, as
  `docs/STYLE.md` draws it. A legend with an `orient` goes there: `left`,
  `right` and `bottom` beside or below the plot and its axes, `top` with the
  row above, a corner inside the plot area at its `offset` from the edges,
  and `none` at its `legendX` and `legendY`. Legends at one place stack.
- A legend at a side or in a corner is a column, and a legend above or
  below is a row, unless its `direction` says otherwise. `columns` lays the
  entries out in a grid, each column as wide as its widest entry. The title
  is at the left of a row and above a column or a grid.
- The `encode` of a legend sets the properties of its `title`, `labels`,
  `symbols`, `gradient` and `entries`. An encode of the place of a part,
  such as the `x` of the labels, applies as in vega.js (D59 part 3). Each
  entry is then a group, with its symbol and its label in the frame of the
  group. A gradient and its labels share one group. After the encode, the
  layout places the entries from their bounds, then the title and the
  frame. The layout gives the place of the entries, of the title and of
  the legend itself, as vega.js does. So an encode of the `x` of the title
  or of the entries gives way to the layout, and an encode of the place of
  the legend goes in the report. A legend with no encode of a place draws
  as the look draws it.
- A legend of sizes draws its circles nested, sharing their lowest point,
  each with a line from its top to its label. No target draws one, so this
  is the usual design. When the largest circle is less than three labels
  high, the legend draws a row of circles, so that the labels have room.
- An axis reads `labelFlush`, true for a distance of 1 pixel, and
  `labelLimit`, 180 by default, as in Vega.
- The autosize `fit`, `fit-x` and `fit-y` render the chart again, with the
  plot area smaller by what the guides take, so that the whole chart has
  the size of the spec. The guides of a smaller plot can take another
  size, so a render that misses the size corrects it again, in three
  renders at most. With `"contains": "padding"`, the size of the spec holds
  the padding too, for `fit` and for `pad`.
- `WithSize` replaces the size of the spec, even one that a signal works
  out from a step, as Vega-Lite does for a discrete x. A diagram of DOT or
  Mermaid does not lay out again. Its drawing scales to fit in the size
  (D63).
- A graph of DOT or Mermaid can pack its connected parts in rows, at the
  ratio of `WithSize` or at 4:3, when its source or `WithPack` asks (D64).

The survey shows why a theme matters. Of the 14 other libraries in
`compare.html`, Vega-Lite, Vega, ECharts, ApexCharts, Mermaid, Highcharts and Matplotlib
switch to dark with one setting, and Observable Plot takes the text color of
the page. Chart.js, Plotly, Recharts, uPlot, Lightweight Charts and Graphviz
need each color set by hand.

## Diagrams

DOT and Mermaid compile to the same spec as a chart (D18), so that a
diagram uses the same themes, text and renderers as a chart.

Vega has no layered graph layout, which a flowchart needs. A layered layout
puts the nodes of a directed graph in ranks and keeps the edges short and
uncrossed. It is also called a Sugiyama layout. zuzu adds it as a transform
of its own, with a name that cannot collide with a transform of Vega, such
as `zuzu.layered`. zuzu writes its own layout from the documented algorithm and
does not port dagre, the layout that Mermaid uses (D6). D39 adds a copy of
dagro, a Go port of dagre, behind the same interface, for the diagrams of
Mermaid, and ELK in a separate module.

The parsers came first for the subset that a flowchart needs: nodes, edges,
labels, subgraphs and the direction of the graph. Mermaid has more than 30
kinds of diagram. Its charts, such as the pie, the xychart, the sankey, the
radar and the treemap, compile to Vega-Lite or to Vega, as phase 7 says.

## usql

`usql` makes a chart from a query with its `\chart` command today, through
`chartfmt`, goja and ECharts. zuzu can replace that stack. The work comes
much later, and the `usql` peer does it with this repository (D20). A result
set has typed columns, so zuzu can choose an encoding from the types: a date
or a time is temporal, a number is quantitative and a string is nominal. The
API takes a result set from the start, through `WithResultSet` (D24).
zuzu never imports `usql`. The dependency runs the other way.

## Conformance

The corpus of `vegagoja` is the test of compatibility (D17). It holds:

- 579 Vega-Lite specs, with an SVG from vega.js for 578 of them.
- The 578 Vega specs that vega-lite.js compiled from them.
- 87 Vega specs, with an SVG for 85 of them.
- 13 samples from Deneb, and the data files that the specs read.

Those files came from Vega-Lite 5.18.1 and Vega 5.29.0. The oracle makes them
again with the current releases, Vega-Lite 6.5.0 and Vega 6.4.5. The test
module runs vega.js in Node.js, as an oracle, and the module that a user
imports never does. The oracle gives vega.js the canvas of the npm package
`canvas` (D59). The canvas measures text with the fonts of the machine, so
the check compares nothing that depends on the measure of text.

zuzu does not reproduce the look of Vega (D12), so a comparison of SVG or
pixels with vega.js tells nothing. D17 decides what the comparison measures
instead: the meaning of a chart. These must match exactly, within a
tolerance for floats:

1. The structure of the Vega spec that `vegalite` compiles, against the one
   that vega-lite.js compiles: the same datasets by name, the same scales by
   name and type, and the same marks by name and type (D32).
2. The rows of each dataset after the transforms.
3. The type and the domain of each scale.
4. The number of items of each mark and the datum bound to each item.
5. A label whose format the spec gives.

These match as a relation, or within a tolerance: the position of each item
as a fraction of the domain of its scale, the colors of the categories, and
the tick values and the default formats where the spec does not set them.

Every report gives two numbers: the share of passes in the set of specs that
zuzu claims to support, and the share of passes in the whole corpus. A spec
that zuzu does not support counts as a failure in the second.

The look has its own tests. The output of zuzu has golden files, which catch
a change of the look, and a person reviews a change to them in a gallery, as
the targets are reviewed now. okage is tested apart from zuzu.

## Charts

The survey sorted the charts by how many of the 10 largest general libraries
draw each one without help. That order sets the order of work in phase 5 and
later.

| Tier | Charts | What the runtime needs |
| --- | --- | --- |
| 0 | line, area and stacked area, bar (grouped, stacked, horizontal), scatter and bubble, pie and donut, heat map, histogram, layers with two y axes | the marks rect, line, area, symbol, arc, rule and text. The transforms stack, bin and aggregate. Linear, log, time, band, point and ordinal scales |
| 1 | box plot and error bars, radar, choropleth map, treemap, sunburst, sankey, funnel, candlestick, violin, density and regression, streamgraph, gauge, small multiples, waterfall | the transforms quantile, kde, regression, loess, stratify, treemap and partition. Polar layout, projections, facets. A time scale that skips the days with no trade |
| 2 | parallel coordinates, chord, force graph, tree, circle packing, beeswarm, contour, hex bins, word cloud | one layout transform each: pack, tree, force, contour, hexbin, wordcloud |
| 3 | flowchart and other layered graphs, from DOT and Mermaid | the layered layout and edge routing (D18) |

Vega has the transforms for most of tiers 1 and 2. It has no sankey, no
layered layout and no time scale that skips days. zuzu adds those as its own
transforms and scales, with names that cannot collide.

## Phases

The order of the phases follows the advice of three other models, which
are summarized under External review below. Each phase has an exit criterion
that a test measures.

### Phase 0. The repository and the harness

The documents, the skills and the tests that check them. The CI workflow and
the lint configuration. The first commit goes straight to `main`, when the
maintainers say so. The corpus in the test module, with the license file of
each source beside its files, and an inventory that
lists the features each spec uses: its marks, its transforms, its
expression functions and whether it binds events. The oracle that writes the
references of D17 for each spec with vega.js: the compiled spec, the
datasets, the scales and the bound items.

Exit: CI passes, the inventory exists, and the oracle writes the references
for the whole corpus. No code of the package exists.

Phase 0 was done on 2026-11-10. The tests of the documents, the lint
configuration and the CI workflow exist. The corpus holds 679 specs, and 540
are in the first target. The oracle writes their references with no failure.
[`../test/README.md`](../test/README.md) says how to run each tool.

### Phase 1. The scene graph and the SVG writer

The Go types of the scene graph, their JSON form, and the SVG writer. The
theme types: the two modes, the color schemes and their config (D14). An
image through okage.

Exit: scene graphs built by hand for the tier 0 targets render to SVG that a
person accepts against the targets in a gallery, in both modes and in every
scheme. Their golden files exist, and okage renders each one.

Do not start the runtime yet.

On 2026-11-10 the packages `scene`, `theme` and `svg` exist. `scene` reads
and writes the scene graph of vega.js. `theme` holds the two modes and the
four schemes, and a test checks them against [`STYLE.md`](STYLE.md). `svg`
draws every kind of mark of Vega but `shape`, with the curves, the symbols
and the arcs of d3-shape, and its golden files render in okage. The tier 0
targets are golden tests as scene graphs, and `docs/targets/compare.html`,
which the test module writes, shows each target beside the output of zuzu.
A maintainer accepted that page on 2026-11-11, so phase 1 is done. The
writer draws the mark `shape` as a path, since phase 5.

### Phase 2. Text

The `text` interface with the estimate and its cache, the fonts of the tests,
and the truncation of a label to a limit. The okage measurer comes when the
okage peer has written its API (D11).

Exit: the same scene graph gives the same bytes twice, and the estimate is
within a stated tolerance of the widths that a browser measures for the
labels of the targets.

Phase 2 was done on 2026-11-10. The package `text` embeds IBM Plex Sans 1.1.0
in the weights 400, 500 and 600, with its license (D16). Its estimate sums
the advance widths of the font. Over the 182 labels of the tier 0 targets,
it differs from the shaped and kerned layout of okage by 0.14 pixels on
average and by 1.49 pixels at most, within the tolerance of one pixel or two
percent that `TestEstimateIsCloseToOkage` holds. okage is the reference
rather than a browser, because okage draws the output of zuzu. The SVG writer
cuts a text to its limit with the estimate.

### Phase 3. Static Vega

The `vega` types and their parser, the expression language (D9), the
formats, the dataflow with the core transforms, the scales, the axes, the
legends, the title, the size of a view and the facets.

Exit: the datasets, the scales and the bound items match the references of
vega.js (D17) for a stated share of the Vega specs in the first target. The
share is set at the start of the phase, from the inventory.

Do not build signals that bind events.

No share was set at the start of the phase. This plan proposed one, and
the maintainers accepted it on 2026-11-10 (open question 13). The check
runs over the 540 specs of the first target: the 70 Vega specs, and the
Vega specs that vega-lite.js compiled from the 470 Vega-Lite specs, which
the references hold. The transforms of tiers 1 and 2, the projections and
topojson come in phase 5, so the specs that need them fail here. The exit
is that 80
percent of the specs match in all three checks, and that 85 percent of the
datasets, 90 percent of the scales and 90 percent of the marks that draw
data match.

On 2026-11-10 the code of phase 3 exists, and `go run ./cmd/conform` in the
test module measures it, with the fixes that phase 4 brought:

| Check | Match | Of |
| --- | --- | --- |
| specs, in all three checks | 462 (85.6%) | 540 |
| datasets | 1113 (90.6%) | 1228 |
| scales, by type and domain | 1329 (97.2%) | 1367 |
| marks that draw data, by the data of their items | 3707 (95.2%) | 3893 |

Every spec runs. In the loose mode, the report names each feature that zuzu
skipped. The most common are the mark `shape` with its geographic
transforms, and the transforms `density`, `geojson`, `geopoint`, `kde`,
`stratify` and `regression`, all of phase 5. Most of the other differences
come from vega.js itself. A dataset of vega.js that derives from another
and changes its rows, such as with a `formula` or a `stack`, changes copies
of them. So no transform of one dataset adds a field to the rows of
another, and zuzu copies a row before it changes it, as vega.js does (D32).
`docs/BACKLOG.md` lists what is left.

The phase holds these packages:

1. `vega` reads and writes every spec of the corpus and gives back the same
   JSON.
2. `expr` parses the grammar of vega-expression. It matches vega.js on 263
   expressions that `test/oracle/exprs.mjs` evaluates, with the functions of
   colors.
3. `format` matches d3-format on 1176 numbers, d3-time-format on 820 times
   and 42 parses, and `Date.parse` on 32 dates. `test/oracle/formats.mjs`
   writes the cases.
4. `dataflow` reads JSON, CSV, TSV and DSV, and runs 20 transforms.
5. `scale` holds the scales of Vega and their ticks.
6. `layout` draws the axes, the legends and the titles in the look of zuzu.
7. The root package runs a spec: it works out each signal, dataset and scale
   when something first asks for it, builds the marks and the facets, and
   grows the canvas to hold the guides, as the autosize `pad` of Vega does.

The conformance job of CI runs the oracle and fails when a share falls
below the exit. Phase 3 was done on 2026-11-10, when the maintainers
accepted the share.

### Phase 4. Vega-Lite

The `vegalite` types and the compiler to `vega`, for Vega-Lite without
selections and parameters that a person changes.

Exit: the compiled spec matches the reference of vega-lite.js, and the
datasets, the scales and the bound items match (D17), for a stated share of
the Vega-Lite specs in the first target.

The share is set at the start, on 2026-11-10, over the 470 Vega-Lite specs
of the first target. zuzu compiles each spec itself, runs its own Vega spec,
and compares the result with the references, as phase 3 does:

1. 60 percent of the specs match in all three checks.
2. 70 percent of the datasets, 80 percent of the scales and 75 percent of
   the marks that draw data match.
3. The compiled spec has the same structure as the one of vega-lite.js for
   50 percent of the specs: the same datasets by name, the same scales by
   name and type, and the same marks by name and type. The share of specs
   whose JSON is the same is reported, with no exit, because D32 compares
   the structure only (open question 14).

The specs that need the transforms of phase 5 count against the share, as
in phase 3.

On 2026-11-10 the package `vegalite` reads every Vega-Lite spec of the
corpus and writes it back with the same JSON. Its compiler handles a single
view, a layer, a facet by row and column, a wrapped facet, a repeat and a
concatenation: the data, the transforms of Vega-Lite, the bins, the time
units, the aggregate, the stack, the marks, the scales, the axes, the
legends, the headers and the parameters with a value, with the names of the
fields that Vega-Lite gives. The runtime lays out the cells of a facet and
of a concatenation in a grid. `go run ./cmd/conform -vl` in the test module
measures it:

| Check | Match | Of | Exit |
| --- | --- | --- | --- |
| specs, in all three checks | 401 (85.3%) | 470 | 60% |
| datasets | 903 (85.3%) | 1059 | 70% |
| scales | 1139 (95.5%) | 1193 | 80% |
| marks that draw data | 2460 (91.0%) | 2702 | 75% |
| the structure of the compiled spec | 420 (89.4%) | 470 | 50% |

Each check meets its exit. Phase 4 was done on 2026-11-10, when the
maintainers accepted the share. `TestPhase4Share` in the test module fails when a share falls below
its exit, and the conformance job of CI runs it.

The composite marks `boxplot`, `errorbar` and `errorband` expand into
layers over the aggregated fields that Vega-Lite names, such as
`lower_box_x` and `mid_box_x`. Like vega-lite.js, the compiler merges the
datasets of sibling views that have the same transforms, and the
aggregates of sibling views that have the same group by fields. The
check of datasets leaves out the names that a group of the reference also
defines, since vega.js answers those with the data of the last group, so
it counts 1059 datasets. The largest parts of what fails are the maps and
the transforms of phase 5, the random numbers of a sample and of a
bootstrap, a facet or a concatenation inside a concatenation, and the
numbers of some datasets.

### Phase 5. Tier 1 and tier 2

The transforms and the scales of tiers 1 and 2, in the order of the table
above, with the projections of `geo`. Then the sankey of zuzu and the time
scale that skips days.

Exit: a stated share of the whole corpus passes, and each chart of tiers 1
and 2 draws its target from a spec.

This plan proposes the share at the start of the phase, on 2026-11-10, as
phases 3 and 4 did, for the maintainers to accept. The whole corpus holds
679 specs. The 139 specs outside the first target bind events or lack their
data, so they count as failures, and at most 540 specs, 79.5 percent, can
pass. The exit is that 75 percent of the whole corpus, 510 specs, match in
all three checks of `go run ./cmd/conform`, and that the Vega-Lite check
of `-vl` stays above the exit of phase 4.

On 2026-11-10, at the start of the phase, 474 specs match: 69.8 percent of
the whole corpus. The features that the report names most often are the
mark `shape` with the transforms `geojson`, `geopoint` and `graticule` and
the format topojson, then `density` and `kde`, then the hierarchy
transforms `stratify`, `tree`, `treelinks`, `pack` and `partition`.

On 2026-11-10, after the transforms of statistics, of hierarchies, of
geography and of contours, 536 specs match: 78.9 percent of the whole
corpus, above the share that this plan proposes. The Vega-Lite check of
`-vl` matches 461 of 470 specs, 98.1 percent. Four specs of the first target
still differ in the Vega check:

- `density-heatmaps`: vega.js in Node.js has no canvas, so its heatmap
  fails and the reference holds no rows.
- `flight-passengers`: the autosize `fit` shrinks the width around a long
  title, which follows the measure of text and the layout of zuzu (D12).
- `bar_grouped_thin` and `bar_grouped_thin_minBandSize`: a domain sorts
  numbers and strings together. JavaScript compares them in a way that is
  not transitive, so the order follows the sort of V8.

The nine specs that differ in the Vega-Lite check are those two and seven
whose datasets vega-lite.js numbers or merges by rules that no document of Vega-Lite describes and that zuzu
does not find yet: `bar_heatlane`, `concat_population_pyramid`,
`facet_bullet`, `repeat_child_layer`, `repeat_histogram_flights`,
`wheat_wages` and the Deneb `variance-chart`.

On 2026-11-25 zuzu sorts a domain of mixed values as V8 sorts it, and the
compiler puts the formulas that flatten the fields of a facet in one
dataset that every layer reads, as vega-lite.js does. Then 538 specs match
the Vega check, and only `density-heatmaps` and `flight-passengers`
differ. The Vega-Lite check matches 464 of 470 specs, 98.7 percent, and
every one of its 1193 scales.

On 2026-11-26 the oracle installs the npm package `canvas` (D59). vega.js
then draws the heatmap of `density-heatmaps`, the label of
`labeled-scatter-plot` and the word cloud of `word-cloud`, and measures
text with the canvas. 18 references change:

- `density-heatmaps` now holds the 3 rows of its dataset `density` and
  the 3 image items of the cells. The image of each row differed from
  vega.js in some pixels. A rounded linear scale of zuzu rounded a
  position near a half, such as 167.49999999999997 in vega.js, to the
  other side, so the counts of the grid of `kde2d` differed. zuzu now
  interpolates a number as `a*(1-t) + b*t`, the form that d3 documents,
  and the pixels match.
- `contour-plot` now holds the path mark of its contours and the entries
  of its legend. They were missing while vega.js failed on its heatmap.
  zuzu draws them.
- `flight-passengers` has another domain of `x`, because the width that
  the autosize `fit` leaves depends on the measure of text. The check now
  compares the middle of such a domain, as `test/README.md` says.
- The other 15 change only the bounds of a text, the places that follow
  from them and the ids of the operators of vega.js, which the check does
  not compare.

`word-cloud` reads random numbers, so the check compares only its counts,
and the reference does not change. With these, all 540 specs match the
Vega check. The Vega-Lite check does not change. vega.js does not know
the projection `airy` of `projections`, but the oracle and `svg.mjs`
register it with the other projections of D52, so the original draws it.

The dataset `source_0` of `bar_heatlane` has 11 rows in zuzu, where
vega.js has 10. vega-lite.js moves the filter of invalid values of its two
layers into `source_0`. zuzu keeps a filter in each layer, because merging
such filters in every spec makes 7 other specs differ. This is a known
difference (D58).

zuzu chose these rules where the documents of Vega say nothing (D6):

- `kde`, `density` and `regression` read a missing value as 0, as the
  arithmetic of JavaScript does, in the estimate and in the counts.
- `wordcloud` does not measure text. A word is a box 0.6 of its size wide
  for each letter and 0.7 of its size high, and the layout places the boxes
  without overlap. A word that does not fit is hidden, as in Vega.
- `heatmap` writes its image as a PNG in a URL of data.
- The oracle finds the specs that read random numbers by two runs with two
  seeds, and the check compares only their counts (D28).
- `force` runs its iterations at once, as the static mode of Vega does,
  since zuzu draws a still image. Its nbody force sums over every pair,
  the exact form of the approximation of Barnes and Hut.

D30 named the transforms and the scale that zuzu adds. `zuzu.sankey`,
`zuzu.sankeylinks`, `zuzu.sankeylabels`, `zuzu.chord`, `zuzu.chordribbons`,
`zuzu.hexbin` and the scale `zuzu.trading` exist. Each of the 22 targets of tiers 1 and 2 has a
Vega spec in `test/testdata/targets`, which zuzu draws in the strict mode
with no issue, and a test runs them. A spec follows its target where Vega
has the means. The streamgraph stacks around the middle, because Vega has
no offset that wiggles, and the violin estimates with the Gaussian kernel
of `kde`.

On 2026-11-11 the transform `label` exists, and phase 5 is done. vega.js
needs a canvas for `label`. The oracle has one since D59, but a reference
holds no place of an item, so a test of the package `dataflow` checks the
places instead. zuzu chose these
rules where the documents of Vega say nothing (D6):

- A label covers no pixel that a mark to avoid or an earlier label covers.
  A bitmap with one cell for each pixel holds them. The bounds of an item
  mark it, a line and a trail mark the cells along their path, and an area
  marks the cells inside its shape.
- zuzu measures a label as the writer draws it, with the fonts of zuzu.
- Each offset tries each anchor in order, and a label takes the first place
  that is free and inside the size. A label in the middle needs only to fit
  inside its item and to cover no earlier label.
- The methods `floodfill` and `reduced-search`, and the parameters
  `lineAnchor` and `markIndex`, are issues in the loose mode.

On 2026-11-11 the format topojson also reads a mesh: the arcs of an object,
each once, joined end to end into one MultiLineString, with the filter
`interior` or `exterior`. The lines join and come in the order that the
reader of vega.js gives, and a test in the test module compares them on the
maps of the corpus. The spec of the choropleth target draws the borders of
the states from the mesh, as the target does.

A mark of a Vega spec that sets neither a fill nor a stroke takes the paint
that the config of Vega gives it, in the colors of the theme: the first
color of the categories, or the text color for a rule and a text.

### Phase 6. The direct okage renderer

Measure first. If the corpus renders faster through `raster` than through
SVG and okage, build it (D11).

Exit: the image of each chart is the same as the image through SVG, within
the tolerance of okage D31, and the time saved is measured and written down.

On 2026-11-11 the measurement came first. `test/cmd/rasterbench` times each
step of the image of each of the 540 specs of the first target, on an AMD
Ryzen 9 9950X:

| Step | okage v0.2.0 | okage v0.2.1 |
| --- | --- | --- |
| the scene | 2.8 s | 2.8 s |
| the SVG writer | 0.3 s | 0.3 s |
| the parse of okage | 14.5 s | 1.4 s |
| the rasterization of okage | 3.7 s | 3.7 s |
| the share of the writer and the parse in the image | 80 percent | 31 percent |

The parse was slow because okage computed the sine, the cosine and the
other functions of an arc with math/big, at about 9 microseconds a call. A
path with arcs took about 250 microseconds to parse, and a symbol, a slice
of a pie and a rect with round corners each have arcs. The okage peer
found the cause, and okage v0.2.1 holds the fix. zuzu requires v0.2.1 or
later.

Either way the gain is larger than the 7 to 10 percent of the estimate
above, so `raster` exists. It draws every mark but text with the drawing of
okage, from the same geometry as the SVG writer, which `internal/shape`
holds. Without text, the 540 specs draw in 2.9 s directly, against 18.4 s
through SVG with okage v0.2.0, and 4.6 s with v0.2.1: 37 percent less
time. No spec differs from its image through SVG in more than 1 percent of
its pixels, by the metric of okage D31, and the worst differs in 0.5
percent. A test of the test module checks this on the whole corpus.

These rules make the images match, because okage draws them so:

- An item with an opacity below 1 draws into a layer over its bounds, which
  goes onto the image with that opacity.
- A group that clips draws its marks into a layer, which goes onto the
  image through the mask of its clip, once.
- An arc of path data becomes cubic curves, at least four for a whole turn,
  more for a radius above a few hundred pixels.
- A gradient spans the tight bounds of its path.

The direct renderer draws text with the API of okage D37, in okage v0.3.0:
`ShapeText` gives the width of a run of text and the outlines of its
glyphs, with the fonts, the fallback and the shaping of the package `svg`
of okage. The layout of a text item, its place, its baseline, its anchor,
its lines and its limit, moves to `internal/shape`, so that both renderers
place it the same way. A line loses its extra white space first, as a
`text` element of SVG does. A halo, the stroke of a text, draws under its
fill. A text of more lines draws its first line on its baseline, for each
baseline, and each other line one line height below the one before it,
as vega.js draws it. The bounds of a text follow. A diagram that places
the lines of a label as a block, by their middle, gives the text the y of
its first line, with `graph.FirstLine`.

With the text and the bundled fonts, the 540 specs draw in 4.3 s directly
and in 6.0 s through SVG with okage v0.3.0: 29 percent less time. No spec
differs from its image through SVG in more than 1 percent of its pixels,
and the worst differs in 0.5 percent. A test of the test module checks the
whole corpus with its text, and CI runs it. `Chart.Image` draws with the
direct renderer and the bundled IBM Plex Sans.

On 2026-11-11 phase 6 is done.

### Phase 7. DOT and Mermaid

The graph model, the layered layout, the DOT parser and the flowchart of
Mermaid (D18).

Exit: a set of fixtures for each language, with references from Graphviz
and from Mermaid.

The maintainers accepted D31, the design of phase 7, on 2026-11-11.

The package `graph` holds the model of a diagram, the layered layout and
its compile to Vega. The layout ranks the nodes by network simplex, orders
each rank by the weighted median, keeps each cluster in one block with a
border in each rank, and places the nodes by the four alignments of Brandes
and Köpf. An edge draws as a B-spline through the points of its chain, and
its label sits on the curve. A record of DOT is a box of fields, and an edge
to a port ends at its field. `docs/DIAGRAMS.md` lists the parts of DOT and
of Mermaid that zuzu reads.

The package `icon` reads icons of Iconify and of SVG, and cleans an SVG.
The transform `zuzu.icon` gives an icon of one color as a path, and another
icon or an image as a URL of data, which the SVG writer writes once in its
definitions. The direct renderer draws a PNG, a JPEG and an SVG. Four packs
are bundled under `icons/`.

A node of a flowchart or of a state diagram can hold a whole diagram (D68).
The spec keeps the inner spec in `zuzu.diagrams`, and a render draws it
first and joins its scene to the outer scene.

The test module checks fixtures of DOT and of Mermaid against `dot -Tjson0`
and `mmdc`, and every bundled icon against `@iconify/utils`. On 2026-11-12
it holds 53 fixtures of DOT and 85 of Mermaid: flowcharts, and state, class,
entity relationship, requirement and agentflow diagrams. `test/README.md`
says how to write the references again.

The nine charts of Mermaid that D31 names compile to Vega-Lite or Vega in
`graph/mermaid`, each with its fixtures. The plan of a gantt is worked out
in Go, and its fixtures, 19 on 2026-11-25, give the same start and end of
each task as mermaid.js. An axis of time reads a `tickCount` of an interval and a step.
The known gaps are in `docs/BACKLOG.md`, under "Phase 7".

On 2026-11-11 phase 7 is done.

Later on 2026-11-11, DOT gained labels of HTML through the package `html` of
okage v0.4.0, sides of ports, and `margin`, so that the schemas that dbtpl
writes draw. The root package gained `Sniff` and `WithBackground` for
programs that detect and draw a file, such as iv.

On 2026-11-12 zuzu draws every kind of Mermaid 12.3, in the order that
D32 set. Of the 2811 files of the corpus of mermaid-go-renderer, it draws
2808, and 2732 with no issue. The swimlane diagram lays out with the
parameters `lanes` and `laneEdges` of `zuzu.layered`, which then waited for
a review (open question 29). The maintainers accepted them on 2026-11-20
(D35).

### Phase 8. The browser

The scene graph as a stream, the JavaScript canvas renderer that `web`
embeds, and the updates of live data (D19).

Exit: a page updates a chart from a stream of rows, and its first frame
matches the SVG of the server.

### Phase 9. usql

With the `usql` peer (D20).

## External review

Gemini 3.1 Pro, GPT-6 Astra and DeepSeek V4 Pro each received the
requirements and the corpus on 2026-11-10 and proposed the phases. This is
where they agreed:

1. Target static Vega first, with the Vega-Lite that compiles to it. Leave
   signals that bind events, and the reactive dataflow, for later. All three
   said this, and D7 follows it.
2. Write the expression language as a parser and a tree walker in Go, by
   hand. Do not run a JavaScript engine for it. All three said this, and D9
   follows it.
3. Fix the scene graph before the runtime, and test the SVG writer first.
   Gemini and Astra said this, and D8 and phase 1 follow it.
4. Compare structure before pixels. Pixels differ with the fonts, so a
   comparison of pixels alone gives false failures. All three said this.
   D17 went further after D12 and compares no pixels with vega.js at all.
5. Bundle a font for the tests, because the fonts of a system change the
   layout. Gemini and DeepSeek said this, and D16 bundles IBM Plex Sans.

This is where they disagreed, and what the plan does:

1. Astra said to cut the browser component, because it needs JavaScript.
   The plan keeps it, because the JavaScript runs in the browser and is not
   code that the Go module runs.
2. DeepSeek put the rasterizer in its own phase. okage exists, so the plan
   needs no such phase.
3. Gemini put the themes after the Vega-Lite compiler. The plan puts the
   theme types in phase 1, because the maintainers asked for light and dark
   from the start, and a theme is only a config value.
4. Astra asked for the eligible set and the whole corpus to be reported
   apart, and for okage to be tested apart from zuzu, so that one defect does
   not hide another. D17 takes both.

After D12, Gemini and DeepSeek were asked on 2026-11-10 what a comparison
with vega.js still measures when the look differs on purpose. Both said to
compare the meaning: the compiled spec, the datasets after the transforms,
the domains of the scales and the data bound to each item, exactly, and the
positions only as fractions of a domain. They disagreed on the ranges of the
scales. DeepSeek said to compare them exactly, and Gemini said that they
depend on the layout. D17 follows Gemini, because a range is a size in
pixels.

The okage peer answered four questions about rendering on 2026-11-10. Its
measurements are under Rendering above. Its advice on text no longer
applies, because the maintainers rejected the parse of an SVG fragment
(D11).

Gemini and DeepSeek reviewed a draft of D30 on 2026-11-10: the transforms
and the scale that zuzu adds for the sankey, the chord diagram, the hex bins
and the candlestick. D30 took these leads:

1. Both asked for a key of the nodes, so that the links of a sankey find
   their nodes. D30 adds `nodeKey`.
2. Gemini asked what a cycle of links does. D30 makes it an error.
3. Gemini asked whether a chord diagram is directed. D30 adds `directed`,
   and says what a link each way draws.
4. Gemini asked which radius the ribbons take. D30 says it is the inner
   radius of the arcs.
5. Both said that the domain of the trading scale must be the list of the
   days, not an extent. D30 says so.
6. Gemini asked where a tick goes when a boundary falls on a day with no
   trade. D30 moves it to the next day of the domain.
7. DeepSeek asked for `nodeSort` and `linkSort` in place of a plain `sort`,
   and asked how a candlestick draws. D30 takes the names, and draws a
   candlestick with a rule and a rect.

D30 did not take these:

1. DeepSeek said that a transform that reads another dataset by name is not
   an idiom of Vega. It is: `lookup` and the link force of `force` do so.
2. DeepSeek asked for names such as `zuzuSankey`. D6 sets the prefix
   `zuzu.`.
3. Gemini asked for the hex bins to read scales by name. `kde2d` of Vega
   reads pixels through expressions, and D30 does the same.
4. Gemini asked for the hours of a session inside a day. D30 leaves them
   out, since no target needs them.

Gemini 3.1 Pro and DeepSeek V4 Flash reviewed a draft of D31 on
2026-11-11: the parsers of DOT and Mermaid and the transform
`zuzu.layered`. DeepSeek V4 Pro did not answer in time, twice. D31 took
these leads:

1. Both said to make one transform that writes one dataset of nodes,
   edges and clusters, with a field of the kind, which the marks filter.
   The draft had two transforms that each ran the layout. D31 has one.
2. Both said to place the nodes across the ranks by Brandes and Köpf,
   which is simpler than network simplex and good for 5 to 200 nodes.
3. Both said that keeping the nodes of a cluster together in each rank is
   not enough. D31 nests the clusters, moves a cluster as a block, keeps
   room for its padding and its title, and gives an edge that leaves a
   cluster a dummy node on the border.
4. Both said that the ranks of dot are not a sound reference, since the
   best ranks are not unique. D31 checks the hard rules, the crossings and
   the length of the edges instead.
5. Gemini said that records and ports are common in real diagrams of DOT.
   D31 reads them. Labels of HTML came later, through okage (okage D38).
6. Both listed the traps of the grammar of Mermaid: `end` as the key of a
   node, the two forms of the text of a link, the delimiters of the shapes,
   and statements that end at a semicolon or a new line. D31 writes the
   grammar of each subset down and tests it against `mmdc`.

D31 did not take this:

1. Gemini said to generate the parser of Mermaid with a tool such as goyacc
   or pigeon. zuzu writes its parsers by hand, as `expr` does, and a
   grammar in a document holds the subset. A lexer with modes handles the
   text of a link.

The maintainers then asked for a survey of Mermaid, which is in
`docs/survey/mermaid.md`, and D31 took its leads: Mermaid 12.3.0, the shapes,
the icons and the images of its flowchart, its front matter, and its charts.
Gemini 3.1 Pro and DeepSeek V4 Flash reviewed those additions on the same
day. D31 took these leads:

1. Both said that an icon as an image costs a parse each time and grows the
   SVG. D31 draws an icon of one color and of paths alone as a path mark,
   writes each other icon once in the definitions of the SVG, and keeps it
   in the direct renderer.
2. Both said to set the color of an icon by reading its SVG, not by
   replacing text, and to clean every SVG of an icon or of an image of
   scripts, `foreignObject`, handlers of events and references outside it.
3. Both said that `layout: elk` must not pass in silence, since ELK routes
   edges in its own way. D31 reports it. D32 later made it a hint, which
   zuzu accepts with no issue.
4. DeepSeek said that an SVG that names the URL of an image makes its
   viewer fetch it. D31 draws a box with the label instead, and never writes
   a URL from outside.
5. Both said that a gantt is a plan to work out, not marks. D31 works out
   the start and the end of each task in Go, and checks them against
   mermaid.js.
6. DeepSeek said that the attribution of CC BY 4.0 must reach the one who
   shares an image. The package `icons/fa` gives it as a value, and the SVG
   names it in its metadata.

D31 did not take this:

1. Gemini said to bundle no Font Awesome, since its license asks for
   credit. The flowcharts of Mermaid name `fa:` most often, so D31 keeps it
   as a package that a program imports by choice.

On 2026-11-22 Gemini 3.1 Pro, GPT-6 Astra and DeepSeek V4 reviewed the
plan of D39: copies of dagro, elk-go and rough-go, and the place of a look
drawn by hand. DeepSeek V4 Pro timed out twice, so DeepSeek V4 Flash
answered. The okage peer answered for okage. This is what each one said:

1. Gemini said to keep `zuzu.layered` alone, because Mermaid moves toward
   ELK and a match of the places of dagre is a trap. If the maintainers want
   that match, add dagro for Mermaid only. It said to leave ELK out, and to
   copy dagro and rough-go into `internal/` if the maintainers amend D6
   and D32. It said the look is a pass from scene to scene.
2. Astra said to keep `zuzu.layered` and add dagro for Mermaid, but only
   after a spike shows that dagro draws closer to mmdc. It said that dagre
   0.8.5 is not Mermaid 12.3, because Mermaid builds its graph and wraps its
   clusters in its own way, so the spike must compare the whole pipeline
   with mmdc. It said to leave ELK out at first, then to add its layered
   algorithm alone as an optional module. It said to import dagro and
   rough-go as pinned modules first, and to copy only when zuzu must change
   them. It said the look is a pass from scene to scene, backed by a package
   of geometry, with a seed from the identity of an item and never from the
   order of a walk, and room for a stroke to wobble.
3. DeepSeek said to keep `zuzu.layered`, and to add dagro as an optional
   module for Mermaid. It said to keep ELK out of the core. It said to
   import, not copy. It said the look is a path effect in the renderer, so
   that the scene stays free of style.
4. The okage peer said the look belongs in zuzu, as a pass from scene to
   scene. The SVG writer needs the same geometry as `raster`, okage has no
   path effect but the dash, and a sketch gives more than one path for each
   shape. It said that a package of okage cannot be internal for zuzu. It
   said to stop a fused multiply-add in each copy, as okage does (okage
   D16), and to draw each set of strokes as one path, so that an alpha
   stroke does not darken where its lines cross.

D39 follows the majority on the look, because the SVG writer of zuzu is a
renderer too, and a path effect needs the same code in two renderers.
It follows all of them on ELK and proposes a separate module. It copies
dagro and rough-go, as the maintainers asked, because zuzu must change each
of them for the seeds, for D29 or for TinyGo.

On 2026-12-18 Gemini 3.8 Flash and GPT-6 Astra reviewed the shape of the
command `zuzu` of D65. DeepSeek V4 Flash did not answer, because its account
had no balance. The first draft wrote each output beside its input, and took
a folder in `--output` for several inputs. This is what each one said:

1. Gemini said to write to the standard output by default, as `dot`,
   `vl2svg` and `jq` do, because an output beside its input changes a
   checkout and differs from a pipe. It said to take a folder only with a
   flag of its own, to refuse a binary format to a terminal, to give `-s` to
   the scale and `-w` to the width as mmdc and vl2png do, and to exit with 1
   when any input fails while the other inputs still draw. It also named a
   file of CSS, the config of Mermaid and of Vega, the size of a page of
   PDF, and the attributes of `dot -G`, which the first release does not
   have.
2. Astra said the same of the standard output and of the flag for a folder,
   and to keep `--output-dir` long, because `-O` of `dot` names its outputs
   on its own. It said to check every path and every name of an output
   before the first render, to write an output into place by a rename, to
   reject a negative size or scale, to say that `--quiet` drops only
   warnings, to bound the size of an input and of a load over http, and to
   make a PDF one page at the size of the drawing in the first release.

D65 follows both on the output, the short flags, the exit code and the
checks before the first render, and Astra on the PDF and the limits. It
leaves the file of CSS, the configs and the attributes of `dot -G` for later.

Gemini 3.1 Pro and GPT-6 Astra were asked on 2026-12-27 how a label can hold
more than one style, for D67. DeepSeek V4 Pro did not answer, because its
account had no balance. Both chose optional runs in the text item of the
scene, with the plain text beside them:

1. Gemini said that a text item for each run fails for an axis and a legend,
   and that a list of runs as a value breaks the bindings of a spec. It named
   the ellipsis over runs and the difference between the font of a browser
   and the font that zuzu measures as the largest risks.
2. Astra said the same, and to use one layout for every renderer, so that no
   renderer places runs on its own. It said to draw every halo before any
   fill, to anchor a line by its whole width, to keep the keys of a scale
   apart from the text that draws, and to define what a tag that is not
   closed does.

D67 follows both.

Gemini 3.1 Pro and DeepSeek V4 Pro were asked on 2026-12-27 how a node can
hold a whole diagram, for D68. Both chose to keep the inner spec whole, to
draw it first, and to join its scene to the scene of the outer diagram:

1. Gemini said that the inner drawing must not draw a second background, that
   its random numbers must follow from those of the outer one, and that an
   error must give the line of the whole source. It proposed a mark and a
   transform that run the inner spec in the dataflow, in place of a map in
   the config.
2. DeepSeek said the same about the background, the random numbers and the
   lines. It said to limit the depth, to hold the inner drawing in a group
   that only moves it, and to allow an inner spec only in a node.

D68 follows both, apart from the mark and the transform of Gemini. Only a
node of a diagram can hold a spec, so a general mark has no other use.

## Open questions for the maintainers

A question keeps its number after it is answered, so that a reference to it
stays true.

1. Answered on 2026-11-10 by D9: scripting beyond the expression language
   runs in goja, in an optional package behind the same interface.
2. Answered on 2026-11-10 by D16: zuzu bundles IBM Plex Sans.
3. Answered on 2026-11-10 by D12: the default theme has the look of zuzu.
4. Does the browser component receive the scene graph from the server, or
   the spec and the data for vega.js? See "The browser" above. The maintainers
   left this to be decided later, on 2026-11-10, and again on 2026-11-25
   (D58), when phase 8 starts.
5. Answered on 2026-11-10 by D7: events are not in the first release, and
   can come at a later date.
6. Answered on 2026-11-10 by D6: zuzu follows the documented behavior and
   is not a port of Vega, Vega-Lite or dagre.
7. Answered on 2026-11-10 by D21: the names follow the advice of Astra and
   Gemini.
8. Answered on 2026-11-10 by D12 and D17: no comparison of layout with
   vega.js remains, so the way vega.js measures text does not matter.
9. Answered on 2026-11-10 by D22: `LICENSE` has the same copyright line as
   the other `xo` repositories, with the years 2015-2026, under the MIT
   License.
10. Answered on 2026-11-10 by D11: the okage peer writes the API when zuzu
    needs it, and the SVG output comes first.
11. Answered on 2026-11-10 by D14 and D15: the four first schemes stay, and
    many more come from the upstream themes that transit draws from.
12. Answered on 2026-11-20 by D35: zuzu bundles a monospace, a humanist
    sans, a serif and a rounded sans, each in an optional package, and a
    scheme can name one of them.
13. Answered on 2026-11-10: the share of phase 3 is accepted. 80 percent of
    the 540 specs of the first target match in all three checks of D17, and
    85 percent of the datasets, 90 percent of the scales and 90 percent of
    the marks that draw data match.
14. Answered on 2026-11-12 by D32: the first check of D17 compares the
    structure, the datasets, the scales and the marks by name and type, not
    the JSON of vega-lite.js.
15. Answered on 2026-11-10 by D30: D30 names the transforms and the scale
    that zuzu adds for the sankey, the chord diagram, the hex bins and the
    days with no trade, and their parameters.
16. Answered on 2026-11-11 by D31: the design of the diagrams of DOT and
    Mermaid and of the transform `zuzu.layered` is accepted.
17. Answered on 2026-11-12 by D32: zuzu adds the kinds of Mermaid in the
    order of their files in the corpus of mermaid-go-renderer, about five
    at a time, from requirement, gitGraph and block.
18. Answered on 2026-11-12 by D32: the edges of a diagram take a token Edge
    of `docs/STYLE.md`, darker than Axis.
19. Answered on 2026-11-12 by D32: zuzu reads a weight or a style from
    `fontname` and `fontFamily`, and accepts the rest of the name.
20. Answered on 2026-11-12 by D32: an emoji draws in color from Noto Color
    Emoji, in a package that a caller imports. Another missing character
    draws nothing and goes in the report.
21. Answered on 2026-11-12 by D32: the `theme` of Mermaid selects the dark
    mode or a color scheme of zuzu with the colors of that theme.
22. Answered on 2026-11-12 by D32: zuzu reads `description` as the
    description of the spec.
23. Answered on 2026-11-12 by D32: the changes to D30 are accepted.
24. Answered on 2026-11-12 by D32: `animate` draws the link dashed, with no
    issue.
25. Answered on 2026-11-12 by D32: the changes to D31 are accepted.
26. Answered on 2026-11-12 by D32: an item of the scene carries a link and a
    tooltip, and the SVG writer writes them.
27. Answered on 2026-11-12 by D32: the theme of the source applies by
    default, and a mode or a scheme that the caller gives wins over it.
28. Answered on 2026-11-12 by D32: the id of a commit of a gitGraph with
    no id comes from a hash, so that the same source gives the same image.
29. Answered on 2026-11-20 by D35: the maintainers accept the parameters
    `lanes` and `laneEdges` of `zuzu.layered`, and the fields `titleWidth`
    and `titleHeight` of a row of a cluster.
30. Answered on 2026-11-25 by D58: zuzu bundles IBM Plex Mono, Inter, IBM
    Plex Serif and Nunito.
31. Answered on 2026-11-20 by D36: zuzu draws the math of KaTeX in a label
    of Mermaid with the math layout of okage (okage D78), in STIX Two Math
    from an optional package that `zuzu.WithMath` adds. It draws each
    formula as a path in the scene, and reads the fonts with the copy of
    go-text in okage instead of `github.com/go-text/typesetting`.
32. Answered on 2026-11-22 by D39: the maintainers accept that D39 amends
    D6 and D32, so that zuzu can copy dagro, elk-go and rough-go with the
    rules for a copy that ivy has.
33. Answered on 2026-11-22 by D39: the code of ELK lives in a separate Go
    module of this repository under EPL-2.0, so that `github.com/xo/zuzu`
    stays MIT.
34. Answered on 2026-11-22 by D39: the copy of dagro starts at its HEAD,
    dagre 3.1.1.
35. Answered on 2026-11-22 by D39: zuzu copies dagro and rough-go, and does
    not import them.
36. Answered on 2026-11-25 by D57: zuzu draws no look like xkcd, so it
    needs no font for one.
37. Answered on 2026-11-26 by D60: the maintainers accept the parameters
    `laneOrder` and `laneHops` of `zuzu.layered`, and the field
    `titleAngle` of a row of a cluster.
38. Answered on 2026-12-27 by D67: a text of the scene holds runs in more
    than one style, and a spec asks for them with `zuzu.markup`.
39. Answered on 2026-12-27 by D68: a node of a diagram holds a whole
    diagram, and the spec keeps the spec of the inner one.
