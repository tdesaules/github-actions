from pathlib import Path
import sys
import unittest

ROOT = Path(__file__).resolve().parents[2]
sys.path.insert(0, str(ROOT / "scripts"))
import activate_skill_evidence as activation  # noqa: E402


class ConsumerEvidence(unittest.TestCase):
    def test_shared_results_are_bound_to_tag(self):
        text = (ROOT / "composites/skills/check/action.yml").read_text()
        if "RECORD_RELEASE_TESTS" not in text:
            text = activation.render_check(text, "b" * 40)
        self.assertIn("RECORD_RELEASE_TESTS: ${{ github.ref_type == 'tag' }}", text)
        self.assertIn("path: repository-tests.json", text)

    def test_release_order_and_pins(self):
        text = (ROOT / "composites/skills/release/action.yml").read_text()
        if "steps/release/evidence@" not in text:
            sha = "a" * 40
            text = activation.render(text, sha)
            for step in ("release/evidence", "release/sign-checksums", "skills/release"):
                self.assertIn(f"/steps/{step}@{sha}", text)
        with self.assertRaises(ValueError):
            activation.render(text, "b" * 40)
        positions = [text.index(item) for item in ("id: inventory", "/release/evidence@",
                                                  "/release/sign-checksums@", "/skills/release@")]
        self.assertEqual(positions, sorted(positions))
        self.assertIn("RELEASE_ASSETS: 'true'", text)
        self.assertIn("qualified/qualified-{0}", text)
        self.assertIn("security/security-{0}", text)
