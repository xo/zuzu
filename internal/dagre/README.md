# dagre

This folder is a copy of [dagro](https://github.com/d2lang/dagro) at the
commit `da9ba3e7cd6a`, under the MIT license in `LICENSE` (D39, D44).
`NOTICE` names the upstream projects of dagro: dagre 3.1.1 and graphlib
4.0.5. Both files are the files of upstream, byte for byte. The rules for a
copy are in [`docs/UPSTREAM.md`](../../docs/UPSTREAM.md).

dagro is a Go implementation of the layout of dagre 3.1.1 by the D2 team.
It lays out a directed graph in ranks, with compound nodes, named edges
between the same two nodes, the boxes of the labels of the edges, and the
four directions. The transform `zuzu.dagre` lays out a graph with it,
through the engine `graph.Dagre`, which puts the wrap of Mermaid 12.3 around
it. Mermaid draws with dagre when a diagram sets `layout: dagre`, and so does
zuzu (D45). The default layout of Mermaid 12.3 is ELK.

Mermaid 12.3 bundles dagre-d3-es 7.0.14, which is of the line of dagre 0.8.
The copy adds the crossing sweep of dagre 0.8 as change 2 below, so that
`zuzu.dagre` places the nodes as Mermaid does (D45 part 1).

The folder is `internal/dagre`, and the package keeps the name `dagro` of
upstream, so that each copied file keeps its package clause.

A caller fills a `LayoutInput` with the nodes, their parents and the edges,
and `LayoutTyped` gives the places in a `LayoutOutput`, in the same order.
It returns an error for an input that it does not lay out, and it does not
panic. The commit of the first copy of zuzu, `30476a97eb11`, had another
engine, whose graph held maps of attributes. Upstream replaced it, and so
did zuzu. The new engine gives the same places.

dagre can leave a node out of a layer when sibling clusters hold each other
in a cycle, and then it fails. The new engine sweeps such a graph again with
a repair. A graph that dagre lays out keeps its places.

## The files

Each copied file has the same name as in upstream: `typed_api.go`,
`typed_graph.go`, `typed_layout.go`, `typed_order.go`, `typed_position.go`,
`typed_rank.go`, `typed_retain.go`, `typed_retain_gc.go`,
`typed_retain_tinygo.go`, `typed_util.go` and `version.go`, with the tests
`golden_test.go`, `nan_platform_test.go`, `race_off_test.go`,
`race_on_test.go`, `single_node_test.go`, `slow_test.go`,
`testgen_test.go`, `typed_errors_test.go`, `typed_pool_test.go`,
`typed_repair_test.go`, `typed_retain_test.go` and `version_test.go`. The
files in `testdata/golden` are the golden files of upstream, byte for byte.
`TestGolden` compares 13,800 layouts with them. That test gives no value to
the fields of changes 2 and 3, so it shows that the copy still lays out as
upstream does without them.

These files are files of zuzu, not of upstream:

1. `zuzu_doc.go` holds the comment of the package.
2. `zuzu_golden_test.go` and `testdata/golden.txt` hold the golden test of
   the copy, with changes 2 and 3 on. It lays out three graphs: a chain with
   a cycle and a minlen of 2, a graph from left to right with the labels of
   its edges, and a graph from the bottom to the top with two nested
   clusters, a label and a loop. It compares the place of each node and the
   points and the label of each edge with the golden file, byte for byte.
3. `zuzu_order_test.go` holds the test of change 2. It lays out four graphs
   and compares the center of each node with the center that dagre-d3-es
   7.0.14 gives for the same graph.

The file `testdata/golden.txt` holds the bytes of amd64 below the level v3.
The test runs only on such a machine. On another machine the compiler of Go
can fuse a multiply and an add into one instruction, and the places can
differ in the last digits. zuzu promises the same bytes on one architecture,
not across machines (D41). To write the file again, run
`go test ./internal/dagre -run TestGoldenLayouts -update` on amd64 below
the level v3.

The copy leaves out these files of upstream:

1. `oracle_test.go` and the folder `testdata/differential`. The test runs
   dagre in Node.js as an oracle, and reads the corpus of D2, which is under
   the MPL-2.0 of D2.
2. `testdata/golden/d2corpus.txt`, the golden file of that corpus, and the
   folder `testdata/knownsites`, whose inputs come from diagrams of D2.
3. `doc.go`, the comment of the package. It says that the package lays out
   exactly as dagre 3.1.1 does, which is not true with change 2.
   `zuzu_doc.go` takes its place.
4. The files of the project: `go.mod`, `README.md`, `UPSTREAM.md`,
   `.gitignore` and `.github`.

The copy imports only the standard library. It builds with TinyGo for
`wasip1`.

## The changes

Changes 2, 3 and 4 are marked in the code with a comment that starts with
`zuzu:`, which names the number of the change.

1. Each copied file opens with a comment that names the project, the file
   and the commit, and that starts with `Copied from`.
2. `LayoutInput` has the field `Dagre08`. When it is true, `typed_order.go`
   sweeps the layers for the fewest crossings as dagre 0.8 does, and not as
   dagre 3.1.1 does (D45 part 1). Of two orders with the same count of
   crossings, `sweeps` keeps the first, where dagre 3.1.1 keeps the last.
   `sweep` sweeps every layer with the bias that its argument gives, where
   dagre 3.1.1 starts each sweep with the bias to the right and switches it
   after each layer that used it. zuzu always sets the field.
3. `LayoutInput` has the field `NodesFirst`. When it is true, the nodes take
   the order of the input. Upstream sets the parent of a node right after
   the node, so a parent that comes later in the input takes the place after
   its first child. Mermaid sets every node before it sets a parent, and
   zuzu does as Mermaid does. zuzu always sets the field.
4. The tests leave out what reads the data of D2: the set `d2corpus` of
   `golden_test.go`, and in `typed_repair_test.go` the function
   `loadKnownSite`, the inputs that it reads, and the two tests that need
   them.

## What zuzu does not change

1. The package keeps the memory of a layout for the next one, in a pool and
   up to a limit. `typed_retain.go` holds the rules. The places do not
   depend on it.
2. A counter of the package names the nodes that the engine adds, as dagre
   does. The names never reach the places, so the output stays the same
   from call to call.
