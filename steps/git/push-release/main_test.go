package main

import "testing"

func TestRefs(t *testing.T) {
	if valid("refs/heads/dev", "1.0.0") || valid("refs/heads/main", "v1.0.0") || !valid("refs/heads/main", "1.0.0") {
		t.Fatal("wrong ref")
	}
}
