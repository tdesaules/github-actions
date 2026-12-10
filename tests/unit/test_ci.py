import hashlib
import importlib.util
import json
from pathlib import Path
import tempfile
import unittest
import sys
import subprocess
from unittest.mock import patch

sys.path.insert(0, str(Path(__file__).resolve().parents[2] / "scripts"))
from testing import fixture_archive

SPEC = importlib.util.spec_from_file_location("ci", Path(__file__).resolve().parents[2] / "scripts/ci.py")
ci = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(ci)


class SelectionTests(unittest.TestCase):
    def test_unreleased_sources_rebuild_only_current_selection(self):
        with tempfile.TemporaryDirectory() as temporary:
            root = Path(temporary)

            def git(*args):
                return subprocess.check_output(['git', *args], cwd=root, stderr=subprocess.DEVNULL, text=True).strip()

            def write(path, text):
                target = root / path
                target.parent.mkdir(parents=True, exist_ok=True)
                target.write_text(text)

            def commit():
                git('add', '.')
                git('commit', '-m', 'fixture')
                return git('rev-parse', 'HEAD')

            git('init', '-b', 'main')
            git('config', 'user.name', 'Fixture')
            git('config', 'user.email', 'fixture@example.invalid')
            git('config', 'commit.gpgsign', 'false')
            git('config', 'tag.gpgsign', 'false')
            for name in ('a', 'b'):
                write(f'lint/{name}/action.yml', f'runs:\n  image: docker://example/lint-{name}@sha256:' + 'a' * 64 + '\n')
                write(f'lint/{name}/Containerfile', f'FROM scratch AS final\nCOPY shared/{name}/ /src/\nCOPY lint/{name}/main.go /action/main.go\n')
                write(f'lint/{name}/main.go', 'package main\n')
                write(f'shared/{name}/runtime.go', 'released\n')
            commit()
            git('tag', '1.9.0')
            write('shared/b/runtime.go', 'included in latest release\n')
            commit()
            git('tag', '-a', '1.10.0', '-m', 'published')
            write('shared/a/runtime.go', 'earlier unreleased change; previous run failed\n')
            commit()
            write('.github/workflows/main.yml', 'jobs:\n  test:\n    steps: []\n')
            head = commit()
            git('tag', '2.0.0-rc.1')
            unmerged = git('commit-tree', 'HEAD^{tree}', '-m', 'unrelated release')
            git('tag', '9.0.0', unmerged)
            paths, conservative = ci.unreleased_changes(head, root)
            self.assertFalse(conservative)
            self.assertNotIn('shared/b/runtime.go', paths)
            for current, expected in [
                ('.github/workflows/main.yml', {'lint-a': True, 'lint-b': False}),
                ('lint/a/action.yml', {'lint-a': True}),
                ('lint/b/action.yml', {'lint-b': False}),
                ('lint/a/README.md', {}),
            ]:
                jobs = ci.select([current], root=root, unreleased=paths, rebuild_selected=conservative)['include']
                self.assertEqual(len(jobs), 2 * len(expected))
                self.assertEqual({j['image']: j['rebuild'] for j in jobs}, expected)
            jobs = ci.select(['lint/b/action.yml'], root=root, unreleased=['lint/b/action.yml', 'lint/b/README.md'])['include']
            self.assertTrue(all(not j['rebuild'] for j in jobs))
            git('tag', '-d', '1.9.0', '1.10.0', '2.0.0-rc.1', '9.0.0')
            paths, conservative = ci.unreleased_changes(head, root)
            self.assertTrue(conservative)
            jobs = ci.select(['lint/b/action.yml'], root=root, unreleased=paths, rebuild_selected=conservative)['include']
            self.assertEqual(len(jobs), 2)
            self.assertTrue(all(j['rebuild'] for j in jobs))
            (root / '.git/shallow').write_text(head + '\n')
            with self.assertRaisesRegex(ValueError, 'complete Git history'):
                ci.unreleased_changes(head, root)

    def test_full_qualification_mode_is_read_only_and_main_bound(self):
        self.assertEqual(ci.mode('workflow_dispatch', 'refs/heads/main', qualification=True), 'qualification')
        for event, ref in [('push', 'refs/heads/main'), ('workflow_dispatch', 'refs/heads/feature'),
                           ('workflow_dispatch', 'refs/tags/1.0.0')]:
            with self.assertRaises(ValueError):
                ci.mode(event, ref, qualification=True)

    def test_real_git_rename_and_deletion_with_spaces(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)

            def git(*args):
                return subprocess.check_output(["git", *args], cwd=root, stderr=subprocess.DEVNULL).decode().strip()

            git("init", "-b", "main")
            git("config", "user.email", "test@example.invalid")
            git("config", "user.name", "Fixture")
            (root / "old name").write_text("same content\n")
            (root / "deleted").write_text("removed\n")
            git("add", ".")
            git("commit", "-m", "feat: initial fixture")
            before = git("rev-parse", "HEAD")
            (root / "old name").rename(root / "new name")
            (root / "deleted").unlink()
            git("add", "-A")
            git("commit", "-m", "fix: rename and remove")
            after = git("rev-parse", "HEAD")
            with patch.object(ci, "ROOT", root):
                self.assertEqual(set(ci.changed_paths(before, after)), {"old name", "new name", "deleted"})

    def test_documentation_only_has_empty_matrix(self):
        self.assertEqual(ci.select(["README.md", "docs/bootstrap.md", "lint/actionlint/README.md"]), {"include": []})

    def test_shared_change_selects_both_architectures(self):
        jobs = ci.select(["shared/runtime/main.go"])["include"]
        owners = ci.discover()[1]
        expected = {name for name, directory in owners.items() if ci.build_dependency(ci.ROOT, directory, 'shared/runtime/main.go')}
        # Source-bootstrap actions selected for qualification cannot reuse a
        # published image yet, even if their own binary does not import runtime.
        selected = {j['image'] for j in jobs}
        expected.update(name for name, directory in owners.items()
                        if name in selected and not ci.image_reference(ci.ROOT / directory / 'action.yml')[1])
        self.assertEqual({j['image'] for j in jobs if j['rebuild']}, expected)
        self.assertTrue(expected <= {j['image'] for j in jobs})
        self.assertEqual({j["arch"] for j in jobs}, {"amd64", "arm64"})

    def test_owned_source_bootstrap_requires_rebuild_and_matching_title(self):
        with tempfile.TemporaryDirectory() as temporary:
            root = Path(temporary)
            directory = root / 'lint/rust-gtk'
            directory.mkdir(parents=True)
            (directory / 'action.yml').write_text('runs:\n  using: docker\n  image: Containerfile\n')
            recipe = directory / 'Containerfile'
            recipe.write_text('FROM scratch AS final\nLABEL org.opencontainers.image.title="lint-rust-gtk"\nCOPY shared/rustgtk/ /src/\n')
            for paths in (['lint/rust-gtk/action.yml'], ['shared/rustgtk/deleted.go']):
                jobs = ci.select(paths, root=root)['include']
                self.assertEqual(len(jobs), 2)
                self.assertTrue(all(j['rebuild'] for j in jobs))
            self.assertEqual(ci.select(['shared/unrelated/file.go'], root=root), {'include': []})
            reference = 'ghcr.io/fixture/github-actions/lint-rust-gtk@sha256:' + 'a' * 64
            pinned = ci.pinned_metadata(directory / 'action.yml', reference)
            self.assertIn('  image: docker://' + reference + '\n', pinned)
            self.assertNotIn('image: Containerfile', pinned)
            with self.assertRaises(ValueError):
                ci.pinned_metadata(directory / 'action.yml', 'ghcr.io/fixture/image:unpublished')
            recipe.write_text('FROM scratch AS final\n# org.opencontainers.image.title="lint-rust-gtk"\n')
            with self.assertRaises(ValueError):
                ci.discover(root)

    def test_action_change_does_not_rebuild(self):
        jobs = ci.select(["security/new-sbom/action.yml"])["include"]
        self.assertEqual({j['image'] for j in jobs}, {'oci-new-sbom', 'oci-test-vulnerabilities', 'workflow-test-reviewed-vulnerabilities'})
        self.assertEqual(len(jobs), 6)
        self.assertTrue(all(not j["rebuild"] for j in jobs))

    def test_unpublished_selection_cannot_reuse_a_registry_image(self):
        with tempfile.TemporaryDirectory() as temporary:
            root = Path(temporary)
            directory = root / 'check/test-fixture'
            directory.mkdir(parents=True)
            (directory / 'action.yml').write_text('runs:\n  image: docker://example.invalid/check-test-fixture:unpublished\n')
            discovered = ({'check/test-fixture': 'check-test-fixture'}, {'check-test-fixture': 'check/test-fixture'})
            with patch.object(ci, 'discover', return_value=discovered):
                jobs = ci.select(['.github/workflows/main.yml'], root=root)['include']
            self.assertEqual(len(jobs), 2)
            self.assertTrue(all(job['rebuild'] for job in jobs))

    def test_removed_component_not_scheduled(self):
        self.assertEqual(ci.select(["oci/deleted/Containerfile"]), {"include": []})

    def test_rename_selects_both_sides(self):
        jobs = ci.select(["security/new-sbom/Containerfile", "oci/publish-image/Containerfile"])["include"]
        self.assertEqual({j["image"] for j in jobs if j['rebuild']}, {"oci-new-sbom", "oci-publish-image"})
        self.assertEqual({j["image"] for j in jobs}, {"oci-new-sbom", "oci-publish-image", "oci-test-vulnerabilities", "workflow-test-reviewed-vulnerabilities"})

    def test_first_release_full_selection(self):
        self.assertEqual(len(ci.select([], full=True)["include"]), 2*len(ci.discover()[1]))

    def test_action_main_rebuilds_only_its_image(self):
        jobs = ci.select(['oci/export-image/main.go'])['include']
        self.assertEqual({j['image'] for j in jobs}, {'oci-export-image'})
        self.assertTrue(all(j['rebuild'] for j in jobs))

    def test_action_javascript_adapter_rebuilds_only_its_image(self):
        jobs = ci.select(['lint/markdownlint/check.mjs'])['include']
        self.assertEqual({j['image'] for j in jobs}, {'check-test-markdown'})
        self.assertTrue(all(j['rebuild'] for j in jobs))

    def test_check_is_an_independent_image(self):
        jobs = ci.select(['lint/yaml/main.go'])['include']
        self.assertEqual({j['image'] for j in jobs}, {'check-test-yaml'})
        self.assertEqual({j['arch'] for j in jobs}, {'amd64', 'arm64'})
        self.assertTrue(all(j['rebuild'] for j in jobs))


class ModesTests(unittest.TestCase):
    def test_modes(self):
        self.assertEqual(ci.mode("push", "refs/heads/feature"), "development")
        self.assertEqual(ci.mode("workflow_dispatch", "refs/heads/main"), "prepare")
        self.assertEqual(ci.mode("push", "refs/tags/1.2.3"), "release")
        self.assertEqual(ci.mode("schedule", "refs/heads/main"), "maintenance")

    def test_reject_invalid_versions_and_ref(self):
        for tag in ("v1.2.3", "01.2.3", "1.2", "1.2.3-01", "1.2.3-", "1.2.3+", "1.2.3\n"):
            with self.subTest(tag=tag), self.assertRaises(ValueError):
                ci.mode("push", "refs/tags/"+tag)
        with self.assertRaises(ValueError):
            ci.mode("workflow_dispatch", "refs/heads/feature")

    def test_bootstrap_and_prerelease_semver(self):
        for tag in ("0.0.0-bootstrap", "1.2.3-rc.1", "1.2.3+build.123"):
            self.assertTrue(ci.SEMVER.fullmatch(tag))


class AggregationTests(unittest.TestCase):
    def test_missing_architecture_duplicate_and_corruption(self):
        with tempfile.TemporaryDirectory() as tmp:
            paths = []
            for arch in ("amd64", "arm64"):
                directory = Path(tmp) / arch
                directory.mkdir()
                fixture_archive(directory / "image.oci.tar", arch)
                checksum = hashlib.sha256((directory / "image.oci.tar").read_bytes()).hexdigest()
                path = directory / "metadata.json"
                path.write_text(json.dumps({"image": "syft", "arch": arch, "tested": True,
                                           "archive_sha256": checksum}))
                paths.append(path)
            with self.assertRaises(ValueError):
                ci.aggregate(paths[:1])
            self.assertEqual([i["arch"] for i in ci.aggregate(paths[::-1])], ["amd64", "arm64"])
            with self.assertRaises(ValueError):
                ci.aggregate(paths + paths)
            swapped = json.loads(paths[0].read_text())
            swapped["arch"] = "arm64"
            paths[0].write_text(json.dumps(swapped))
            with self.assertRaises(ValueError):
                ci.aggregate(paths)
            (paths[0].parent / "image.oci.tar").write_bytes(b"modified")
            with self.assertRaises(ValueError):
                ci.aggregate(paths)


if __name__ == "__main__":
    unittest.main()
