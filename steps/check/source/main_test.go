package main

import "testing"

func TestText(t *testing.T) {
	for _, s := range []string{"bad", "bad \n", "<<<<<<< HEAD\n", "\xff\n"} {
		if check([]byte(s)) == nil {
			t.Fatal(s)
		}
	}
}
