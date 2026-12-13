package main

import (
	"strings"
	"testing"
)

func TestDigest(t *testing.T) {
	sha := strings.Repeat("a", 64)
	b := []byte(`{"artifactType":"application/vnd.tdesaules.agent-skill.v1","layers":[{"mediaType":"application/gzip","digest":"sha256:` + sha + `","annotations":{"org.opencontainers.image.title":"helm-1.0.0.tar.gz"}}]}`)
	if validate(b, "helm", "1.0.0", sha) != nil || validate(b, "helm", "1.0.0", "wrong") == nil || validate([]byte(`{}`), "helm", "1.0.0", sha) == nil {
		t.Fatal("manifest identity")
	}
}
