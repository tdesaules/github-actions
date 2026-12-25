package main

import (
	"github.com/tdesaules/github-actions/shared/atomicrelease"
	"github.com/tdesaules/github-actions/shared/workflow"
)

func main() { workflow.Main("git-prepare-atomic 1", atomicrelease.PrepareDelivery) }
