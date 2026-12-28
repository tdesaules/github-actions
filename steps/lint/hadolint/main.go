package main

import "github.com/tdesaules/github-actions/shared/check"

func main() {
	check.Main("hadolint 2.18.0", check.External("/bin/hadolint"))
}
