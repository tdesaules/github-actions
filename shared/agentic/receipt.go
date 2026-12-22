// Package agentic binds a tag job to the payload booted on a hosted KVM runner.
package agentic

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"regexp"
)

const (
	GuestFile = "gondolin-linux-amd64.tar.zst"
	GuestType = "application/vnd.tdesaules-agentic.gondolin.guest.v1"
	Directory = "delivery/qualified"
)

type Receipt struct {
	Name, Source, Run, Attempt, Arch, Digest, SHA256, Version string
	Archive                                                   string `json:"archive_sha256"`
	Fixture                                                   string `json:"fixture_sha256"`
	Tested                                                    bool
}

var (
	hash    = regexp.MustCompile(`^[0-9a-f]{64}$`)
	version = regexp.MustCompile(`^(0|[1-9]\d*)\.(0|[1-9]\d*)\.(0|[1-9]\d*)$`)
)

func Verify() (Receipt, error) {
	var r Receipt
	data, err := os.ReadFile(Directory + "/receipt.json")
	if err != nil {
		return r, err
	}
	if err = json.Unmarshal(data, &r); err != nil {
		return r, err
	}
	if (r.Name != "agentic-runtime" && r.Name != "gondolin-image") ||
		os.Getenv("GITHUB_REPOSITORY") != "tdesaules-agentic/"+r.Name ||
		os.Getenv("GITHUB_EVENT_NAME") != "push" || os.Getenv("GITHUB_REF") != "refs/tags/"+r.Version ||
		!version.MatchString(r.Version) || r.Source != os.Getenv("GITHUB_SHA") ||
		!regexp.MustCompile(`^[a-f0-9]{40}([a-f0-9]{24})?$`).MatchString(r.Source) ||
		r.Run == "" || r.Run != os.Getenv("GITHUB_RUN_ID") || r.Attempt == "" || r.Attempt != os.Getenv("GITHUB_RUN_ATTEMPT") ||
		!r.Tested || r.Arch != "amd64" || !hash.MatchString(r.Archive) || !hash.MatchString(r.Fixture) ||
		!hash.MatchString(r.SHA256) || r.Digest != os.Getenv("QUALIFIED_DIGEST") ||
		!regexp.MustCompile(`^sha256:[0-9a-f]{64}$`).MatchString(r.Digest) {
		return r, fmt.Errorf("qualification identity mismatch")
	}
	path := "delivery/.build/candidate/image.oci.tar"
	if err := verifyFile(path, r.Archive); err != nil {
		return r, err
	}
	if r.Name == "gondolin-image" {
		if r.Digest != "sha256:"+r.SHA256 {
			return r, fmt.Errorf("guest digest mismatch")
		}
		return r, verifyFile(Directory+"/"+GuestFile, r.SHA256)
	} else if r.SHA256 != r.Archive {
		return r, fmt.Errorf("runtime digest mismatch")
	}
	return r, nil
}

func verifyFile(path, expected string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	s := sha256.New()
	if _, err = io.Copy(s, f); err != nil {
		return err
	}
	if fmt.Sprintf("%x", s.Sum(nil)) != expected {
		return fmt.Errorf("qualified payload changed: %s", path)
	}
	return nil
}

func (r Receipt) CheckManifest(data []byte) (string, error) {
	digest := fmt.Sprintf("sha256:%x", sha256.Sum256(data))
	if r.Name == "agentic-runtime" {
		if digest != r.Digest {
			return "", fmt.Errorf("conflicting runtime manifest")
		}
	} else {
		var m struct {
			ArtifactType string
			Layers       []struct {
				MediaType, Digest string
				Annotations       map[string]string
			}
		}
		if err := json.Unmarshal(data, &m); err != nil || m.ArtifactType != GuestType || len(m.Layers) != 1 ||
			m.Layers[0].MediaType != "application/zstd" || m.Layers[0].Digest != r.Digest ||
			m.Layers[0].Annotations["org.opencontainers.image.title"] != GuestFile {
			return "", fmt.Errorf("conflicting guest manifest")
		}
	}
	return "ghcr.io/tdesaules-agentic/" + r.Name + "@" + digest, nil
}
