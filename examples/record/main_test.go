// SPDX-FileCopyrightText: 2026 Uwe Jugel
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"os"
	"path/filepath"
	"testing"
)

// TestOpenCastSetsMode0600OnExistingFile: a file that already exists with a
// wider mode is truncated and gets mode 0600, so the recording is never readable
// by others.
func TestOpenCastSetsMode0600OnExistingFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "old.cast")
	if err := os.WriteFile(path, []byte("old recording"), 0o644); err != nil {
		t.Fatal(err)
	}
	f, err := openCast(path)
	if err != nil {
		t.Fatalf("openCast: %v", err)
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		t.Fatal(err)
	}
	if got := info.Mode().Perm(); got != 0o600 {
		t.Errorf("mode of an existing file = %o, want 600", got)
	}
	if info.Size() != 0 {
		t.Errorf("size after open = %d, want 0 (truncated)", info.Size())
	}
}
