// Copied from github.com/d2lang/elk-go, file internal/layered/p4nodes/export_test.go, at commit
// 4e0a9977ed8b (D39, docs/UPSTREAM.md). The SPDX line below names its license,
// and elk/internal/elkgo holds the license texts and the notices. Its
// import paths name the copy (change 2).

// Copyright (c) 2026 The elk-go Authors.
// SPDX-License-Identifier: EPL-2.0

package p4nodes

// SetBKFastPathsDisabled switches the dense Brandes-Koepf path and the
// single-node shortcut off (true) or on, and returns a function restoring the
// previous settings.
func SetBKFastPathsDisabled(dense, single bool) (restore func()) {
	savedDense, savedSingle := bkDenseDisabled, bkSingleNodeDisabled
	bkDenseDisabled, bkSingleNodeDisabled = dense, single
	return func() { bkDenseDisabled, bkSingleNodeDisabled = savedDense, savedSingle }
}
