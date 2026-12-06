// SPDX-FileCopyrightText: 2026 Uwe Jugel
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestInstallSelfToTempDir(t *testing.T) {
	dir := t.TempDir()
	var out bytes.Buffer
	if err := execute([]string{"install", "--strategy", "self", "--dir", dir, "--no-shell"}, &out); err != nil {
		t.Fatal(err)
	}
	installed := filepath.Join(dir, "loom")
	info, err := os.Stat(installed)
	if err != nil {
		t.Fatalf("expected installed binary at %s: %v", installed, err)
	}
	if info.Mode()&0o111 == 0 {
		t.Fatalf("installed binary %s is not executable (mode %v)", installed, info.Mode())
	}
	if !strings.Contains(out.String(), installed) {
		t.Errorf("install output %q missing %q", out.String(), installed)
	}
}
