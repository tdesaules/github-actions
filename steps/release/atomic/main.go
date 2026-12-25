package main

import (
	"github.com/tdesaules/github-actions/shared/atomicrelease"
	"github.com/tdesaules/github-actions/shared/binaryrelease"
	"github.com/tdesaules/github-actions/shared/workflow"
)

func run() error {
	var e atomicrelease.Evidence
	if err := atomicrelease.Decode(".build/atomic-publication.json", &e); err != nil {
		return err
	}
	d, err := atomicrelease.VerifyDelivery(e)
	if err != nil {
		return err
	}
	api, err := binaryrelease.NewAPI()
	if err != nil {
		return err
	}
	url, err := d.Remote.Release(e, d.Target, d.Notes, d.Latest)
	if err != nil {
		return err
	}
	if err = api.PublishEvidence(e.Version, d.Target, "release-assets"); err != nil {
		return err
	}
	return workflow.Output("release-url", url)
}
func main() { workflow.Main("release-atomic 1", run) }
