package zuzu

// WithPack packs the connected parts of each graph of the chart, or stops
// the packing that the source asks for (D64). A connected part is a set of
// nodes that edges join, such as one table of an entity relationship
// diagram with no relationship. zuzu lays out each part on its own, and
// puts the parts side by side in rows. The rows aim at the ratio of the
// width to the height of WithSize, or at 4:3 with no WithSize.
//
// Without the option, a graph packs only when its source asks: the pack or
// the packmode of a graph of DOT, or the setting zuzu.pack: true of the
// config of Mermaid. The option of the caller wins over the source, as
// WithLayout does. A graph in lanes does not pack.
//
// It is an option of Parse too. The chart keeps the packing of Parse, and
// the packing of a render wins over it.
func WithPack(pack bool) SharedOption {
	return packOption{pack: pack}
}

// packOption is the option of WithPack.
type packOption struct {
	pack bool
}

// applyParse satisfies Option.
func (p packOption) applyParse(o *options) {
	o.pack = &p.pack
}

// applyRender satisfies RenderOption.
func (p packOption) applyRender(o *renderOptions) {
	o.pack = &p.pack
}

// Pack returns the packing of WithPack, for the transforms zuzu.layered and
// zuzu.dagre, and the ratio of the size of WithSize, or 0 with no size.
func (e *dataEnv) Pack() (pack, set bool, ratio float64) {
	rt := e.s.rt
	p := rt.chart.opts.pack
	if rt.opts.pack != nil {
		p = rt.opts.pack
	}
	if rt.sizeW > 0 && rt.sizeH > 0 {
		ratio = rt.sizeW / rt.sizeH
	}
	if p == nil {
		return false, false, ratio
	}
	return *p, true, ratio
}
