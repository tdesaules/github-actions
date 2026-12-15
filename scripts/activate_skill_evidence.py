"""After catalog publication, pin the skills release composite to the verified tag."""

import argparse
import hashlib
import json
from pathlib import Path
import re
import subprocess


ROOT = Path(__file__).resolve().parents[1]
DOWNLOAD = "9000827ccba6bdab643e8b6fd33ac0654aef8333"
STEPS = """  - name: Download shared qualification
    uses: actions/download-artifact@DOWNLOAD_SHA
    with:
      name: repository-tests
  - name: Retrieve skill security reports
    if: ${{ inputs.publish == 'true' }}
    continue-on-error: true
    uses: actions/download-artifact@DOWNLOAD_SHA
    with:
      pattern: security-*
      path: ${{ fromJSON(inputs.matrix).include[0].name && !fromJSON(inputs.matrix).include[1].name && format('security/security-{0}', fromJSON(inputs.matrix).include[0].name) || 'security' }}
  - name: Assemble verified release evidence
    uses: tdesaules/github-actions/steps/release/evidence@RELEASE_SHA
    with:
      references: ${{ steps.inventory.outputs.reused }}
      versions: ${{ inputs.versions }}
      sources: ${{ inputs.sources }}
      components: ${{ inputs.components }}
  - name: Sign release checksums
    continue-on-error: true
    uses: tdesaules/github-actions/steps/release/sign-checksums@RELEASE_SHA
"""


def render(text, sha):
    marker = "  - name: Create or update GitHub Release\n"
    if text.count(marker) != 1 or "steps/release/evidence@" in text:
        raise ValueError("unexpected or already activated release composite")
    additions = STEPS.replace("DOWNLOAD_SHA", DOWNLOAD).replace("RELEASE_SHA", sha)
    text = text.replace(marker, additions + marker + "    env:\n      RELEASE_ASSETS: 'true'\n")
    text, count = re.subn(r"steps/skills/release@[a-f0-9]{40}", "steps/skills/release@" + sha, text)
    if count != 1:
        raise ValueError("expected exactly one publisher")
    return text


def git(*args):
    return subprocess.check_output(["git", *args], cwd=ROOT, text=True).strip()


def render_check(text, sha):
    steps = """    env:
      RECORD_RELEASE_TESTS: ${{ github.ref_type == 'tag' }}
  - name: Retain shared qualification
    if: ${{ github.ref_type == 'tag' }}
    uses: actions/upload-artifact@cf430e030ddbb5b0abf93d22962f4752f3646cd9
    with:
      name: repository-tests
      path: repository-tests.json
      overwrite: 'true'
      if-no-files-found: error"""
    text, count = re.subn(r"steps/skills/tests@[a-f0-9]{40}", f"steps/skills/tests@{sha}\n{steps}", text)
    if count != 1 or text.count("RECORD_RELEASE_TESTS") != 1:
        raise ValueError("unexpected or already activated check composite")
    return text


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("tag")
    tag = parser.parse_args().tag
    if not re.fullmatch(r"\d+\.\d+\.\d+", tag):
        parser.error("expected a stable version")
    sha = git("rev-parse", f"refs/tags/{tag}^{{commit}}")
    git("merge-base", "--is-ancestor", sha, "origin/main")
    for step in ("release/evidence", "release/sign-checksums", "skills/release", "skills/tests"):
        meta = git("show", f"{sha}:steps/{step}/action.yml")
        ref = re.search(r"^  image: docker://(\S+@sha256:[a-f0-9]{64})$", meta, re.M)
        if not ref or not ref[1].startswith("ghcr.io/tdesaules/github-actions/" + step.replace("/", "-") + "@"):
            raise ValueError(f"{step}: no published digest")
        raw = subprocess.check_output(["oras", "manifest", "fetch", ref[1]])
        if hashlib.sha256(raw).hexdigest() != ref[1].split("sha256:")[1]:
            raise ValueError(f"{step}: index digest mismatch")
        if sorted(m["platform"]["architecture"] for m in json.loads(raw)["manifests"]) != ["amd64", "arm64"]:
            raise ValueError(f"{step}: incomplete platform set")
    path = ROOT / "composites/skills/release/action.yml"
    check = ROOT / "composites/skills/check/action.yml"
    release_text, check_text = render(path.read_text(), sha), render_check(check.read_text(), sha)
    path.write_text(release_text)
    check.write_text(check_text)
    print("Review and commit both composites; pin the new SHA in the consumer check and release jobs.")


if __name__ == "__main__":
    main()
