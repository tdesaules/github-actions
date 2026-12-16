package publication

import (
	"fmt"
	"os"
	"strings"

	"github.com/tdesaules/github-actions/shared/catalog"
	action "github.com/tdesaules/github-actions/shared/runtime"
	"github.com/tdesaules/github-actions/shared/workflow"
)

func Publish(directory string) error {
	cleanup, err := Auth()
	if err != nil {
		return err
	}
	defer cleanup()
	if name := os.Getenv("PUBLISH_STEP"); name != "" {
		return publishStep(name)
	}
	state, err := Load(directory)
	if err != nil {
		return err
	}
	for _, image := range state.Images {
		image.Published, image.Signed = false, false
	}
	if err = Save(directory, state); err != nil {
		return err
	}
	owners, err := catalog.Discover()
	if err != nil {
		return err
	}
	for _, owner := range owners {
		if state.Image != "" && owner.Name != state.Image {
			continue
		}
		image := state.Images[owner.Name]
		if !image.Reused {
			paths, err := ArchivePaths(directory, image)
			if err != nil {
				return err
			}
			layout, err := os.MkdirTemp("", "publish-layout-")
			if err != nil {
				return err
			}
			err = func() error {
				defer os.RemoveAll(layout)
				raw, err := action.AssembleIndex(paths, layout)
				if err != nil {
					return err
				}
				if Hash(raw) != strings.Split(image.Reference, "@")[1] {
					return fmt.Errorf("publication plan differs from archives")
				}
				missing := false
				for _, reference := range References(image) {
					existing, err := rawOptional(reference)
					if err != nil {
						return err
					}
					if existing == nil {
						missing = true
					} else if Hash(existing) != strings.Split(reference, "@")[1] {
						return fmt.Errorf("refusing to overwrite inconsistent registry content: %s", reference)
					}
				}
				if !missing {
					return nil
				}
				return catalog.Run("skopeo", "copy", "--all", "--preserve-digests", "oci:"+layout+":index", "docker://"+image.Reference)
			}()
			if err != nil {
				return err
			}
		}
		raw, err := Raw(image.Reference)
		if err != nil {
			return err
		}
		if Hash(raw) != strings.Split(image.Reference, "@")[1] {
			return fmt.Errorf("published index digest mismatch")
		}
		children, err := Children(raw)
		if err != nil {
			return err
		}
		for arch, digest := range image.Platforms {
			if children[arch] != digest {
				return fmt.Errorf("published child differs from tested archive")
			}
			child, err := Raw(strings.Split(image.Reference, "@")[0] + "@" + digest)
			if err != nil {
				return err
			}
			if Hash(child) != digest {
				return fmt.Errorf("published child digest mismatch")
			}
		}
		image.Published = true
		if err = Save(directory, state); err != nil {
			return err
		}
	}
	return nil
}

// Keep the original digest-addressed repository intact for existing users.
// Only verified tag jobs may introduce an immutable per-component alias.
func publishStep(name string) error {
	tag := os.Getenv("GITHUB_REF_NAME")
	if !Stable.MatchString(tag) || os.Getenv("GITHUB_REF") != "refs/tags/"+tag || os.Getenv("GITHUB_EVENT_NAME") != "push" {
		return fmt.Errorf("expected tag push")
	}
	sha, err := Revision()
	if err != nil || sha != os.Getenv("GITHUB_SHA") {
		return fmt.Errorf("wrong checkout")
	}
	components, err := catalog.Components()
	if err != nil {
		return err
	}
	for _, c := range components {
		if c.Image == "" || c.Name != name {
			continue
		}
		if !Stable.MatchString(c.Version) {
			return fmt.Errorf("missing component version")
		}
		b, err := os.ReadFile(c.Owner + "/action.yml")
		if err != nil {
			return err
		}
		_, ref, err := catalog.Reference(b, c.Owner)
		if err != nil || !catalog.Pinned.MatchString(ref) {
			return fmt.Errorf("invalid verified step")
		}
		target := "ghcr.io/" + strings.ToLower(os.Getenv("GITHUB_REPOSITORY")) + "/" + c.Directory + ":" + c.Version
		raw, err := rawOptional(target)
		if err != nil {
			return err
		}
		if raw == nil {
			if err = catalog.Run("skopeo", "copy", "--all", "--preserve-digests", "docker://"+ref, "docker://"+target); err != nil {
				return err
			}
			raw, err = Raw(target)
			if err != nil {
				return err
			}
		}
		if Hash(raw) != strings.Split(ref, "@")[1] {
			return fmt.Errorf("conflicting component version %s", target)
		}
		children, err := Children(raw)
		if err != nil {
			return err
		}
		for _, digest := range children {
			child, err := Raw(strings.Split(target, ":")[0] + "@" + digest)
			if err != nil || Hash(child) != digest {
				return fmt.Errorf("unverified child %s", digest)
			}
		}
		repo := strings.Split(target, ":")[0]
		for arch, digest := range children {
			if err = workflow.Output(arch, repo+"@"+digest); err != nil {
				return err
			}
		}
		return workflow.Output("index", repo+"@"+Hash(raw))
	}
	return fmt.Errorf("unknown step %q", name)
}
