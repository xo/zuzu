// Copied from github.com/d2lang/dagro, file typed_retain_tinygo.go, at commit
// da9ba3e7cd6a (D39, D44, docs/UPSTREAM.md). Its MIT license is in
// internal/dagre/LICENSE, and its notice in internal/dagre/NOTICE.

//go:build tinygo

package dagro

// poolOversized reports whether putLState hands a state above
// lstateKeepMaxBytes to lstatePool. TinyGo's sync.Pool is a plain list that
// never frees what it holds, so such a state is dropped instead.
const poolOversized = false
