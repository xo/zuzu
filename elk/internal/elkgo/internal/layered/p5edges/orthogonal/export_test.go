// Copied from github.com/d2lang/elk-go, file internal/layered/p5edges/orthogonal/export_test.go, at commit
// 4e0a9977ed8b (D39, docs/UPSTREAM.md). The SPDX line below names its license,
// and elk/internal/elkgo holds the license texts and the notices. Its
// import paths name the copy (change 2).

// Copyright (c) 2026 The elk-go Authors.
// SPDX-License-Identifier: EPL-2.0

package orthogonal

// DrainGenerators empties the generator pool and returns how many generators
// it held (for the external tests in this directory).
func DrainGenerators() int {
	count := 0
	for generators.Get() != nil {
		count++
	}
	return count
}
