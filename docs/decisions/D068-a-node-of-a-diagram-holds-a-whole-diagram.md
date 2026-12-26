# D68. A node of a diagram holds a whole diagram

Status: Decided.

In Mermaid 13, a node of a flowchart or a state of a state diagram can hold
a whole diagram of any kind:

```
flowchart LR
  Start --> login
  mermaid login["Login flow"] {
    sequenceDiagram
      User->>Server: credentials
  }
```

The layout of the outer diagram needs the size of the inner drawing. That
size is known only at the render, because a graph lays out there, in the
fonts of the caller.

The maintainers accepted this on 2026-12-27:

1. The spec of the outer diagram holds the whole spec of each inner diagram
   in its config, in the map `zuzu.diagrams`, by the id of the node. So one
   spec still holds all that it draws, and it reads again with the same
   result. An inner spec can hold inner specs of its own.
2. A render draws the inner specs first, the deepest one first. Each takes
   the options of the render: the fonts, the mode, the scheme, the look, the
   loader and the time. An inner diagram has no background and no padding of
   its own. Its random numbers come from the source of the render, in the
   order of the ids.
3. The node takes the size of the inner drawing, with a frame around it and a
   band for its title. The scene holds the inner drawing as a group inside
   the group of the outer diagram, at the place of the node. No renderer
   changes. The pass that draws by hand, the check of the glyphs and the
   credits read the joined scene once.
4. An inner diagram takes the config of the outer one. Its own front matter
   can change only the section of its kind. Any other key there is an issue.
5. A block nests up to 4 levels deep, as in Mermaid. An error or an issue
   inside a block gives the line of the whole source.
6. A block folds with `login@{ view: collapsed }`. A folded block draws as a
   small node with its title and the name of its kind, and zuzu does not
   read its body.
7. The frame draws in the look of zuzu: a node with a tint of its color, and
   inside it a panel in the background color. Styles and classes of the
   node apply to the frame.
8. Only a node of a flowchart or of a state diagram can hold a diagram, as in
   Mermaid. A spec of Vega or of Vega-Lite cannot.

The other choices were these:

1. To put the marks and the data of the inner spec into the outer spec. The
   size is then not known before the layout, and the names, the config and
   the width of two specs mix.
2. To draw the inner diagram as an image when the source parses. Its text is
   then no text, and the render cannot change its fonts or its theme.

Gemini and DeepSeek both chose the form above on 2026-12-27. "External
review" in [`../PLAN.md`](../PLAN.md) says what each one said.
