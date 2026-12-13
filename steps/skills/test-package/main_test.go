package main

import "testing"

func TestCorrupt(t *testing.T) {
	if verify([]byte("wrong"), "foo") == nil {
		t.Fatal("accepted corrupt data")
	}
}
