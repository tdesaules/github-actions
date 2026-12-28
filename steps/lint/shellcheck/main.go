package main

import "github.com/tdesaules/github-actions/shared/check"

func main() {
	check.Main("shellcheck 0.12.0", check.External("/bin/shellcheck"))
}
