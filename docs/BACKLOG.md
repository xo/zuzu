# Backlog

This document lists work that is known and not done. Each item names the
decision or the document that found it.

A decision is not a backlog item. It goes in
[`decisions/`](decisions/README.md). A question for a maintainer goes at the
end of [`PLAN.md`](PLAN.md), under Open questions for the maintainers. When an
item here is done, delete it, and record in `decisions/` anything that was
decided on the way.

## Phase 7

### The setting markdownAlwaysOn

Mermaid 13 reads the marks of markdown in every label when the config sets
`markdownAlwaysOn: true`, at the top level or in the section of a kind, and
in no plain label when it is `false`. zuzu does not read the setting: each
kind keeps the default of "Text in a label" in
[`DIAGRAMS.md`](DIAGRAMS.md).

### Follow what zuzu offered to elk-go

On 2026-11-25 zuzu offered these to d2lang/elk-go (D58 part 16), checked
against its commit `75f6eb7` and ELK.js 0.12.1. When upstream takes one,
update the copy and drop its change or its work-around.

1. Pull request 10 takes seed 1 when `randomSeed` is 0, which is change 3
   of `elk/internal/elkgo/README.md`. Change 4, no JSON, is not offered,
   because upstream moved the codec of JSON out of the typed request in
   its pull request 6.
2. Issue 11: the label of a cluster with `[H_CENTER, V_TOP, INSIDE]`
   is not at the top. The adapter works around it with `reserveTitles`.
3. Issue 12: the ports of a side with `spacing.portsSurrounding` spread a
   little narrower than in ELK.js.
4. Issue 13: `spacing.nodeNode` of a cluster has no effect when
   `spacing.baseValue` is set. This is the cause of the larger clusters
   that the radial graph of the adapter showed. With the algorithm radial
   alone, ELK.js gives a cluster 20 by 20, smaller than its children, and
   elk-go fits the cluster to them. zuzu did not report that.

### Fix what the corpus of mermaid-go-renderer found

The corpus of `github.com/bvolpato/mermaid-go-renderer` at commit 9af8f11
holds 2811 files of Mermaid 12.2. mmdc draws 2807 of them. On 2026-11-12
zuzu drew 2808 of them, and 2732 with no issue. Of the 3 that it did not
draw, one is an example of the documents of Mermaid whose kind is `...`,
and one ends in a link with no node, which mmdc does not draw either. The
third, a gantt with `dateFormat ss` and a start of `0`, draws since
2026-11-22.
