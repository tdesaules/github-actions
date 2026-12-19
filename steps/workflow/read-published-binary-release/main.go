package main

import (
	"fmt"
	"github.com/tdesaules/github-actions/shared/binaryrelease"
	"github.com/tdesaules/github-actions/shared/rustgtk"
	"os"
)

func main() {
	if e := binaryrelease.RunCLI("read-published-binary-release 1", os.Args[1:], nil, os.Stdout, func() error { return binaryrelease.ReadPublished(rustgtk.Extract) }); e != nil {
		fmt.Fprintln(os.Stderr, e)
		os.Exit(1)
	}
}
