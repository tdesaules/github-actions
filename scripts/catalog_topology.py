# /// script
# requires-python = ">=3.11"
# dependencies = ["PyYAML==6.0.3"]
# ///
"""Materialize the catalog graph locally; the runner never generates YAML."""
import argparse
import hashlib
import json
import re
import subprocess

import yaml

import ci

ROOT = ci.ROOT
WF = ROOT / ".github/workflows"
REPO = "tdesaules/github-actions"


def git(*args):
    return subprocess.check_output(["git", *args], cwd=ROOT, text=True).strip()


def read(path):
    return yaml.safe_load(path.read_text())


def write(path, data):
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(yaml.safe_dump(data, sort_keys=False, width=10000, allow_unicode=True))


def call(name, uses, args=None, **extra):
    return {"name": name, "uses": uses, **({"with": args} if args else {}), **extra}


def owners():
    for image, owner in sorted(ci.discover(ROOT)[1].items()):
        rel = owner.removeprefix("steps/")
        yield image, owner, rel


def verify_controls(revision, required=None):
    """Compare actual native publications, not only the syntactic digest pins."""
    tags = git("tag", "--points-at", revision).splitlines()
    if not any(ci.SEMVER.fullmatch(tag) for tag in tags):
        raise ValueError("activate interfaces only from the published controller release")
    git("merge-base", "--is-ancestor", revision, "origin/main")
    if not git("show", revision + ":steps/workflow/get-image-matrix/action.yml").count("  products:"):
        raise ValueError("the tagged selector does not expose per-component plans")
    remaining = set(CONTROLS) | set(LINTERS.values()) if required is None else set(required)
    for image, owner, rel in owners():
        if rel not in remaining:
            continue
        remaining.remove(rel)
        _, reference = ci.image_reference(ROOT / owner / "action.yml")
        if not reference:
            raise ValueError(f"{image}: publish the controls first")
        raw = subprocess.check_output(["oras", "manifest", "fetch", reference])
        if hashlib.sha256(raw).hexdigest() != reference.split("@sha256:")[1]:
            raise ValueError(f"{image}: index digest mismatch")
        platforms = sorted((m["platform"]["os"], m["platform"]["architecture"])
                           for m in json.loads(raw)["manifests"])
        if platforms != [("linux", "amd64"), ("linux", "arm64")]:
            raise ValueError(f"{image}: required native pair missing")
    if remaining:
        raise ValueError(f"missing controls: {sorted(remaining)}")


def atomic_bundles(revision):
    """Render the pending bundles only after all referenced steps are published."""
    graph = ROOT / ".github/workflows/development.yaml"
    text = graph.read_text()
    start = text.index("  composite-atomic-os:")
    job = text[start:text.index("\n  composite-", start + 1) + 1]
    changes = {}
    required = set()
    for template in sorted((ROOT / "templates/atomic").glob("*.yml.in")):
        name = template.name.removesuffix(".yml.in")
        directory = ROOT / "composites/atomic" / name
        if directory.exists():
            raise ValueError(f"{directory}: already activated")
        source = template.read_text()
        meta = yaml.safe_load(source)
        for step in meta["runs"]["steps"]:
            uses = step["uses"]
            if re.fullmatch(r"actions/[a-z-]+@[0-9a-f]{40}", uses):
                continue
            match = re.fullmatch(r"tdesaules/github-actions/steps/([a-z0-9-]+/[a-z0-9-]+)@CATALOG", uses)
            if not match:
                raise ValueError(f"invalid Atomic dependency {uses}")
            path = match[1]
            required.add(path)
            inputs = read(ROOT / "steps" / path / "action.yml").get("inputs", {})
            supplied = set(step.get("with", {}))
            mandatory = {k for k, v in inputs.items() if v.get("required") and "default" not in v}
            if supplied - inputs.keys() or mandatory - supplied:
                raise ValueError(f"{template}: incompatible inputs for {path}")
        changes[directory / "action.yml"] = source.replace("@CATALOG", "@" + revision)
        changes[directory / "README.md"] = (
            f"# {meta['name']}\n\n{meta['description']}.\n\n"
            "See the [interface](action.yml) and [delivery contract](../../../docs/atomic-delivery.md).\n"
        )
        changes[directory / "CHANGELOG.md"] = "# Changelog\n\n## Unreleased\n"
        changes[directory / "cliff.toml"] = (directory.parent / "os/cliff.toml").read_text()
        product = "atomic-" + name
        new = job.replace("atomic-os", product).replace("atomic/os", "atomic/" + name)
        text = text.replace(job, new + job).replace(
            "    - composite-atomic-os\n", f"    - composite-{product}\n    - composite-atomic-os\n")
        if text.count(f"    - composite-{product}\n") != 2:
            raise ValueError("expected separate publish and release dependencies")
    changes[graph] = text
    return changes, required


def native_routes():
    """GitHub requires literal uses. Only render routing, never test bodies."""
    root = ROOT / "workflow/catalog-native/tests"
    groups = {}
    for image, owner, rel in owners():
        suite = ROOT / owner / "tests/action.yml"
        if not suite.is_file():
            continue
        family = rel.split("/")[0]
        inputs = read(suite).get("inputs", {})
        groups.setdefault(family, []).append(call(
            "Test " + rel, "./" + owner + "/tests",
            {k: "${{ inputs." + k + " }}" for k in inputs},
            **{"if": f"fromJSON(inputs.row).image == '{image}'"}))

    routes = []
    for family, steps in sorted(groups.items()):
        fields = sorted({"row"}.union(*(step.get("with", {}) for step in steps)))
        routes.append(call("Test " + family + " actions", "./workflow/catalog-native/tests/" + family,
                           {k: "${{ inputs." + k + " }}" for k in fields},
                           **{"if": f"startsWith(fromJSON(inputs.row).directory, 'steps/{family}/')"}))
        yield root / family / "action.yml", route_bundle(family, fields, steps)
    yield root / "action.yml", route_bundle("native", ["row", "port", "candidate-image", "rust-source-sha"], routes)


def route_bundle(name, fields, steps):
    return {"name": name + " tests", "description": "Generated by catalog_topology.py native",
            "inputs": {k: {"description": k.replace("-", " "), "required": True} for k in fields},
            "runs": {"using": "composite", "steps": steps}}


CONTROLS = {
    "workflow/get-changed-files": "check",
    "check/commit-messages": "check",
    "maintenance/update-dependencies": "maintenance",
}
LINTERS = {"gofmt": "lint/go", "ruff": "lint/python", "json": "lint/json", "renovate": "lint/renovate"}


def repin(text, action, revision):
    prefix = f"{REPO}/{action}@"
    result, count = re.subn(re.escape(prefix) + r"[0-9a-f]{40}\b", prefix + revision, text)
    if not count:
        raise ValueError(f"missing literal pin: {action}")
    return result


def controls(revision):
    """Prepare separate reviewable composite changes after native publication."""
    root = ROOT / "composites/catalog"
    changes = {}
    for step, job in CONTROLS.items():
        path = root / job / "action.yml"
        changes[path] = repin(changes.get(path, path.read_text()), "steps/" + step, revision)
    path = root / "lint/action.yml"
    data = read(path)
    steps = data["runs"]["steps"]
    for key, step in LINTERS.items():
        ref = f"{REPO}/steps/{step}@"
        args = {} if key == "renovate" else {"files": "${{ toJSON(fromJSON(inputs.checks)." + key + ") }}"}
        guard = "${{ !cancelled() && fromJSON(inputs.checks)." + key + "[0] != null }}"
        entry = call("Lint " + key, ref + revision, args, **{"if": guard})
        existing = next((s for s in steps if s["uses"].startswith(ref)), None)
        if existing:
            existing.update(entry)
        else:
            steps.append(entry)
    changes[path] = yaml.safe_dump(data, sort_keys=False, width=10000)
    return changes


def callers(revision):
    changes = {}
    for name in ("development", "release", "maintenance"):
        path = WF / (name + ".yaml")
        text = path.read_text()
        for job in (["maintenance"] if name == "maintenance" else ["check", "lint"]):
            bundle = read(ROOT / "composites/catalog" / job / "action.yml")
            targets = [k for k, v in CONTROLS.items() if v == job] or LINTERS.values()
            for step in targets:
                if not any(s["uses"].startswith(f"{REPO}/steps/{step}@") for s in bundle["runs"]["steps"]):
                    raise ValueError(f"commit {job} with {step} first")
            text = repin(text, "composites/catalog/" + job, revision)
        changes[path] = text
    return changes


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("phase", choices=["native", "controls", "callers", "atomic"])
    phase = parser.parse_args().phase
    if phase == "native":
        for path, data in native_routes():
            write(path, data)
        return
    if git("status", "--porcelain"):
        parser.error("start each activation phase at a clean committed revision")
    if phase == "atomic":
        revision = git("rev-parse", "HEAD")
        changes, required = atomic_bundles(revision)
        verify_controls(revision, required)
    elif phase == "controls":
        revision = git("rev-parse", "HEAD")
        verify_controls(revision)
        changes = controls(revision)
    else:
        changes = callers(git("rev-parse", "HEAD"))
    for path, text in changes.items():
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_text(text)


if __name__ == "__main__":
    main()
