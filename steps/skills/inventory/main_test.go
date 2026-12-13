package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha1"
	"crypto/sha256"
	"fmt"
	"testing"
)

func fixture(t *testing.T, script string) (object, receipt, []byte) {
	t.Helper()
	var buf bytes.Buffer
	z := gzip.NewWriter(&buf)
	w := tar.NewWriter(z)
	files := []any{}
	entries := map[string]string{"SKILL.md": "---\nname: example\nlicense: MIT\n---\n# Example\ntext: not: YAML"}
	if script != "" {
		entries["test.py"] = script
	}
	for name, body := range entries {
		if err := w.WriteHeader(&tar.Header{Name: "example/" + name, Size: int64(len(body)), Mode: 0644}); err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(body)); err != nil {
			t.Fatal(err)
		}
		files = append(files, object{"fileName": name, "SPDXID": "SPDXRef-File-" + name, "checksums": []any{object{"algorithm": "SHA256", "checksumValue": fmt.Sprintf("%x", sha256.Sum256([]byte(body)))}, object{"algorithm": "SHA1", "checksumValue": fmt.Sprintf("%x", sha1.Sum([]byte(body)))}}})
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	r := receipt{Name: "example", Version: "1.2.3", Source: "abc", Tested: true, SHA256: fmt.Sprintf("%x", sha256.Sum256(buf.Bytes()))}
	return object{"packages": []any{object{"name": r.Name, "versionInfo": r.Version, "SPDXID": "SPDXRef-DocumentRoot-example"}}, "files": files}, r, buf.Bytes()
}
func TestInventory(t *testing.T) {
	for _, s := range []string{"", "# /// script\n# dependencies = [\"PyYAML==6.0.3\"]\n# ///\n"} {
		d, r, b := fixture(t, s)
		files, deps, err := inventory(d, r, b)
		if err != nil {
			t.Fatal(err)
		}
		if s == "" && (files != 1 || deps != 0) || s != "" && (files != 2 || deps != 1) {
			t.Fatal(files, deps)
		}
		if d["packages"].([]any)[0].(object)["licenseDeclared"] != "MIT" {
			t.Fatal("wrong license")
		}
	}
}
func TestInvalidEvidence(t *testing.T) {
	d, r, b := fixture(t, "")
	if _, _, err := inventory(d, r, append(b, 0)); err == nil {
		t.Fatal("accepted corrupt archive")
	}
	d["files"].([]any)[0].(object)["checksums"] = []any{}
	if _, _, err := inventory(d, r, b); err == nil {
		t.Fatal("accepted missing file digest")
	}
	d, r, b = fixture(t, "# /// script\n# dependencies = [\"yaml>=1\"]\n# ///\n")
	if _, _, err := inventory(d, r, b); err == nil {
		t.Fatal("reported a clean result for unresolved dependencies")
	}
}
