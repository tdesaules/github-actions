package main

import "testing"

func TestScopedImpact(t *testing.T) {
	for _, scope := range []string{"", "container"} {
		if _, err := impact("helm", change{Scope: scope, Breaking: true}); err == nil {
			t.Fatalf("accepted scope %q", scope)
		}
	}
	for c, expected := range map[change]int{
		{Scope: "helm", Group: "Fixed"}:   1,
		{Scope: "helm", Group: "Added"}:   2,
		{Scope: "skills", Breaking: true}: 3,
	} {
		if got, err := impact("helm", c); err != nil || got != expected {
			t.Fatalf("%+v: %d, %v", c, got, err)
		}
	}
}

func TestBump(t *testing.T) {
	for i, w := range []string{"1.2.4", "1.3.0", "2.0.0"} {
		if bump("1.2.3", i+1) != w {
			t.Fatal(w)
		}
	}
}
