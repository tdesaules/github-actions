import json
from pathlib import Path
import sys
import tempfile
import unittest
from unittest.mock import patch

sys.path.insert(0, str(Path(__file__).resolve().parents[2] / "scripts"))
import bootstrap_step_controls as bootstrap


class ControlBootstrap(unittest.TestCase):
    def test_require_exact_attempt(self):
        run = dict(
            head_sha=bootstrap.SHA,
            event="push",
            head_branch="main",
            path=".github/workflows/main.yml",
            status="completed",
            conclusion="success",
            run_attempt=1,
        )
        with patch.object(bootstrap, "api", return_value=run):
            bootstrap.verify_run()
            run["run_attempt"] = 2
            with self.assertRaises(ValueError):
                bootstrap.verify_run()

    def test_reject_mixed_build_receipts(self):
        with tempfile.TemporaryDirectory() as work:
            root = Path(work)
            rows = []
            for arch in ("amd64", "arm64"):
                folder = root / ("tool-" + arch)
                folder.mkdir()
                row = dict(
                    image="tool",
                    arch=arch,
                    revision=bootstrap.SHA,
                    version=f"0.0.0-sha-{bootstrap.SHA[:12]}-{bootstrap.RUN}",
                    archive_sha256="example",
                    tested=True,
                    digest=arch,
                )
                rows.append(row)
                (folder / "metadata.json").write_text(json.dumps(row))
                (folder / "build.json").write_text(json.dumps(dict(row, tested=False)))
            with (
                patch.object(bootstrap, "aggregate", return_value=rows),
                patch.object(
                    bootstrap,
                    "inspect_archive",
                    side_effect=lambda p: {"digest": p.parent.name.split("-")[1]},
                ),
            ):
                self.assertEqual(
                    bootstrap.verify_pair(root, "tool"),
                    {"amd64": "amd64", "arm64": "arm64"},
                )
                (folder / "build.json").write_text(
                    json.dumps(dict(row, tested=False, revision="other"))
                )
                with self.assertRaises(ValueError):
                    bootstrap.verify_pair(root, "tool")
