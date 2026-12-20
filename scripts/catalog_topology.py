# /// script
# requires-python = ">=3.11"
# dependencies = ["PyYAML==6.0.3"]
# ///
"""Materialize the catalog graph locally; the runner never generates YAML."""
import argparse
from copy import deepcopy
import hashlib
import json
import subprocess

import yaml

import ci

ROOT = ci.ROOT
WF = ROOT / ".github/workflows"
REPO = "tdesaules/github-actions"
RUN_NAME = "(${{ github.ref_type }}/${{ github.ref_name }}): ${{ github.workflow }}"
CHECKOUT = "actions/checkout@3d3c42e5aac5ba805825da76410c181273ba90b1"
DOWNLOAD = "actions/download-artifact@9000827ccba6bdab643e8b6fd33ac0654aef8333"
UPLOAD = "actions/upload-artifact@cf430e030ddbb5b0abf93d22962f4752f3646cd9"
MODE = "${{ github.ref_type == 'tag' && 'release' || 'development' }}"
TEMPLATE = '''[changelog]
header = ""
body = """
{% for commit in commits %}- {{ commit.message }}
{% endfor %}
"""
trim = true

[git]
conventional_commits = true
filter_unconventional = true
filter_commits = true
commit_parsers = [
  { field = "breaking", pattern = "true", group = "Changed" },
  { message = "^feat[(:]", group = "Added" },
  { message = "^fix[(:]", group = "Fixed" },
  { message = "^perf[(:]", group = "Performance" },
]
'''


def git(*args):
    return subprocess.check_output(["git", *args], cwd=ROOT, text=True).strip()


def read(path):
    return yaml.safe_load(path.read_text())


def write(path, data):
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(yaml.safe_dump(data, sort_keys=False, width=10000, allow_unicode=True))


def transform(value, replace):
    if isinstance(value, dict):
        return {k: transform(v, replace) for k, v in value.items() if k != "timeout-minutes"}
    if isinstance(value, list):
        return [transform(v, replace) for v in value]
    if isinstance(value, str):
        for old, new in replace.items():
            value = value.replace(old, new)
    return value


def call(name, uses, args=None, **extra):
    return {"name": name, "uses": uses, **({"with": args} if args else {}), **extra}


def checkout(ref="${{ github.sha }}"):
    return call("Checkout exact revision", CHECKOUT, {"ref": ref, "fetch-depth": 0, "persist-credentials": False})


def bundle(directory, inputs, steps, outputs=None):
    data = {"name": directory.name, "description": "Catalog " + directory.name + " job",
            "inputs": {k: {"description": k.replace("-", " "), "required": True} for k in inputs}}
    if outputs:
        data["outputs"] = {k: {"description": k, "value": "${{ steps." + v + " }}"} for k, v in outputs.items()}
    data["runs"] = {"using": "composite", "steps": steps}
    write(directory / "action.yml", data)
    doc = directory / "README.md"
    if not doc.exists():
        doc.write_text(f"# Catalog {directory.name}\n\nSee the [action contract](action.yml) for inputs and operations.\n")


def initialize(directory):
    for name, text in [("cliff.toml", TEMPLATE), ("CHANGELOG.md", "# Changelog\n\n## Unreleased\n")]:
        path = directory / name
        if not path.exists():
            path.write_text(text)


def owners():
    for image, owner in sorted(ci.discover(ROOT)[1].items()):
        rel = owner.removeprefix("steps/")
        yield image, owner, rel


def interfaces():
    """Keep historical implementation paths valid and expose every owner under steps/."""
    for image, owner, rel in owners():
        source, dest = ROOT / owner, ROOT / "steps" / rel
        dest.mkdir(parents=True, exist_ok=True)
        if source != dest:
            (dest / "action.yml").write_bytes((source / "action.yml").read_bytes())
        if not (dest / "README.md").exists():
            (dest / "README.md").write_text(f"# {image}\n\nPublic [interface](action.yml) for `{owner}`.\n")
        initialize(dest)
    for p in (ROOT / "composites").rglob("action.yml"):
        initialize(p.parent)


def verify_controls(revision):
    """Compare actual native publications, not only the syntactic digest pins."""
    tags = git("tag", "--points-at", revision).splitlines()
    if not any(ci.SEMVER.fullmatch(tag) for tag in tags):
        raise ValueError("activate interfaces only from the published controller release")
    git("merge-base", "--is-ancestor", revision, "origin/main")
    if not git("show", revision + ":workflow/get-image-matrix/action.yml").count("  products:"):
        raise ValueError("the tagged selector does not expose per-component plans")
    for image, owner, _ in owners():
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


def source(name):
    path = WF / (name + ".yml")
    if not path.exists():
        path = ROOT / "templates/catalog" / path.name
    return read(path)["jobs"]


def harnesses():
    """Preserve all literal candidate uses; those can only resolve in the catalog checkout."""
    image = source("image")
    build = image["build"]["steps"]
    test = image["test"]["steps"]
    assert build[1]["id"] == "archive" and test[4]["id"] == "receipt"
    base = ".build/${{ matrix.image }}/${{ matrix.arch }}/"
    compile_steps = deepcopy(build[1:3])
    compile_steps[0]["if"] = "matrix.rebuild"
    compile_steps[0]["with"]["output"] = base + "image.oci.tar"
    compile_steps[1]["with"].update(archive=base + "image.oci.tar", output=base + "build.json")
    # An untested archive never crosses a job boundary. The original qualification
    # and final integrity checks read the exact bytes produced in the same job.
    # Fixtures drop to the runner UID. Let them create .build before Buildah
    # creates it as root; .containerignore excludes it from the build context.
    assert test[1]["id"] == "fixtures"
    steps = test[1:2] + compile_steps + test[4:]
    native = transform(steps, {"matrix.": "fromJSON(inputs.row).",
                               "job.services.candidate-registry.ports['5000']": "inputs.port"})
    # Candidate actions retain the historical literal paths used by fixtures.
    for step in native:
        args = step.get("with", {})
        for field in ("containerfile", "directory"):
            if args.get(field, "").startswith(("check/", "oci/", "workflow/", "security/", "lint/")):
                args[field] = "steps/" + args[field]
        if args.get("destination") == ".candidate-actions/${{ fromJSON(inputs.row).directory }}":
            args["destination"] = ".candidate-actions/${{ fromJSON(inputs.row).candidate }}"
    bundle(ROOT / "workflow/catalog-native", ["row", "port", "mode"], native)
    promotion = transform(image["publish"]["steps"][1:], {
        "needs.check.outputs.has-build": "inputs.rebuild",
        "needs.check.outputs.mode": "inputs.mode",
        "needs.check.outputs.version": "inputs.version",
        "job.services.candidate-registry.ports['5000']": "inputs.port",
    })
    bundle(ROOT / "workflow/catalog-promote", ["image", "port", "rebuild", "version", "mode"], promotion)


def action(path, revision):
    return f"{REPO}/{path}@{revision}"


def pinned(steps, revision, replacements=None):
    result = transform(steps, replacements or {})
    for step in result:
        if step["uses"].startswith("./"):
            path = step["uses"][2:]
            if not path.startswith(("steps/", "workflow/catalog-")):
                path = "steps/" + path
            step["uses"] = action(path, revision)
        elif step["uses"].startswith(REPO + "/"):
            step["uses"] = step["uses"].split("@")[0] + "@" + revision
    return result


def portable(rev):
    qualification = read(ROOT / "composites/skills/qualify/action.yml")["runs"]["steps"]
    steps = pinned(qualification, rev, {"dir:${{ inputs.name }}": "dir:${{ inputs.directory }}"})
    steps[1] = call("Validate composite contract", action("steps/check/test-action-metadata", rev),
                    {"files": """${{ format('["{0}/action.yml"]', inputs.directory) }}"""})
    for step in steps:
        if any(f"/skills/{op}@" in step["uses"] for op in ("package", "test-package", "inventory")):
            step["env"] = {"COMPOSITE_PATH": "${{ inputs.directory }}"}
    bundle(ROOT / "composites/catalog/artifact", ["name", "source", "directory", "version"], steps)

    publish = read(ROOT / "composites/skills/publish/action.yml")["runs"]["steps"]
    steps = [checkout("${{ inputs.source }}")] + pinned(publish, rev, {
        "inputs.token": "github.token", "inputs.tag": "github.ref_name", "inputs.target": "github.sha",
        "application/vnd.tdesaules.agent-skill.v1": "application/vnd.tdesaules.github-action.composite.v1",
        "ghcr.io/${{ github.repository }}/${{ inputs.name }}:": "ghcr.io/${{ github.repository }}/${{ inputs.directory }}:",
        "${{ inputs.reused }}": "{}",
        "${{ inputs.versions }}": """${{ format('{{"{0}":"{1}"}}', inputs.name, inputs.version) }}""",
        "${{ inputs.sources }}": """${{ format('{{"{0}":"{1}"}}', inputs.name, inputs.source) }}""",
    })
    for step in steps:
        if step.get("id") in ("prior", "qualified"):
            step["env"] = {"COMPOSITE_PATH": "${{ inputs.directory }}"}
    verify = deepcopy(next(s for s in steps if s.get("id") == "prior"))
    verify.update(id="verified", name="Recheck immutable composite publication")
    verify["env"]["REQUIRE_PUBLICATION"] = "true"
    steps.extend([verify, call("Retain publication receipt", UPLOAD, {
        "name": "published-composite-${{ inputs.name }}", "path": "composite-publication.json",
        "overwrite": True, "if-no-files-found": "error"})])
    return steps


def composites(rev):
    root = ROOT / "composites/catalog"
    jobs = source("catalog")
    parent = jobs["check"]["steps"]
    check = deepcopy(parent)
    check[1]["with"]["common"] = "false"
    lint_files = deepcopy(check[1])
    lint_files.update(id="lint", name="Select all applicable checks on main and tags")
    lint_files["with"]["full"] = "${{ github.ref == 'refs/heads/main' || github.ref_type == 'tag' }}"
    check.insert(2, lint_files)
    for step in check:
        if step.get("id") in ("images", "plan"):
            step["env"] = {"EXPLICIT_COMPONENTS": "true"}
    check.extend([
        call("Check tracked sources", "./steps/check/source", {
            "before": "${{ github.ref != 'refs/heads/main' && github.ref_type == 'branch' && !startsWith(github.event.before, '0000000000000000000000000000000000000000') && github.event.before || '' }}"}),
        call("Validate scoped push", "./steps/check/commit-messages", {
            "before": "${{ github.event.before }}", "tag": "${{ github.ref_type == 'tag' && github.ref_name || '' }}"},
            env={"EXPLICIT_COMPONENTS": "true"}, **{"if": "github.event_name == 'push'"}),
        call("Run Go contracts", "./check/test-go", **{"if": "steps.lint.outputs.go-changed == 'true'"}),
        call("Run Python contracts", "./check/test-python", **{"if": "steps.lint.outputs.python-changed == 'true'"}),
    ])
    outputs = {"checks": "lint.outputs.checks", "products": "images.outputs.products",
               "publication": "images.outputs.publication", "version": "images.outputs.version",
               "registry": "images.outputs.test-registry-image", "changed": "plan.outputs.release-changed"}
    bundle(root / "check", ["mode"], pinned(check, rev), outputs)
    bundle(root / "lint", ["checks", "mode"], pinned(jobs["lint"]["steps"], rev,
           {"needs.check.outputs.checks": "inputs.checks"}))
    native = call("Qualify native archive", action("workflow/catalog-native", rev),
                  {n: "${{ inputs." + n + " }}" for n in ("row", "mode", "port")})
    native["if"] = "fromJSON(inputs.row).runtime-test"
    scan = pinned(source("image")["scan"]["steps"][1:], rev, {"matrix.": "fromJSON(inputs.row)."})
    for step in scan:
        step["if"] = "${{ !fromJSON(inputs.row).runtime-test && fromJSON(inputs.row).scan && (" + step.get("if", "true") + ") }}"
    bundle(root / "oci", ["row", "mode", "port"], [checkout(), native, *scan])
    bundle(root / "promote", ["image", "port", "rebuild", "version"], [checkout(), call("Promote verified native pair",
           action("workflow/catalog-promote", rev), {"mode": "prepare", **{
               n: "${{ inputs." + n + " }}" for n in ("image", "port", "rebuild", "version")}})])
    artifact = portable(rev)
    for step in artifact:
        condition = step.get("if", "${{ true }}").removeprefix("${{").removesuffix("}}").strip()
        step["if"] = "${{ inputs.kind == 'composite' && (" + condition + ") }}"
    signatures = []
    auth = {"registry-username": "${{ github.actor }}", "registry-password": "${{ github.token }}"}
    for role in ("index", "amd64", "arm64"):
        subject = {"image": "${{ steps.distribution.outputs." + role + " }}", **auth}
        guard = {"if": "inputs.kind == 'step' && steps.distribution.outcome == 'success'", "continue-on-error": True}
        signatures.append(call("Sign " + role, action("steps/oci/new-image-signature", rev), subject, **guard))
        signatures.append(call("Verify " + role, action("steps/oci/test-image-signature", rev), {
            **subject, "identity": "https://github.com/${{ github.repository }}/.github/workflows/development.yaml@${{ github.ref }}",
            "issuer": "https://token.actions.githubusercontent.com", "output": f"signatures/{role}.json"}, **guard))
    signatures.append(call("Retain verification results", UPLOAD, {
        "name": "signatures-${{ inputs.name }}", "path": "signatures", "overwrite": True, "if-no-files-found": "warn"},
        **{"if": "always() && inputs.kind == 'step'", "continue-on-error": True}))
    bundle(root / "publish", ["kind", "name", "source", "directory", "version"], [
        {**checkout(), "if": "inputs.kind == 'step'"},
        call("Verify and publish component version", action("steps/workflow/publish-catalog-images", rev),
             {"registry-username": "${{ github.actor }}", "registry-password": "${{ github.token }}"},
             id="distribution", env={"PUBLISH_STEP": "${{ inputs.name }}"}, **{"if": "inputs.kind == 'step'"}),
        *signatures, *artifact])
    final = jobs["release"]["steps"]
    verify = jobs["test"]["steps"]
    credentials = {"secrets.BOT_APP_PRIVATE_KEY": "inputs.private-key", "vars.BOT_APP_ID": "inputs.app-id"}
    prepare = [checkout()] + deepcopy(verify[3:6] + final[2:4])
    for step in prepare:
        step.pop("if", None)
    bundle(root / "release-prepare", ["app-id", "private-key"], pinned(prepare, rev, credentials))
    release = [checkout()] + deepcopy(verify[6:7] + verify[8:10] + final[5:])
    for step in release:
        step.pop("if", None)
    release[1]["env"]["EXPLICIT_COMPONENTS"] = "true"
    # The verifier wrote .build/verified here. Transfer it using the same
    # artifact boundary as the existing catalog tag job.
    upload, fetch = deepcopy(verify[7]), deepcopy(final[4])
    upload.pop("if", None)
    fetch.pop("if", None)
    release[2:2] = [upload, fetch]
    for pattern, path in [("published-composite-*", "published"), ("qualified-*", "qualified"),
                          ("security-*", "security")]:
        release.insert(-1, call("Download " + path, DOWNLOAD, {"pattern": pattern, "path": path},
                                 **{"continue-on-error": path == "security"}))
    bundle(root / "release", [], pinned(release, rev))
    maintenance = source("maintenance")["maintenance"]["steps"]
    maintenance[1]["env"] = {"EXPLICIT_COMPONENTS": "true"}
    tag = "${{ steps.policy.outputs.maintenance-tag }}"
    guard = {"if": "!cancelled() && steps.policy.outcome == 'success' && steps.policy.outputs.maintenance-tag != ''",
             "continue-on-error": True}
    maintenance.extend([
        {**checkout(tag), **guard, "id": "snapshot"},
        call("Verify published provenance", "./workflow/test-catalog-publication", {"tag": tag},
             **{"if": "!cancelled() && steps.snapshot.outcome == 'success'", "continue-on-error": True}),
        call("Verify published signatures", "./workflow/test-catalog-signatures",
             {"tag": tag, "repository": "${{ github.repository }}"},
             **{"if": "!cancelled() && steps.snapshot.outcome == 'success'", "continue-on-error": True}),
        call("Retain signature coverage", UPLOAD, {"name": "maintenance-signatures",
             "path": ".build/publication/verification-status.json", "include-hidden-files": True,
             "if-no-files-found": "warn", "overwrite": True}, **guard),
    ])
    bundle(root / "maintenance", ["app-id", "private-key"], pinned(maintenance, rev, credentials))
    for path in root.glob("*/action.yml"):
        initialize(path.parent)


def graph(rev, prepare=False):
    mode = "prepare" if prepare else MODE
    jobs = {}

    def job(key, contract, args, needs=(), **attrs):
        j = {"runs-on": "ubuntu-26.04", "timeout-minutes": 90, **attrs,
             "steps": [call(contract, action("composites/catalog/" + contract, rev), args)]}
        if needs:
            j["needs"] = list(needs)
        jobs[key] = j
        return j

    check = job("check", "check", {"mode": mode})
    check["steps"][0]["id"] = "plan"
    check["outputs"] = {key: "${{ steps.plan.outputs." + key + " }}"
                        for key in ("version", "registry", "products", "publication", "checks", "changed")}
    job("lint", "lint", {"checks": "${{ needs.check.outputs.checks }}", "mode": mode}, ["check"])
    registry = {"image": "${{ needs.check.outputs.registry }}", "ports": ["5000/tcp"]}
    port = "${{ job.services.candidate-registry.ports['5000'] }}"
    service_images = {"oci-publish-image", "oci-merge-image-index", "oci-new-image-signature",
                      "oci-test-image-signature", "workflow-new-registry-fixtures", "workflow-test-index-result"}
    for image, _, rel in owners():
        key = "step-" + rel.replace("/", "-")
        entry = "fromJSON(needs.check.outputs.products)['" + key + "']"
        j = job(key, "oci", {"mode": mode, "row": "${{ toJSON(matrix) }}", "port": port}, ["check", "lint"])
        j["name"] = key + " (${{ matrix.arch }})"
        j["if"] = "${{ " + entry + " != null }}"
        j["runs-on"] = "${{ matrix.arch == 'arm64' && 'ubuntu-26.04-arm' || 'ubuntu-26.04' }}"
        j["strategy"] = {"fail-fast": False, "matrix": "${{ " + entry + " }}"}
        j["services"] = {"candidate-registry": registry}
        if image in service_images:
            j["services"]["test-registry"] = {"image": registry["image"]}
        j["permissions"] = {"contents": "read", "actions": "read", "packages": "read"}
        if image in ("oci-publish-artifact", "oci-get-artifact"):
            j["permissions"]["packages"] = "write"
        j["env"] = {"VERSION": "${{ needs.check.outputs.version }}-${{ github.run_id }}"}
    if not prepare:
        for path in sorted((ROOT / "composites").rglob("action.yml")):
            rel = path.parent.relative_to(ROOT / "composites").as_posix()
            name = rel.replace("/", "-")
            key = "composite-" + name
            entry = "fromJSON(needs.check.outputs.products)['" + key + "']"
            args = {"directory": "composites/" + rel, "name": name,
                    "version": "${{ " + entry + ".version }}", "source": "${{ " + entry + ".source }}"}
            j = job(key, "artifact", args, ["check", "lint"])
            j["if"] = "${{ " + entry + " != null }}"
    # Tag checks and changed preparations always qualify their entire respective
    # product sets. A skipped product therefore blocks both write gates.
    gate = ("needs.check.outputs.changed == 'true' && github.ref == 'refs/heads/main'" if prepare else "github.ref_type == 'tag'")
    gate = "${{ !cancelled() && " + gate + " && !contains(needs.*.result, 'failure') && !contains(needs.*.result, 'skipped') && !contains(needs.*.result, 'cancelled') }}"
    args = ({"image": "${{ matrix.image }}", "port": port, "rebuild": "${{ matrix.rebuild }}",
             "version": "${{ needs.check.outputs.version }}"} if prepare else
            {n: "${{ matrix." + n + " || 'unused' }}" for n in ("kind","name","directory","source","version")})
    publish = job("publish", "promote" if prepare else "publish", args, list(jobs))
    publish["name"] = "publish (${{ matrix.kind }}-${{ matrix.name }})"
    publish["if"] = gate
    publish["strategy"] = {"matrix": "${{ fromJSON(needs.check.outputs.publication) }}",
                           "fail-fast": False, "max-parallel": 4}
    publish["permissions"] = {"contents": "read", "actions": "read", "packages": "write", "id-token": "write"}
    if prepare:
        publish["services"] = {"candidate-registry": registry}
    final = "release-prepare" if prepare else "release"
    last = job(final, final, bot() if prepare else {}, list(jobs))
    last["if"] = gate
    last["permissions"] = ({"contents": "read", "packages": "read", "actions": "read"} if prepare else
                           {"contents": "write", "packages": "read", "actions": "read", "id-token": "write"})
    name = "release" if prepare else "development"
    return {"name": name, "run-name": RUN_NAME,
            "on": {"workflow_dispatch": {}} if prepare else {"push": {"branches": ["**"], "tags": ["**"]}},
            "permissions": {"contents": "read", "packages": "read"},
            "concurrency": {"group": "${{ github.ref_type == 'tag' && 'catalog-tags' || format('catalog-" + name + "-{0}', github.ref) }}",
                            "cancel-in-progress": False if prepare else "${{ github.ref_type == 'branch' }}"},
            "jobs": jobs}


def bot():
    return {"app-id": "${{ vars.BOT_APP_ID }}", "private-key": "${{ secrets.BOT_APP_PRIVATE_KEY }}"}


def relocate():
    """Move tracked source once, keeping the original GitHub action addresses."""
    domains = ("oci", "check", "workflow", "security", "lint", "maintenance")
    moved = {rel for _, owner, rel in owners() if owner == rel}
    for rel in sorted(moved):
        source = ROOT / rel
        dest = ROOT / "steps" / rel
        if (source / "action.yml").read_bytes() != (dest / "action.yml").read_bytes():
            raise ValueError(f"{rel}: interface must match owner before relocation")
        for name in git("ls-files", "-z", "--", rel).split("\0"):
            if not name or name == rel + "/action.yml":
                continue
            src = ROOT / name
            dst = dest / src.relative_to(source)
            dst.parent.mkdir(parents=True, exist_ok=True)
            if dst.exists() and dst.name != "README.md":
                raise ValueError(f"refusing to overwrite {dst}")
            src.rename(dst)
    for path in ROOT.glob("steps/*/*/Containerfile"):
        # COPY destinations are internal to the builder and intentionally stable.
        lines = []
        for line in path.read_text().splitlines(keepends=True):
            if line.startswith(("COPY ", "ADD ")) and "--from=" not in line:
                words = line.rstrip().split()
                for i, word in enumerate(words[1:-1], 1):
                    if word.split("/")[0] in domains and "/".join(word.split("/")[:2]) in moved:
                        words[i] = "steps/" + word
                line = " ".join(words) + "\n"
            lines.append(line)
        path.write_text("".join(lines))
    # Tests in the moved selector now have one more directory level.
    test = ROOT / "steps/workflow/get-image-matrix/planner_activation_test.go"
    if "workflow/get-image-matrix" in moved:
        test.write_text(test.read_text().replace('"../../templates/', '"../../../templates/'))


def workflows(rev):
    for prepare in (False, True):
        data = graph(rev, prepare)
        write(WF / (data["name"] + ".yaml"), data)
    maintenance = {"name": "maintenance", "run-name": RUN_NAME,
                   "on": {"workflow_dispatch": {}, "schedule": [{"cron": "0 3 * * 1", "timezone": "Europe/Paris"}]},
                   "permissions": {"contents": "read", "packages": "read"},
                   "concurrency": {"group": "catalog-maintenance", "cancel-in-progress": False},
                   "jobs": {"maintenance": {"runs-on": "ubuntu-26.04", "timeout-minutes": 300,
                            "steps": [call("Maintain catalog", action("composites/catalog/maintenance", rev), bot())]}}}
    write(WF / "maintenance.yaml", maintenance)
    # The source graphs remain available for regeneration and fixture tests,
    # outside the Actions workflow discovery directory.
    folder = ROOT / "templates/catalog"
    folder.mkdir(exist_ok=True)
    for name in ("main", "release", "catalog", "image", "maintenance"):
        path = WF / (name + ".yml")
        if path.exists():
            path.rename(folder / path.name)
    relocate()


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("phase", choices=["interfaces", "composites", "workflows"])
    parser.add_argument("--revision", default="HEAD")
    args = parser.parse_args()
    rev = git("rev-parse", "--verify", args.revision + "^{commit}")
    if rev != git("rev-parse","HEAD") or git("status","--porcelain"):
        parser.error("start each phase at a clean committed revision")
    if args.phase == "interfaces":
        if not (ROOT / "workflow/catalog-native/action.yml").exists():
            parser.error("missing qualification harness")
        verify_controls(rev)
        interfaces()
    elif args.phase == "composites":
        for _, owner, rel in owners():
            path = ROOT / "steps" / rel
            if not (path / "cliff.toml").exists() or (path / "action.yml").read_bytes() != (ROOT / owner / "action.yml").read_bytes():
                parser.error(f"missing or stale public step: {rel}")
        composites(rev)
    else:
        if not (ROOT / "composites/catalog/oci/action.yml").exists():
            parser.error("commit the catalog composites before the workflows")
        workflows(rev)


if __name__ == "__main__":
    main()
