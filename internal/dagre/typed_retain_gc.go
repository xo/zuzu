// Copied from github.com/d2lang/dagro, file typed_retain_gc.go, at commit
// da9ba3e7cd6a (D39, D44, docs/UPSTREAM.md). Its MIT license is in
// internal/dagre/LICENSE, and its notice in internal/dagre/NOTICE.

//go:build !tinygo

package dagro

// poolOversized reports whether putLState hands a state above
// lstateKeepMaxBytes to lstatePool. The gc toolchain's sync.Pool is emptied by
// the garbage collector, so a large state stays reachable only until the
// collector runs, and large graphs laid out one after another keep their
// storage.
const poolOversized = true
