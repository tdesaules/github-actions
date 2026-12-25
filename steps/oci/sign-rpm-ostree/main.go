package main

import (
	"fmt"
	"github.com/tdesaules/github-actions/shared/workflow"
	"os"
	"os/exec"
	"regexp"
)

func arguments(repo, image string) ([]string, error) {
	if !regexp.MustCompile(`^[a-z0-9][a-z0-9-]*/[a-z0-9][a-z0-9._-]*$`).MatchString(repo) ||
		!regexp.MustCompile(`^ghcr.io/`+regexp.QuoteMeta(repo)+`@sha256:[0-9a-f]{64}$`).MatchString(image) {
		return nil, fmt.Errorf("require this repository's immutable OS index")
	}
	return []string{"sign", "--yes", "--recursive", "--key=env://COSIGN_PRIVATE_KEY", "--use-signing-config=false", "--new-bundle-format=false", "--registry-referrers-mode=legacy", "--k8s-keychain", image}, nil
}
func run() error {
	args, err := arguments(os.Getenv("GITHUB_REPOSITORY"), os.Getenv("OS_INDEX"))
	if err != nil {
		return err
	}
	if os.Getenv("GITHUB_EVENT_NAME") != "push" || os.Getenv("GITHUB_REF_TYPE") != "tag" || os.Getenv("COSIGN_PRIVATE_KEY") == "" || os.Getenv("GITHUB_TOKEN") == "" {
		return fmt.Errorf("requires a tag push and signing credentials")
	}
	cmd := exec.Command("/cosign", args...)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	return cmd.Run()
}
func main() { workflow.Main("oci-sign-rpm-ostree 1", run) }
