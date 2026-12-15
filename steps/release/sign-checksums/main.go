package main

import (
	"fmt"
	runtime "github.com/tdesaules/github-actions/shared/runtime"
	"os"
	"os/exec"
	"strings"
)

func sign() error {
	if os.Getenv("GITHUB_EVENT_NAME") != "push" || !strings.HasPrefix(os.Getenv("GITHUB_REF"), "refs/tags/") {
		return fmt.Errorf("expected tag push")
	}
	const file = "release-assets/SHA256SUMS"
	token, err := runtime.OIDCToken()
	if err != nil {
		return err
	}
	path, cleanup, err := runtime.IdentityTokenFile(token)
	if err != nil {
		return err
	}
	defer cleanup()
	const bundle = file + ".sigstore.json"
	tmp := "release-assets/.bundle"
	defer os.Remove(tmp)
	cmd := exec.Command("/cosign", "sign-blob", "--yes", "--identity-token", path, "--bundle", tmp, file)
	cmd.Stderr = os.Stderr
	if err = cmd.Run(); err != nil {
		return err
	}
	return os.Rename(tmp, bundle)
}
func main() {
	if len(os.Args) == 2 && os.Args[1] == "--tool-version" {
		cmd := exec.Command("/cosign", "version")
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		if cmd.Run() != nil {
			os.Exit(1)
		}
		return
	}
	if err := sign(); err != nil {
		fmt.Fprintln(os.Stderr, "::warning::Checksum signing unavailable:", err)
		os.Exit(1)
	}
}
