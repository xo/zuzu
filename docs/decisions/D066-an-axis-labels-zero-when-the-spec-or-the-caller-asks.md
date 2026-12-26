# D66. An axis labels zero when the spec or the caller asks

Status: Decided. Amends D46.

An axis of zuzu has a few labels, with one at both ends of a nice domain
(D46). When the domain crosses zero, a step with so few labels can land on
both ends and miss zero. A domain from -0.6 to 1.4 has the labels -0.6, 0.4 and
1.4, where vega.js has -0.5, 0.0, 0.5 and 1.0. The `usql` peer found this on
2026-12-26, in a chart whose line crosses zero. In a test of 681 domains that
cross zero, 230 had no label at zero.

The maintainers looked at three charts in both forms on 2026-12-26. They
kept the labels at both ends as the default, and asked for an option.

1. By default, an axis keeps the labels of D46. No chart changes.
2. An axis can label zero. An axis of numbers that crosses zero, and whose
   labels miss it, then takes the ticks of its scale, as Vega does. Those
   ticks always hold zero, but they can miss the ends of the domain. The
   grid lines and the ticks stand at the same values as the labels.
3. Nothing changes on an axis that already labels zero, on one that does
   not cross zero, and on one with a `tickCount` or `values`. Nothing
   changes on a scale of time or on a log scale.
4. Three things turn it on or off:
   1. The option `WithZeroLabel(bool)` of `Parse` and of a render, for every
      axis of the chart.
   2. The key `zuzu.zeroLabel` of a spec, `true` or `false`. It can stand in
      the `config`, in the `config` of the axes, such as `axis` or `axisY`,
      and in one axis.
   3. The flag `--zero-label` of the command, which is the option.
5. The nearest setting wins: the axis, then the `config` of the axes, then
   the `config`, then the option of the render, then the option of `Parse`.
   The key wins over the option, unlike `zuzu.look`, because a program sets
   the option for all its charts, and the author of one chart knows what its
   axis must show.
6. A value of the key that is not `true` or `false` is an issue, and the
   axis draws as if the key was not there.

`docs/STYLE.md` and `docs/API.md` give the rules.
