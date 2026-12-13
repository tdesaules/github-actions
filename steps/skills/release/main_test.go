package main

import "testing"

func TestLatest(t *testing.T) {
	if latest("1.9.9", "1.10.0") || !latest("1.0.0", "") {
		t.Fatal("wrong latest release")
	}
}
