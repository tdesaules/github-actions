"""Render staged delivery contracts offline after the catalog publishes the tools."""
import argparse
import hashlib
import json
from pathlib import Path
import re
import subprocess


ROOT = Path(__file__).resolve().parents[2]
TEMPLATES = ROOT / "templates/agentic"
BUNDLES = ROOT / "composites/agentic"
PRODUCTS = {"agentic-runtime": "settings.json", "gondolin-image": "development.json"}
UPDATED = {"check/commit-messages", "check/workflow-components",
           "oci/inspect-artifact", "release/evidence", "workflow/get-image-matrix"}


def git(*args, cwd=ROOT):
    return subprocess.check_output(["git", *args], cwd=cwd, text=True).strip()


def image(metadata):
    match = re.search(r"^  image: docker://(ghcr.io/tdesaules/github-actions/[\w-]+@sha256:[a-f0-9]{64})$",
                      metadata, re.M)
    if not match:
        raise ValueError("unpublished Docker action")
    return match[1]


def verify_release(tag):
    if not re.fullmatch(r"\d+\.\d+\.\d+", tag) or git("cat-file", "-t", "refs/tags/" + tag) != "tag":
        raise ValueError("expected an annotated catalog release")
    sha = git("rev-parse", f"refs/tags/{tag}^{{commit}}")
    if sha != git("rev-parse", "HEAD") or git("status", "--porcelain"):
        raise ValueError("start from a clean checkout of the released revision")
    remote = git("ls-remote", "origin", f"refs/tags/{tag}^{{}}")
    if remote != f"{sha}\trefs/tags/{tag}^{{}}":
        raise ValueError("release differs from origin")
    tool = image(git("show", "1.17.0:steps/oci/publish-artifact/action.yml"))
    steps = {"workflow/get-image-matrix"}
    for template in TEMPLATES.glob("*.yaml.in"):
        steps.update(re.findall(r"uses: tdesaules/github-actions/steps/([\w/-]+)@", template.read_text()))
    if not UPDATED <= steps:
        raise ValueError("incomplete agentic action interfaces")
    steps.discard("workflow/test-build-artifact/kvm")
    for step in sorted(steps):
        path = f"steps/{step}/action.yml"
        metadata = git("show", f"{sha}:{path}")
        ref = image(metadata.replace("        BUILDER_IMAGE:", "  image:"))
        if step in UPDATED and ref == image(git("show", "1.17.0:" + path)):
            raise ValueError(f"{step}: previous executable still pinned")
        raw = subprocess.check_output(["podman", "run", "--rm", "--entrypoint",
                                       "/usr/bin/oras", tool, "manifest", "fetch", ref])
        if hashlib.sha256(raw).hexdigest() != ref.split(":")[-1]:
            raise ValueError(f"{step}: registry digest mismatch")
        platforms = sorted((m["platform"]["os"], m["platform"]["architecture"])
                           for m in json.loads(raw)["manifests"])
        if platforms != [("linux", "amd64"), ("linux", "arm64")]:
            raise ValueError(f"{step}: incomplete native publication")
    return sha


def render_planner(dest, sha):
    path = Path("composites/catalog/check/action.yml")
    text = (ROOT / path).read_text()
    text, count = re.subn(r"(steps/workflow/get-image-matrix@)[0-9a-f]{40}",
                          rf"\g<1>{sha}", text)
    if count != 1:
        raise ValueError("unexpected planner interface")
    (dest / path).parent.mkdir(parents=True, exist_ok=True)
    (dest / path).write_text(text)


def render_bundles(dest, sha, planner):
    for name in ("development", "release"):
        path = Path(f".github/workflows/{name}.yaml")
        text = (ROOT / path).read_text()
        text, count = re.subn(r"(composites/catalog/check@)[0-9a-f]{40}",
                              rf"\g<1>{planner}", text)
        if count != 1:
            raise ValueError("unexpected catalog check job")
        (dest / path).parent.mkdir(parents=True, exist_ok=True)
        (dest / path).write_text(text)
    graph = Path(".github/workflows/development.yaml")
    workflow = (dest / graph).read_text()
    start = workflow.index("  composite-agentic-release-prepare:\n")
    end = workflow.index("\n  composite-lint:\n", start)
    block = workflow[start:end]
    dep = "    - composite-agentic-release-prepare\n"
    if workflow.count(dep) != 2 or "  composite-agentic-publish:" in workflow:
        raise ValueError("unexpected catalog graph")
    additions = ""
    deps = ""
    for name in ("build", "check", "publish", "release"):
        folder = dest / "composites/agentic" / name
        folder.mkdir(parents=True, exist_ok=name in ("build", "check"))
        text = (TEMPLATES / f"{name}.yaml.in").read_text().replace("@CATALOG_SHA", "@" + sha)
        (folder / "action.yml").write_text(text)
        if name == "build":
            (folder / "README.md").write_bytes((TEMPLATES / "build.md").read_bytes())
            continue
        if name == "check":
            continue
        (folder / "cliff.toml").write_bytes((BUNDLES / "check/cliff.toml").read_bytes())
        (folder / "CHANGELOG.md").write_text("# Changelog\n\n## Unreleased\n")
        (folder / "README.md").write_text(
            f"# Agentic {name}\n\nTag-only [contract](action.yml). Requires the current run's "
            "KVM qualification\nand a repository-scoped GitHub token. "
            "Conflicting registry bytes fail closed.\n")
        additions += "\n" + block.replace("release-prepare", name)
        deps += dep.replace("release-prepare", name)
    (dest / graph).parent.mkdir(parents=True, exist_ok=True)
    (dest / graph).write_text((workflow[:end] + additions + workflow[end:]).replace(dep, dep + deps))


def render_product(dest, product, sha):
    text = (TEMPLATES / "development.yaml.in").read_text()
    path = dest / ".github/workflows/development.yaml"
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(text.replace("@CATALOG_SHA", "@" + sha).replace(
        "PRODUCT_NAME", product).replace("PRODUCT_CONFIG", PRODUCTS[product]))


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    group = parser.add_mutually_exclusive_group(required=True)
    group.add_argument("--preview", type=Path, help="new directory outside all checkouts")
    group.add_argument("--release", help="catalog tag with published Docker steps")
    group.add_argument("--bundles", action="store_true", help="after committing the checked planner pin")
    group.add_argument("--consumer", type=Path, help="clean product checkout, after composite push")
    args = parser.parse_args()
    if args.preview:
        args.preview.mkdir(parents=True)
        sha = git("rev-parse", "HEAD")
        render_planner(args.preview / "catalog", sha)
        render_bundles(args.preview / "catalog", sha, sha)
        for product in PRODUCTS:
            render_product(args.preview / product, product, sha)
    elif args.release:
        render_planner(ROOT, verify_release(args.release))
    elif args.bundles:
        parent = git("rev-parse", "HEAD^")
        if (git("status", "--porcelain") or
                git("diff", "--name-only", parent, "HEAD") != "composites/catalog/check/action.yml" or
                "get-image-matrix@" + parent not in (ROOT / "composites/catalog/check/action.yml").read_text()):
            raise ValueError("commit only the verified planner change first")
        render_bundles(ROOT, parent, git("rev-parse", "HEAD"))
    else:
        sha = git("rev-parse", "HEAD")
        if git("status", "--porcelain") or git("ls-remote", "origin", "refs/heads/main") != sha + "\trefs/heads/main":
            raise ValueError("checkout must be the published catalog main")
        for name in ("check", "build", "lint", "publish", "release"):
            git("cat-file", "-e", f"{sha}:composites/agentic/{name}/action.yml")
        repo = args.consumer.resolve()
        remote = git("remote", "get-url", "origin", cwd=repo).removesuffix(".git")
        if repo.name not in PRODUCTS or not remote.endswith("tdesaules-agentic/" + repo.name):
            raise ValueError("expected an agentic product checkout")
        if git("status", "--porcelain", cwd=repo):
            raise ValueError("consumer must be clean")
        render_product(repo, repo.name, sha)


if __name__ == "__main__":
    main()
