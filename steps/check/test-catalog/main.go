package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/tdesaules/github-actions/shared/catalog"
)

var digest = regexp.MustCompile(`@sha256:[a-f0-9]{64}$`)
var fedoraMajor = regexp.MustCompile(`^quay\.io/fedora/fedora(?:-minimal)?:[1-9][0-9]*$`)

func versionedBase(reference string) bool {
	return digest.MatchString(reference) || fedoraMajor.MatchString(reference)
}

var allowedBases = map[string]bool{
	"quay.io/fedora/fedora-minimal": true, "quay.io/fedora/fedora": true,
	"docker.io/library/alpine": true, "docker.io/chainguard/wolfi-base": true,
	"docker.io/redhat/ubi10-micro": true, "docker.io/redhat/ubi10-minimal": true,
}

func reportBase(reference, directory string) {
	repository := strings.Split(strings.Split(reference, "@")[0], ":")[0]
	if reference != "scratch" && !allowedBases[repository] {
		fmt.Fprintf(os.Stderr, "WARNING: %s: base/donor %s is outside the base allowlist; migration required\n", directory, reference)
	}
}

func validate(root string) error { return validateSource(root, false) }

func validateSource(root string, allowSource bool) error {
	owners := map[string]string{}
	for _, family := range catalog.Families(root) {
		paths, err := filepath.Glob(filepath.Join(root, family, "*", "action.yml"))
		if err != nil {
			return err
		}
		for _, path := range paths {
			directory := filepath.Dir(path)
			container, err := os.ReadFile(filepath.Join(directory, "Containerfile"))
			if (family == "workflow" || strings.HasPrefix(family, "steps/")) && os.IsNotExist(err) {
				continue
			}
			if err != nil {
				return err
			}
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			image, reference, err := catalog.Reference(data, directory)
			if err != nil {
				return err
			}
			if !digest.MatchString(reference) && !(allowSource && (reference == "" || strings.HasSuffix(reference, ":unpublished"))) {
				return fmt.Errorf("%s: image must be pinned; source bootstrap requires explicit allow-source", path)
			}
			if filepath.Base(family) != "lint" && image != catalog.Owner(filepath.Base(family), filepath.Base(directory)) {
				return fmt.Errorf("%s: image is not owned by this action", path)
			}
			if owner, exists := owners[image]; exists {
				return fmt.Errorf("%s and %s own %s", owner, directory, image)
			}
			owners[image] = directory
			if _, err := os.Stat(filepath.Join(directory, "main.go")); err != nil {
				return err
			}
			stages := map[string]bool{}
			final := false
			for _, line := range strings.Split(string(container), "\n") {
				fields := strings.Fields(line)
				if len(fields) > 0 && strings.EqualFold(fields[0], "RUN") {
					for _, field := range fields[1:] {
						if strings.HasPrefix(field, "--mount=") {
							for _, option := range strings.Split(strings.TrimPrefix(field, "--mount="), ",") {
								if strings.HasPrefix(option, "from=") {
									source := strings.TrimPrefix(option, "from=")
									if !stages[source] {
										if !versionedBase(source) {
											return fmt.Errorf("%s: unpinned image-backed mount %s", directory, source)
										}
										reportBase(source, directory)
									}
								}
							}
						}
					}
				}
				if len(fields) > 0 && strings.EqualFold(fields[0], "COPY") {
					for _, field := range fields[1:] {
						if strings.HasPrefix(field, "--from=") {
							source := strings.TrimPrefix(field, "--from=")
							if !stages[source] {
								if !versionedBase(source) {
									return fmt.Errorf("%s: unpinned external donor %s", directory, source)
								}
								reportBase(source, directory)
							}
						}
					}
				}
				if len(fields) == 0 || !strings.EqualFold(fields[0], "FROM") {
					continue
				}
				if len(fields) != 4 || !strings.EqualFold(fields[2], "AS") {
					return fmt.Errorf("%s: require named stages", directory)
				}
				base := fields[1]
				if base != "scratch" && !stages[base] && !versionedBase(base) {
					return fmt.Errorf("%s: unpinned base %s", directory, base)
				}
				if !stages[base] {
					reportBase(base, directory)
				}
				stages[fields[3]] = true
				final = fields[3] == "final"
			}
			if !final {
				return fmt.Errorf("%s: last stage must be named final", directory)
			}
		}
	}
	if len(owners) == 0 {
		return fmt.Errorf("no container actions found")
	}
	fmt.Printf("Validated %d independent image definitions; base-policy warnings are reported separately\n", len(owners))
	return nil
}

func main() {
	directory := flag.String("directory", os.Getenv("INPUT_DIRECTORY"), "catalogue root")
	allowSource := flag.Bool("allow-source", os.Getenv("INPUT_ALLOW-SOURCE") == "true", "allow unpublished source during qualification only")
	version := flag.Bool("tool-version", false, "print validator version")
	flag.Parse()
	if *version {
		fmt.Println("catalog 1")
		return
	}
	if flag.NArg() != 0 {
		fmt.Fprintln(os.Stderr, "unexpected positional arguments")
		os.Exit(1)
	}
	if *directory == "" {
		*directory = "."
	}
	if *allowSource && strings.HasPrefix(os.Getenv("GITHUB_REF"), "refs/tags/") {
		fmt.Fprintln(os.Stderr, "source bootstrap is forbidden on release tags")
		os.Exit(1)
	}
	if err := validateSource(*directory, *allowSource); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
