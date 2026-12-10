// Package cargoproject reads the package identity shared by build and release.
package cargoproject

import (
	"fmt"
	"github.com/pelletier/go-toml/v2"
	"os"
	"regexp"
)

func Name() (string, error) {
	b, e := os.ReadFile("Cargo.toml")
	if e != nil {
		return "", e
	}
	var m struct {
		Package struct {
			Name string `toml:"name"`
		} `toml:"package"`
	}
	if e = toml.Unmarshal(b, &m); e != nil {
		return "", e
	}
	if !regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_-]*$`).MatchString(m.Package.Name) {
		return "", fmt.Errorf("invalid Cargo package identity")
	}
	return m.Package.Name, nil
}
