package main

import (
	"os"
	"testing"
)

func TestFormatting(t *testing.T) {
	t.Chdir(t.TempDir())
	for _, tc := range []struct {
		source string
		valid  bool
	}{
		{"package main\n\nvar x = 1\n", true},
		{"package main\nvar x=1\n", false},
		{"package main\nvar x =\n", false},
	} {
		if err := os.WriteFile("a b.go", []byte(tc.source), 0644); err != nil {
			t.Fatal(err)
		}
		if err := check(`["a b.go"]`); (err == nil) != tc.valid {
			t.Fatalf("%q: %v", tc.source, err)
		}
	}
	for _, input := range []string{"[]", "null", `["../a.go"]`, `["missing.go"]`} {
		if check(input) == nil {
			t.Fatal(input)
		}
	}
}
