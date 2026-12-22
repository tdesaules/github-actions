package main

import (
	"strings"
	"testing"
)

func TestMissing(t *testing.T) {
	if err := validate([]byte("jobs: {}"), []string{"helm"}); err == nil || !strings.Contains(err.Error(), "missing job") {
		t.Fatal(err)
	}
}

func TestAgenticSelection(t *testing.T) {
	if selectsBuild(nil) || selectsBuild([]string{"README.md", "renovate.json"}) ||
		!selectsBuild([]string{"runtime/pi", "README.md"}) || !selectsBuild([]string{"deleted.sh"}) ||
		!selectsBuild([]string{".containerignore"}) {
		t.Fatal("incorrect agentic selection")
	}
}
