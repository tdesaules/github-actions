# /// script
# requires-python = ">=3.11"
# dependencies = ["PyYAML==6.0.3", "git-cliff==2.14.2"]
# ///
"""Exercise the explicit graph with isolated Git refs, without publishing anything."""
import json
import os
from pathlib import Path
import shutil
import subprocess
import tempfile

import yaml

import catalog_topology as topology


def run(*args, **env):
    return subprocess.check_output(args, text=True, env={**os.environ, **env}).strip()


def commit(subject):
    run("git", "add", "-A")
    run("git", "commit", "-qm", subject, "-m", "Exercise catalog routing in a disposable history.")


def plan(files):
    path = Path(".build/outputs")
    path.write_text("")
    run("go", "run", "./steps/workflow/get-image-matrix", "--event", "push",
        "--ref", "refs/heads/main", "--files", json.dumps(files),
        EXPLICIT_COMPONENTS="true", GITHUB_OUTPUT=str(path))
    values = dict(line.split("=", 1) for line in path.read_text().splitlines())
    return json.loads(values["products"])


def release_plan():
    run("go", "run", "./steps/workflow/new-release-plan", EXPLICIT_COMPONENTS="true")
    return json.loads(Path(".build/publication/release-plan.json").read_text())


def exercise():
    root = topology.ROOT
    with tempfile.TemporaryDirectory() as temp:
        # A local fixture cannot activate the caller's repository or push to it.
        run("git", "clone", "-q", "--no-local", str(root), temp)
        os.chdir(temp)
        run("git", "remote", "remove", "origin")
        run("git", "config", "user.name", "Fixture")
        run("git", "config", "user.email", "fixture@example.org")
        run("uv", "run", "scripts/catalog_topology.py", "native")
        assert not run("git", "status", "--porcelain"), "stale native suite routing"
        workflows = Path(".github/workflows")
        assert {p.name for p in workflows.iterdir()} == {"development.yaml", "release.yaml", "maintenance.yaml"}
        graph = yaml.safe_load((workflows / "development.yaml").read_text())["jobs"]
        native = [k for k in graph if k.startswith("step-")]
        portable = [k for k in graph if k.startswith("composite-")]
        assert len(native) == len(list(Path("steps").glob("*/*/Containerfile")))
        assert len(portable) == len(list(Path("composites").rglob("action.yml")))
        assert all(len(job["steps"]) == 1 for job in graph.values())
        assert all("strategy" not in graph[k] for k in portable)
        # Render the pending control changes in memory, never execute a source
        # action through a public composite or commit the rehearsal pins.
        revision = run("git", "rev-parse", "HEAD")
        rendered = topology.controls(revision)
        lint = yaml.safe_load(rendered[root / "composites/catalog/lint/action.yml"])
        for key, step in topology.LINTERS.items():
            matches = [s for s in lint["runs"]["steps"] if s["uses"].endswith("/steps/" + step + "@" + revision)]
            assert len(matches) == 1 and f".{key}[0] != null" in matches[0]["if"]
        run("uv", "run", "--with", "PyYAML==6.0.3", "python", "scripts/validate-actions.py", ALLOW_SOURCE_ACTIONS="true")
        if shutil.which("task"):
            subprocess.run(["task", "test-repository"], check=True)
        Path(".build").mkdir(exist_ok=True)
        assert plan(["README.md"]) == {}
        first = release_plan()
        if first["changed"]:
            for directory, change in first["components"].items():
                if change["version"]:
                    path = Path(directory) / "CHANGELOG.md"
                    notes = f"\n## {change['version']} - 2026-01-01\n\n{change['notes']}\n"
                    path.write_text(path.read_text().replace("## Unreleased\n", "## Unreleased\n" + notes, 1))
            commit("chore(release): version " + first["version"])
            run("git", "tag", "-a", first["version"], "-m", "Fixture")
        before = run("git", "rev-parse", "HEAD")
        # Exercise the two activation phases against the disposable repository.
        topology.ROOT = Path.cwd()
        tag = "0.0.0-activation-fixture"
        run("git", "tag", "-a", tag, "-m", "Local activation fixture")
        planner = Path("composites/catalog/check/action.yml")
        with planner.open("a") as out:
            print("# staged planner", file=out)
        commit("ci(composite-catalog-check): stage the planner")
        assert topology.control_revision(tag) == before
        before = run("git", "rev-parse", "HEAD")
        files = ["steps/lint/lychee/main.go", "composites/maintenance/action.yml"]
        for path, suffix, title in zip(files, ["// fixture", "# fixture"],
                                      ["fix(step-lint-lychee): retry limited requests",
                                       "feat(composite-maintenance): expose the report"]):
            with open(path, "a") as out:
                print(suffix, file=out)
            commit(title)
        try:
            topology.control_revision(tag)
        except ValueError as exc:
            assert "only Agentic" in str(exc)
        else:
            raise AssertionError("accepted unpublished step changes")
        run("git", "tag", "-d", tag)
        run("go", "run", "./steps/check/commit-messages", EXPLICIT_COMPONENTS="true", BEFORE=before)
        products = plan(files)
        assert set(products) == {"step-lint-lychee", "composite-maintenance"}
        rows = products["step-lint-lychee"]["include"]
        assert {r["arch"] for r in rows} == {"amd64", "arm64"} and all(r["rebuild"] for r in rows)
        changes = release_plan()["components"]
        assert set(changes) == {"steps/lint/lychee", "composites/maintenance"}
        for name, minor in [("steps/lint/lychee", False), ("composites/maintenance", True)]:
            major, m, patch = map(int, changes[name]["previous"].split("."))
            expected = f"{major}.{m+1}.0" if minor else f"{major}.{m}.{patch+1}"
            assert changes[name]["version"] == expected
        print(f"{len(native)} native, {len(portable)} portable; mixed push: two native rows, one composite")


if __name__ == "__main__":
    exercise()
