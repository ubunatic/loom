// SPDX-FileCopyrightText: 2026 Uwe Jugel
// SPDX-License-Identifier: AGPL-3.0-or-later

package ptytest

import (
	"os"
	"testing"
)

// ShortTempDir returns a fresh, short temporary directory and removes it on
// cleanup. t.TempDir paths embed the test name, which under a long TMPDIR
// (macOS, sandboxes) pushes Unix socket paths past the 108-byte sun_path limit
// and file paths past a status line; this one is TMPDIR plus a dozen bytes.
func ShortTempDir(t testing.TB) string {
	t.Helper()
	dir, err := os.MkdirTemp("", "lt")
	if err != nil {
		t.Fatalf("short temp dir: %v", err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	return dir
}
