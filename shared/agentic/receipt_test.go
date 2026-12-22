package agentic

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"
)

func TestGuestReceipt(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.MkdirAll(Directory, 0755); err != nil {
		t.Fatal(err)
	}
	sum := fmt.Sprintf("%x", sha256.Sum256([]byte("guest")))
	r := Receipt{Name: "gondolin-image", Version: "0.1.0", Source: strings.Repeat("a", 40), Run: "1", Attempt: "2", Arch: "amd64", SHA256: sum, Archive: sum, Fixture: sum, Digest: "sha256:" + sum, Tested: true}
	if err := os.MkdirAll("delivery/.build/candidate", 0755); err != nil {
		t.Fatal(err)
	}
	archive := []byte("transport")
	r.Archive = fmt.Sprintf("%x", sha256.Sum256(archive))
	if err := os.WriteFile("delivery/.build/candidate/image.oci.tar", archive, 0644); err != nil {
		t.Fatal(err)
	}
	for k, v := range map[string]string{"GITHUB_REPOSITORY": "tdesaules-agentic/gondolin-image", "GITHUB_EVENT_NAME": "push", "GITHUB_REF": "refs/tags/0.1.0", "GITHUB_SHA": r.Source, "GITHUB_RUN_ID": "1", "GITHUB_RUN_ATTEMPT": "2", "QUALIFIED_DIGEST": r.Digest} {
		t.Setenv(k, v)
	}
	write := func(r Receipt) {
		b, _ := json.Marshal(r)
		if err := os.WriteFile(Directory+"/receipt.json", b, 0644); err != nil {
			t.Fatal(err)
		}
	}
	write(r)
	if err := os.WriteFile(Directory+"/"+GuestFile, []byte("guest"), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := Verify(); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []func(*Receipt){
		func(r *Receipt) { r.Archive = r.SHA256 },
		func(r *Receipt) { r.Tested = false }, func(r *Receipt) { r.Attempt = "1" }, func(r *Receipt) { r.Run = "2" },
		func(r *Receipt) { r.Source = strings.Repeat("b", 40) }, func(r *Receipt) { r.Version = "0.2.0" },
	} {
		copy := r
		bad(&copy)
		write(copy)
		if _, err := Verify(); err == nil {
			t.Fatalf("accepted stale qualification %+v", copy)
		}
	}
	write(r)
	if err := os.WriteFile(Directory+"/"+GuestFile, []byte("changed"), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := Verify(); err == nil {
		t.Fatal("accepted replaced payload")
	}
	data := []byte(fmt.Sprintf(`{"artifactType":%q,"layers":[{"digest":%q,"mediaType":"application/zstd","annotations":{"org.opencontainers.image.title":%q}}]}`, GuestType, r.Digest, GuestFile))
	if _, err := r.CheckManifest(data); err != nil {
		t.Fatal(err)
	}
	r.Digest = "sha256:" + strings.Repeat("0", 64)
	if _, err := r.CheckManifest(data); err == nil {
		t.Fatal("accepted conflicting layer")
	}
	r.Name = "agentic-runtime"
	if _, err := r.CheckManifest(data); err == nil {
		t.Fatal("accepted conflicting runtime")
	}
}
