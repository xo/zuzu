// Copied from github.com/d2lang/dagro, file race_off_test.go, at commit
// da9ba3e7cd6a (D39, D44, docs/UPSTREAM.md). Its MIT license is in
// internal/dagre/LICENSE, and its notice in internal/dagre/NOTICE.

//go:build !race

package dagro

// raceEnabled reports a -race build (its sync.Pool drops Puts at random).
const raceEnabled = false
