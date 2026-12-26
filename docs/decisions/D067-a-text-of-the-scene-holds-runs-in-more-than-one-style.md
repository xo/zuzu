# D67. A text of the scene holds runs in more than one style

Status: Decided. Amends D8 and D10.

A text item of the scene graph draws in one font. The labels of Mermaid 13
hold bold, italic, underlined and struck text, and text below or above the
line, in the labels of every kind of diagram. zuzu draws these styles in the
nodes, the edges and the titles of the subgraphs of a graph, where the layout
writes one text item for each part. A title, an axis, a legend and the label
of a chart draw only the plain text.

The maintainers accepted this on 2026-12-27:

1. A text item takes the field `zuzu.runs`: for each line, a list of runs.
   A run holds its text, and whether it is bold, italic, underlined, struck,
   below the line or above it. The field `text` keeps the plain text, so a
   reader that does not know the runs still draws the label.
2. A chart reads styles only when its config sets `zuzu.markup` to `true`,
   and a title also when the title sets it. Each text of the chart then
   reads a closed set of tags: `b`, `i`, `u`, `s`, `sub` and `sup`. `&lt;`,
   `&gt;` and `&amp;` write the characters of a tag as text. Every other tag
   is text. No chart without the key changes.
3. A tag that is not closed holds to the end of its line. The tags go when
   the scene is made. A scale, a sort and a group read the value of the data
   as it is, and a tooltip shows the text with no tags.
4. One layout in `internal/shape` gives the font and the place of each run,
   and cuts the runs to the limit. The bounds, the SVG writer and `raster`
   read it, so none of them lays out text on its own.
5. In a text whose own font is bold, a bold run makes the other runs light,
   so that the bold run shows. The bundled font has no weight above 600.
6. The SVG writer writes a `tspan` for each run, one after the other, and a
   line under or through a run as `text-decoration`. So a viewer that does
   not have the font still joins the runs and places the lines. A halo draws
   under all the runs before any of them fills.

The other choices were to write one text item for each run in the compiler
of each chart, which a title, an axis and a legend cannot do, and to accept a
list of runs as the value of the text, which a scale cannot use as a key.

Gemini and Astra both chose this form on 2026-12-27. "External review" in
[`../PLAN.md`](../PLAN.md) says what each one said.
