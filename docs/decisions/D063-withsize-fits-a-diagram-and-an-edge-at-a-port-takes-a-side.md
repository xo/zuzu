# D63. WithSize fits a diagram, and an edge at a port takes a side

Status: Decided. Amends D24 and D31.

On 2026-12-12 the maintainers fixed three problems that the `usql` peer
found when it drew the schema of a database as a diagram of DOT or of
Mermaid.

1. `WithSize` fits a diagram of DOT or of Mermaid to the size. Before, a
   diagram laid out at its own size, and the size only made the canvas
   larger, with the drawing in a corner.
   1. A diagram lays out at its own size, and `WithSize` does not change
      the layout. The drawing scales, larger or smaller, so that it fits
      in the size, and it keeps its ratio. It sits in the middle of the
      canvas, and the canvas takes the size.
   2. A width or a height of 0 follows the other at the ratio of the
      drawing. `WithSize(800, 0)` gives a canvas 800 wide.
   3. A chart of Vega or of Vega-Lite does not change. Its width and its
      height are the signals of the spec, as before.
   4. The field `Scale` of `scene.Scene` holds the scale. The root of the
      scene draws at that scale, and `Width` and `Height` are in the
      pixels of the canvas. A scale of 0 is 1, so a scene of an earlier
      version reads the same. The SVG writer writes the scale as the
      viewBox, and `raster` multiplies it into its transform. `WithScale`
      still multiplies the image of `Image` after that.
2. An edge that ends at a port with no side takes the side of its node
   that faces the rank of the other end, as in Graphviz. In a graph of
   `rankdir=LR`, the edge leaves its tail on the east side and comes into
   its head on the west side, at the height of the port. Before, the edge
   went in a straight line from port to port, and it crossed the box
   of a node between them. An edge between two nodes of one rank does not
   change.
3. A loop, an edge from a node to itself, with a port at an end goes out
   of the side of its tail port and into the side of its head port, as in
   Graphviz.
   1. An end with no port is at the center of the node. An end with no
      side takes the side of the other end, or the east side when neither
      end has one, and sits on the border of the node.
   2. Where the two sides are the same, the loop goes out and comes back
      on that side. Where they are at a right angle, it turns once,
      outside the corner of the node between them.
   3. Where the two sides face apart, the loop goes around the node. With
      ends on the east and the west sides, it goes above the node in a
      graph of `rankdir=LR` or `RL`, where the layout keeps room for
      loops. In another graph it goes above or below, on the side where
      the route is shorter. With ends on the north and the south sides,
      it goes at the right of the node, or in a graph of `rankdir=LR` or
      `RL` at the side where the route is shorter.
   4. A loop with no port does not change.
