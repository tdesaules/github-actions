package main

import "testing"

func TestSelection(t *testing.T) {
	files := []string{"helm/a.md", "commit/b.md", "x.py"}
	l, a := classify(files, []string{"helm/a.md", "removed/a.md"}, false)
	if len(l["markdownlint"]) != 1 || a["commit"] || !a["helm"] || !a["removed"] {
		t.Fatal(l, a)
	}
	l, a = classify(files, []string{"helm/a.md"}, true)
	if len(l["markdownlint"]) != 2 || len(l["python"]) != 1 || !a["helm"] || a["commit"] || a["*"] {
		t.Fatal(l, a)
	}
	_, a = classify(files, []string{"skill/scripts/validate.py"}, false)
	if !a["*"] || !newer("1.10.0", "1.9.9") {
		t.Fatal(a)
	}
}
