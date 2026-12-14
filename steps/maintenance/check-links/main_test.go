package main

import (
	"strings"
	"testing"
)

func TestAdvisoryLinks(t *testing.T) {
	data := []byte(`{"errors":2,"timeouts":1,
		"error_map":{"./guide.md":[
			{"url":"https://docs.vllm.ai/","status":{"code":429,"text":"Too Many Requests"},"span":{"line":50}},
			{"url":"https://example.org/gone","status":{"code":404,"text":"Not Found"},"span":{"line":51}}]},
		"timeout_map":{"./other.md":[{"url":"https://example.org/slow","status":{"text":"<timeout>"}}]}}`)
	r, err := parse(data, 2, 3)
	if err != nil || r.Status != "findings" || r.Affected != 2 || len(r.Findings) != 3 || r.Findings[0].Code != 404 {
		t.Fatal(r, err)
	}
	text := summary(r)
	if !strings.Contains(text, "guide.md:50") || !strings.Contains(text, "&lt;timeout&gt;") {
		t.Fatal(text)
	}
}

func TestToolErrorsAreNotClean(t *testing.T) {
	for _, input := range []string{"", "{}", `{"errors":1}`, `{"errors":0}`} {
		if _, err := parse([]byte(input), 2, 1); err == nil {
			t.Errorf("accepted incomplete report %q", input)
		}
	}
	if r, err := parse([]byte(`{"errors":0}`), 0, 1); err != nil || r.Status != "clean" {
		t.Fatal(r, err)
	}
}
