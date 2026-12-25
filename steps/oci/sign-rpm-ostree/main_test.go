package main

import (
	"slices"
	"strings"
	"testing"
)

func TestLegacySigning(t *testing.T) {
	ref := "ghcr.io/example/os@sha256:" + strings.Repeat("a", 64)
	args, err := arguments("example/os", ref)
	if err != nil || !slices.Contains(args, "--recursive") || !slices.Contains(args, "--registry-referrers-mode=legacy") || args[len(args)-1] != ref {
		t.Fatal(args, err)
	}
	for _, bad := range []string{"ghcr.io/example/os:45", ref + "0", strings.Replace(ref, "example", "other", 1)} {
		if _, err := arguments("example/os", bad); err == nil {
			t.Fatal(bad)
		}
	}
}
