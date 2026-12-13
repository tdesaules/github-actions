package main

import (
	"strings"
	"testing"
)

func TestInventory(t *testing.T) {
	notes := inventory("4.1.0", map[string]string{"helm": "1.0.0", "commit": "2.0.0", "old": "1.0.0"},
		map[string]string{"helm": "1.0.1", "commit": "2.0.0", "new": "1.0.0"},
		map[string]string{"helm": "digest1", "commit": "digest2", "new": "digest3"})
	for _, row := range []string{"Git tag `4.1.0`", "helm | Updated | 1.0.0 | 1.0.1 | `digest1`",
		"commit | Unchanged | 2.0.0 | 2.0.0 | `digest2`", "old | Removed | 1.0.0 | — | —", "new | Added | — | 1.0.0"} {
		if !strings.Contains(notes, row) {
			t.Fatalf("missing %s in %s", row, notes)
		}
	}
}

func TestLatest(t *testing.T) {
	if latest("1.9.9", "1.10.0") || !latest("1.0.0", "") {
		t.Fatal("wrong latest release")
	}
}
