package main

import "github.com/tdesaules/github-actions/shared/check"

func main() {
	check.Main("actionlint bfc8e29f6734", check.External("/usr/bin/actionlint", "-shellcheck=", "-pyflakes="))
}
