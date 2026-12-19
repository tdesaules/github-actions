package main

import "testing"

func TestStableTags(t *testing.T) {
	if got := latest("1.9.0\n1.10.0\n1.11.0-rc.1\nv2.0.0\n01.0.0\n1.10.0+build"); got != "1.10.0" {
		t.Fatal(got)
	}
	if latest("0.0.0-bootstrap") == "0.0.0-bootstrap" {
		t.Fatal("prerelease selected")
	}
}

func TestIndependentBumps(t *testing.T) {
	for _, tc := range []struct {
		prior string
		level int
		want  string
	}{
		{"", 2, "1.0.0"}, {"1.9.9", 0, "1.9.9"}, {"1.9.9", 1, "1.9.10"},
		{"1.9.9", 2, "1.10.0"}, {"1.9.9", 3, "2.0.0"},
	} {
		if got := bumpComponent(tc.prior, tc.level); got != tc.want {
			t.Fatal(tc, got)
		}
	}
}
