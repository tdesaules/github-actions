package main

import "testing"

func TestNames(t *testing.T) {
	if !valid("github-actions", "1.2.3") || valid("../x", "1.2.3") || valid("x", "latest") {
		t.Fatal("package identity")
	}
}
