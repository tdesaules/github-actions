import json
from pathlib import Path
import re
import unittest


ROOT = Path(__file__).resolve().parents[2]


class RenovateTests(unittest.TestCase):
    def test_go_updates_keep_checksums_in_sync(self):
        config = json.loads((ROOT / "renovate.json").read_text())
        self.assertTrue(any("gomod" in rule.get("matchManagers", [])
                            and "gomodTidy" in rule.get("postUpdateOptions", [])
                            for rule in config["packageRules"]))
        version = re.search(r"go\.yaml\.in/yaml/v3 (\S+)", (ROOT / "go.mod").read_text())[1]
        sums = (ROOT / "go.sum").read_text()
        for suffix in ("", "/go.mod"):
            self.assertIn(f"go.yaml.in/yaml/v3 {version}{suffix} h1:", sums)

    def test_owner_scopes_and_rationale(self):
        config = json.loads((ROOT / "renovate.json").read_text())
        self.assertTrue(config["commitBody"].strip())
        self.assertEqual(config["semanticCommitScope"], "deps")
        scopes = {r["semanticCommitScope"]: r for r in config["packageRules"] if "semanticCommitScope" in r}
        for base in ("alpine", "golang", "ubuntu"):
            self.assertIn("docker.io/library/" + base, scopes["catalog"]["matchPackageNames"])
        package = scopes["step-maintenance-update-dependencies"]
        self.assertIn("steps/maintenance/update-dependencies/**", package["matchFileNames"])
        for owner, dependency in (("workflow/render-bluebuild", "ghcr.io/blue-build/cli"),
                                  ("workflow/start-test-registry", "github.com/distribution/distribution/v3"),
                                  ("lint/hadolint", "docker.io/hadolint/hadolint"),
                                  ("lint/shellcheck", "docker.io/koalaman/shellcheck")):
            rule = scopes["step-" + owner.replace("/", "-")]
            recipe = f"steps/{owner}/Containerfile"
            self.assertEqual(rule["matchFileNames"], [recipe])
            self.assertIn(dependency, rule["matchPackageNames"])
            self.assertIn(dependency, (ROOT / recipe).read_text())
        for rule in config["packageRules"]:
            if rule.get("matchCurrentValue") == "44":
                for path in rule["matchFileNames"]:
                    self.assertIn("quay.io/fedora/fedora:44", (ROOT / path).read_text())

    def test_tool_discovery_and_post_upgrade_filters(self):
        for name in ("renovate.json", "renovate-tool-sources.json"):
            config = json.loads((ROOT / name).read_text())
            patterns = config["customManagers"][0]["managerFilePatterns"]
            for path in ("steps/lint/actionlint/Containerfile", "steps/oci/new-sbom/Containerfile",
                         "shared/runtime/compile-cosign.sh"):
                self.assertTrue(any(re.search(p[1:-1], path) for p in patterns), path)
        filters = config["packageRules"][0]["postUpgradeTasks"]["fileFilters"]
        self.assertIn("steps/*/*/Containerfile", filters)
