package main

import (
	"fmt"
	"github.com/tdesaules/github-actions/shared/binaryrelease"
	"os"
)

func main() {
	if e := binaryrelease.RunCLI("plan-rust-release 1", os.Args[1:], []string{"directory", "event", "ref", "before", "source-sha", "mode", "output", "config"}, os.Stdout, binaryrelease.PlanRustAction); e != nil {
		fmt.Fprintln(os.Stderr, e)
		os.Exit(1)
	}
}
