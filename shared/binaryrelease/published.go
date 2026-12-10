package binaryrelease

import (
	"fmt"
	"os"
	"path/filepath"
)

// ReadPublished consumes only public release assets; it never consults Actions retention.
func ReadPublished(extract func(string, string) error) error {
	if e := LoadComponent(); e != nil {
		return e
	}
	a, e := NewAPI()
	if e != nil {
		return e
	}
	return a.readPublished(extract)
}
func (a API) readPublished(extract func(string, string) error) error {
	var release Release
	status, e := a.json("GET", "/releases/latest", nil, &release)
	if status == 404 {
		return Output("found", "false")
	}
	if e != nil {
		return e
	}
	if release.Draft || release.Prerelease {
		return fmt.Errorf("expected stable release")
	}
	m, _, e := ReadTag(release.Tag)
	if e != nil {
		return e
	}
	assets, e := a.assets(release.ID)
	if e != nil {
		return e
	}
	base := ".build/published"
	if e = os.MkdirAll(filepath.Dir(base), 0755); e != nil {
		return e
	}
	if e = os.Mkdir(base, 0755); e != nil {
		return e
	}
	for _, b := range m.Artifacts {
		name := Component + "-" + m.Version + "-linux-" + b.Arch + ".tar.gz"
		if name != b.Archive {
			return fmt.Errorf("archive identity mismatch")
		}
		var id int64
		for _, asset := range assets {
			if asset.Name == name {
				if id != 0 || asset.ID <= 0 {
					return fmt.Errorf("invalid duplicate asset")
				}
				id = asset.ID
			}
		}
		if id == 0 {
			return fmt.Errorf("missing release asset %s", name)
		}
		p := filepath.Join(base, name)
		if e = a.Download(fmt.Sprintf("/releases/assets/%d", id), p); e != nil {
			return e
		}
		sum, e := Hash(p)
		if e != nil || sum != b.SHA256 {
			return fmt.Errorf("release asset checksum mismatch")
		}
		if e = extract(p, filepath.Join(base, b.Arch)); e != nil {
			return e
		}
		if e = Output(b.Arch+"_sha256", sum); e != nil {
			return e
		}
	}
	return Output("found", "true")
}
