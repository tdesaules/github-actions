package main

import "testing"

func TestBump(t *testing.T) {
	for i, w := range []string{"1.2.4", "1.3.0", "2.0.0"} {
		if bump("1.2.3", i+1) != w {
			t.Fatal(w)
		}
	}
}
