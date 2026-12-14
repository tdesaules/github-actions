package main

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"testing"
)

type registryResponse int

func (status registryResponse) RoundTrip(req *http.Request) (*http.Response, error) {
	code, body := int(status), ""
	if req.URL.Path == "/token" {
		code, body = 200, `{"token":"fixture"}`
	} else if req.Header.Get("Authorization") != "Bearer fixture" {
		return nil, fmt.Errorf("missing bearer token")
	}
	return &http.Response{StatusCode: code, Status: http.StatusText(code), Body: io.NopCloser(strings.NewReader(body))}, nil
}

func TestMissingManifest(t *testing.T) {
	if code := os.Getenv("TEST_REGISTRY_CODE"); code != "" {
		var status registryResponse
		if _, err := fmt.Sscan(code, &status); err != nil {
			t.Fatal(err)
		}
		client.Transport = status
		if resolve("alpha", "1.0.0", "") != "" {
			t.Fatal("expected missing manifest")
		}
		return
	}
	for _, status := range []int{404, 401, 403, 503} {
		cmd := exec.Command(os.Args[0], "-test.run=^TestMissingManifest$")
		cmd.Env = append(os.Environ(), fmt.Sprintf("TEST_REGISTRY_CODE=%d", status))
		out, err := cmd.CombinedOutput()
		if status == 404 && err != nil || status != 404 && (err == nil || !strings.Contains(string(out), "GHCR returned "+http.StatusText(status))) {
			t.Fatalf("unexpected result for %d: %v %s", status, err, out)
		}
	}
}

func TestDigest(t *testing.T) {
	sha := strings.Repeat("a", 64)
	b := []byte(`{"artifactType":"application/vnd.tdesaules.agent-skill.v1","layers":[{"mediaType":"application/gzip","digest":"sha256:` + sha + `","annotations":{"org.opencontainers.image.title":"helm-1.0.0.tar.gz"}}]}`)
	if validate(b, "helm", "1.0.0", sha) != nil || validate(b, "helm", "1.0.0", "wrong") == nil || validate([]byte(`{}`), "helm", "1.0.0", sha) == nil {
		t.Fatal("manifest identity")
	}
}
