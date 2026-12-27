package main

import (
	"os"
	"testing"
)

func TestBundleReadableByArtifactUploader(t *testing.T) {
	dir := t.TempDir()
	tmp, bundle := dir+"/manifest.json.tmp", dir+"/manifest.json.sigstore.json"
	if err := os.WriteFile(tmp, []byte("signed bundle"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := publishBundle(tmp, bundle); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(bundle)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0644 {
		t.Fatalf("public bundle mode: %v", info.Mode())
	}
	if data, err := os.ReadFile(bundle); err != nil || string(data) != "signed bundle" {
		t.Fatalf("bundle content changed: %v", err)
	}
}

func TestNoSigningOutsideTag(t *testing.T) {
	t.Setenv("GITHUB_EVENT_NAME", "push")
	t.Setenv("GITHUB_REF", "refs/heads/main")
	if err := sign(); err == nil || err.Error() != "expected tag push" {
		t.Fatal(err)
	}
}

func TestPreparationSigningRequiresExactWorkflow(t *testing.T) {
	t.Setenv("GITHUB_EVENT_NAME", "workflow_dispatch")
	t.Setenv("GITHUB_REF", "refs/heads/main")
	for _, workflow := range []string{"tdesaules/github-actions/.github/workflows/development.yaml@refs/heads/main", "fork/github-actions/.github/workflows/release.yaml@refs/heads/main"} {
		t.Setenv("GITHUB_WORKFLOW_REF", workflow)
		if err := sign(); err == nil || err.Error() != "expected tag push" {
			t.Fatal(err)
		}
	}
}
