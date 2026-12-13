"""One-time activation of already qualified controls that discover steps/.

Default: download and verify only. --publish uses OCI tooling in containers
and emits a local patch; it never edits a checkout, pushes Git or creates tags.
"""

import argparse
import difflib
import hashlib
import json
import os
from pathlib import Path
import shutil
import subprocess
import zipfile

from ci import ROOT, aggregate, discover, image_reference, pinned_metadata
from images import ENGINE, container
from oci_archive import inspect_archive

REPO = "tdesaules/github-actions"
RUN = 49146804836
SHA = "298fa12f34dfb1e35c809e4899409b056b803303"
# These consumers embed catalog discovery, the selector or its publication policy.
CONTROLS = (
    "workflow-get-image-matrix",
    "workflow-get-changed-files",
    "check-test-catalog",
    "check-test-action-metadata",
    "workflow-test-artifact-source",
    "workflow-new-publication-plan",
    "workflow-publish-catalog-images",
    "workflow-complete-release",
    "workflow-new-catalog-signatures",
    "workflow-test-catalog-signatures",
    "workflow-test-catalog-publication",
)


def api(path, *args):
    return json.loads(
        subprocess.check_output(["gh", "api", *args, f"repos/{REPO}/actions/{path}"])
    )


def verify_run():
    run = api(f"runs/{RUN}")
    if (
        run["head_sha"],
        run["event"],
        run["head_branch"],
        run["path"],
        run["status"],
        run["conclusion"],
        run["run_attempt"],
    ) != (SHA, "push", "main", ".github/workflows/main.yml", "completed", "success", 1):
        raise ValueError("unexpected bootstrap run identity, result or attempt")


def download(artifact, dest):
    archive = dest.with_suffix(".zip")
    if not archive.exists():
        partial = dest.with_suffix(".partial")
        try:
            with partial.open("wb") as f:
                subprocess.run(
                    [
                        "gh",
                        "api",
                        f"repos/{REPO}/actions/artifacts/{artifact['id']}/zip",
                    ],
                    stdout=f,
                    check=True,
                )
            partial.replace(archive)
        finally:
            partial.unlink(missing_ok=True)
    with archive.open("rb") as f:
        if (
            "sha256:" + hashlib.file_digest(f, "sha256").hexdigest()
            != artifact["digest"]
        ):
            raise ValueError("artifact ZIP checksum mismatch")
    dest.mkdir(exist_ok=True)
    with zipfile.ZipFile(archive) as z:
        for name in ("image.oci.tar", "build.json", "metadata.json"):
            if z.namelist().count(name) != 1:
                raise ValueError(f"expected exactly one {name} in {archive}")
            with z.open(name) as src, (dest / name).open("wb") as out:
                shutil.copyfileobj(src, out)


def verify_pair(directory, image):
    paths = [
        directory / f"{image}-{arch}" / "metadata.json" for arch in ("amd64", "arm64")
    ]
    results = aggregate(paths)
    for path in paths:
        metadata = json.loads(path.read_text())
        build = json.loads(path.with_name("build.json").read_text())
        if (
            metadata["image"] != image
            or metadata["revision"] != SHA
            or metadata["version"] != f"0.0.0-sha-{SHA[:12]}-{RUN}"
            or metadata["tested"] is not True
            or build.get("tested") is not False
            or any(
                metadata[key] != build[key]
                for key in ("image", "arch", "archive_sha256", "revision", "version")
            )
            or path.parent.name != image + "-" + metadata["arch"]
            or inspect_archive(path.with_name("image.oci.tar"))["digest"]
            != metadata["digest"]
        ):
            raise ValueError(f"wrong native evidence: {path}")
    return {row["arch"]: row["digest"] for row in results}


def promote(directory, image, expected):
    _, tool = image_reference(ROOT / "oci/merge-image-index/action.yml")
    repo = "ghcr.io/" + REPO + "/" + image
    destination = "docker://" + repo
    output = image + ".json"
    container(
        tool,
        "merge-image-index",
        directory,
        {
            "sources": json.dumps(
                [f"{image}-{a}/image.oci.tar" for a in ("amd64", "arm64")]
            ),
            "destination": destination,
            "output": output,
            "registry": "ghcr.io",
            "registry-username": os.environ["GHCR_USERNAME"],
            "registry-password": os.environ["GHCR_TOKEN"],
        },
    )
    raw = (directory / output).read_bytes()
    manifests = json.loads(raw)["manifests"]
    if (
        len(manifests) != 2
        or {m["platform"]["architecture"]: m["digest"] for m in manifests} != expected
    ):
        raise ValueError("published index does not match the two qualified platforms")
    digest = "sha256:" + hashlib.sha256(raw).hexdigest()
    # Anonymous pulls are required for hosted runner action resolution.
    for value in [digest, *expected.values()]:
        remote = subprocess.check_output(
            [
                ENGINE,
                "run",
                "--rm",
                "--entrypoint=/usr/bin/skopeo",
                tool,
                "inspect",
                "--raw",
                destination + "@" + value,
            ]
        )
        if "sha256:" + hashlib.sha256(remote).hexdigest() != value:
            raise ValueError("unexpected remote manifest")
    return repo + "@" + digest


def check_sources():
    # This one-time bridge is only valid for the control sources qualified
    # by RUN. Consumer composites and steps/ are deliberately independent.
    subprocess.run(
        ["git", "merge-base", "--is-ancestor", SHA, "HEAD"], cwd=ROOT, check=True
    )
    subprocess.run(
        [
            "git",
            "diff",
            "--exit-code",
            "--quiet",
            SHA,
            "--",
            "check",
            "workflow",
            "shared",
            "oci",
            "go.mod",
            "go.sum",
            "LICENSE",
            ".dockerignore",
            ".containerignore",
        ],
        cwd=ROOT,
        check=True,
    )


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument(
        "directory",
        type=Path,
        help="dedicated external directory for verified archives",
    )
    parser.add_argument(
        "--publish",
        action="store_true",
        help="promote the verified controls and emit a patch",
    )
    args = parser.parse_args()
    directory = args.directory.resolve()
    if directory.is_relative_to(ROOT):
        parser.error("use an external directory")
    check_sources()
    if args.publish and not (os.getenv("GHCR_USERNAME") and os.getenv("GHCR_TOKEN")):
        parser.error("publishing requires GHCR_USERNAME and GHCR_TOKEN")
    directory.mkdir(parents=True, exist_ok=True)
    verify_run()
    pages = api(f"runs/{RUN}/artifacts?per_page=100", "--paginate", "--slurp")
    verified = {}
    for image in CONTROLS:
        for arch in ("amd64", "arm64"):
            name = f"{image}-{arch}"
            (artifact,) = [
                a
                for p in pages
                for a in p["artifacts"]
                if a["name"] == f"oci-{name}-{RUN}"
            ]
            if artifact["expired"] or artifact["workflow_run"]["head_sha"] != SHA:
                raise ValueError("expired or mismatched bootstrap evidence")
            download(artifact, directory / name)
        verified[image] = verify_pair(directory, image)
        print("Verified", image, flush=True)
    verify_run()
    if not args.publish:
        return
    _, owners = discover()
    patch = []
    check_sources()
    for image in CONTROLS:
        path = Path(owners[image]) / "action.yml"
        ref = promote(directory, image, verified[image])
        updated = pinned_metadata(ROOT / path, ref)
        patch.extend(
            difflib.unified_diff(
                (ROOT / path).read_text().splitlines(True),
                updated.splitlines(True),
                fromfile="a/" + str(path),
                tofile="b/" + str(path),
            )
        )
    verify_run()
    (directory / "controls.patch").write_text("".join(patch))
    print("Review controls.patch; signing was not run by this one-time bootstrap.")


if __name__ == "__main__":
    main()
