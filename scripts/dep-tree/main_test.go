// SPDX-FileCopyrightText: 2026 Uwe Jugel
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestAnalyzeMediaWithAndWithoutCati(t *testing.T) {
	if testing.Short() {
		t.Skip("runs go list across packages")
	}

	without, err := analyze("ubunatic.com/loom/media", "", false)
	if err != nil {
		t.Fatalf("analyze without cati: %v", err)
	}
	withCati, err := analyze("ubunatic.com/loom/media", "cati", false)
	if err != nil {
		t.Fatalf("analyze with cati: %v", err)
	}

	if _, ok := without.Modules["ubunatic.com/cati"]; ok {
		t.Fatal("default media build unexpectedly depends on ubunatic.com/cati")
	}
	if _, ok := withCati.Modules["ubunatic.com/cati"]; !ok {
		t.Fatal("-tags cati media build missing ubunatic.com/cati")
	}
	if withCati.NonStdCount <= without.NonStdCount {
		t.Fatalf("expected more non-stdlib packages with cati: with=%d without=%d", withCati.NonStdCount, without.NonStdCount)
	}

	var buf bytes.Buffer
	printComparison(&buf, without, withCati, 3)
	out := buf.String()
	for _, want := range []string{"WITHOUT cati (default)", "WITH -tags cati", "ubunatic.com/cati"} {
		if !strings.Contains(out, want) {
			t.Fatalf("output missing %q:\n%s", want, out)
		}
	}
}
