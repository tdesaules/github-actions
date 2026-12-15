package main

import "testing"

func TestNoSigningOutsideTag(t *testing.T) {
	t.Setenv("GITHUB_EVENT_NAME", "push")
	t.Setenv("GITHUB_REF", "refs/heads/main")
	if err := sign(); err == nil || err.Error() != "expected tag push" {
		t.Fatal(err)
	}
}
