package main

import (
	"flag"
	"fmt"
	"github.com/tdesaules/github-actions/shared/catalog"
	"github.com/tdesaules/github-actions/shared/publication"
	"github.com/tdesaules/github-actions/shared/workflow"
	"os"
)

func run() error {
	tag := flag.String("tag", os.Getenv("INPUT_TAG"), "release tag bound to checkout")
	flag.Parse()
	if flag.NArg() != 0 {
		return fmt.Errorf("unexpected arguments")
	}
	cleanup, err := publication.Auth()
	if err != nil {
		return err
	}
	defer cleanup()
	state, err := publication.ValidateTagCatalog(*tag)
	if err != nil || os.Getenv("RELEASE_ASSETS") != "true" {
		return err
	}
	state.Version = *tag
	if os.Getenv("EXPLICIT_COMPONENTS") == "true" {
		state.Components, err = catalog.Components()
		if err != nil {
			return err
		}
	}
	state.Revision, err = publication.Revision()
	if err != nil {
		return err
	}
	return catalog.Write(".build/verified/catalog.json", state)
}
func main() { workflow.Main("test-catalog-publication 1", run) }
