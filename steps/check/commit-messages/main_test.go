package main

import "testing"

func TestScope(t *testing.T) {
	n := map[string]bool{"helm": true}
	if validate("fix(helm): repair", n) != nil || validate("fix(container): repair", n) == nil || validate("fix(helm): repair\n\nBREAKING CHANGE:", n) == nil {
		t.Fatal("scope/footer")
	}
}
