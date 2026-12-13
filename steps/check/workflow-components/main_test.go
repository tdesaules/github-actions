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
