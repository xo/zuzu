# D64. A graph packs its connected parts

Status: Decided. Amends D24 and D31.

On 2026-12-12 the `usql` peer found that the schema of a database with few
or no foreign keys draws as a thin strip. Each table with no relationship
is a connected part of its own, and the layered layout puts every such part
in one rank. A schema of 35 tables with no foreign key gave an image of
6598 by 138 pixels. A terminal scales an image to its width, so the strip
looked like an empty line. Graphviz has the same problem, and its answer is
the attributes `pack` and `packmode`. Mermaid has no answer.

A connected part is a set of nodes that edges join. The nodes of a cluster
at the top, with the clusters in it, are in one part. So are the nodes of a
group of the same rank, and the ends of an edge to a cluster.

1. A graph can pack its connected parts. zuzu lays out each part on its own,
   with the engine of the graph, and then puts the parts side by side in
   rows. The packing happens in the transforms `zuzu.layered` and
   `zuzu.dagre`, around the engine, so it works with every engine,
   the engine of ELK too. `graph.Pack` holds the settings, and its method
   `Lay` lays out and packs.
2. The packing aims at a ratio of the width to the height. The ratio is the
   ratio of `WithSize`, when the render gives a size, and else 4:3. A
   packing at the ratio of the size draws largest when `WithSize` fits it
   to that size (D63).
3. There are two modes:
   1. `graph`, the default, packs the parts by their boxes, the tallest
      first. Each part goes where its top is highest, and then furthest
      left, in a strip of a width. zuzu tries the widths at which the
      parts in a row change, and keeps the packing that fills the most of
      a view of the ratio. Parts of the same height keep the order of the
      source.
   2. `array` packs the parts in a grid, in the order of the source. A
      count sets the number of columns, or of rows when the grid fills
      column by column. With no count, zuzu picks the count that comes
      closest to the ratio. Graphviz picks the square root of the number
      of parts instead.
4. A graph packs only when its source or the caller asks, because Mermaid
   and Graphviz do not pack by default:
   1. In DOT, `pack` and `packmode` of the graph set it, as in Graphviz.
      `pack` is `true`, `false` or a margin in points, and `true` has the
      margin 8. A `packmode` with no `pack` turns the packing on. The
      modes `node`, `clust` and `graph` pack by the boxes of the parts.
      Graphviz packs `node` and `clust` by the cells that the nodes cover,
      which zuzu does not do. `array` takes the flags `c`, `t`, `b`, `l`
      and `r` and a count, such as `array_c3`. The flag `u` sorts by
      `sortv` in Graphviz, and in zuzu it is an issue.
   2. In Mermaid, the setting `zuzu.pack: true` at the top of the config
      turns it on. Mermaid does not have it, so it takes a name that
      starts with `zuzu.` (D6). A value that is not a boolean is an issue.
   3. The option `WithPack(bool)` turns the packing on or off for every
      graph of a chart, over the source, as `WithLayout` does. It is an
      option of `Parse` and of a render, and the render wins.
5. The transforms `zuzu.layered` and `zuzu.dagre` take the parameter
   `pack`: `true`, or an object with the fields `mode`, `margin`, `ratio`,
   `count`, `columnMajor` and `align`. A margin of 0 is the space between
   two nodes of a rank.
6. A graph in lanes does not pack, because each lane runs along all the
   ranks. A graph with a cluster that holds no node does not pack either,
   because such a cluster is in no part.
