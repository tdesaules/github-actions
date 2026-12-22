"""Exercise nested discovery and the published consumer step contract."""
from pathlib import Path
import sys
import unittest

sys.path.insert(0, str(Path(__file__).resolve().parents[2] / 'scripts'))
import ci

ROOT = Path(__file__).resolve().parents[2]


class StepCatalog(unittest.TestCase):
    def test_owner_and_published_steps(self):
        _, owners = ci.discover(ROOT)
        for path in (ROOT / 'steps').glob('*/*/action.yml'):
            directory = path.parent.relative_to(ROOT)
            with self.subTest(directory=directory):
                image, ref = ci.image_reference(path)
                recipe = path.with_name('Containerfile')
                if recipe.exists():
                    self.assertEqual(owners[image], str(directory))
                    self.assertFalse(path.with_name('Dockerfile').exists())
                    if not ref:
                        # A new owner may be qualified from the root recipe before release.
                        self.assertIn('  image: Containerfile\n', path.read_text())
                        continue
                else:
                    self.assertEqual(owners[image], str(directory.relative_to('steps')))
                self.assertRegex(ref, rf'^ghcr\.io/tdesaules/github-actions/{image}@sha256:[a-f0-9]{{64}}$')
