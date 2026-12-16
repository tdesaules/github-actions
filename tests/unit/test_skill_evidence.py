from pathlib import Path
import unittest

ROOT = Path(__file__).resolve().parents[2]


class ConsumerEvidence(unittest.TestCase):
    def test_shared_results_are_bound_to_tag(self):
        text = (ROOT / "composites/skills/check/action.yml").read_text()
        self.assertIn("RECORD_RELEASE_TESTS: ${{ github.ref_type == 'tag' }}", text)
        self.assertIn("path: repository-tests.json", text)

    def test_release_order_and_pins(self):
        text = (ROOT / "composites/skills/release/action.yml").read_text()
        for step in ("release/evidence", "release/sign-checksums", "skills/release"):
            self.assertRegex(text, rf"/steps/{step}@[a-f0-9]{{40}}\n")
        self.assertIn("name: repository-tests", text)
        positions = [text.index(item) for item in ("id: inventory", "/release/evidence@",
                                                  "/release/sign-checksums@", "/skills/release@")]
        self.assertEqual(positions, sorted(positions))
        self.assertIn("RELEASE_ASSETS: 'true'", text)
        self.assertIn("qualified/qualified-{0}", text)
        self.assertIn("security/security-{0}", text)
