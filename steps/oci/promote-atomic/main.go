package main

import (
	"github.com/tdesaules/github-actions/shared/atomicrelease"
	"github.com/tdesaules/github-actions/shared/workflow"
	"os"
)

func run() error {
	version, head := os.Getenv("GITHUB_REF_NAME"), os.Getenv("GITHUB_SHA")
	if _, err := atomicrelease.DeliveryTag(version); err != nil {
		return err
	}
	const dir = ".build/qualified"
	b, err := atomicrelease.Verify(dir, head, version, os.Getenv("GITHUB_RUN_ID"), os.Getenv("GITHUB_RUN_ATTEMPT"))
	if err != nil {
		return err
	}
	if err = atomicrelease.VerifyPayloads(dir, b.ISO.Files, b.ISO); err != nil {
		return err
	}
	e := atomicrelease.Evidence{SchemaVersion: 1, SourceSHA: head, Version: version, Image: os.Getenv("OS_INDEX"), ISO: os.Getenv("INSTALLER"), ISOFile: b.ISO.Archive, ISOSHA256: b.ISO.SHA256, ISOFiles: b.ISO.Files, Architectures: []string{"amd64", "arm64"}, Qualified: b}
	d, err := atomicrelease.VerifyDelivery(e)
	if err != nil {
		return err
	}
	if d.Latest {
		if err = d.Remote.Promote(d.Index); err != nil {
			return err
		}
	}
	return atomicrelease.Write(".build/atomic-publication.json", e)
}
func main() { workflow.Main("oci-promote-atomic 1", run) }
