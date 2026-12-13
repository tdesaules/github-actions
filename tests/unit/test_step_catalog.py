"""Exercise nested discovery and the two supported Docker build contexts."""
from pathlib import Path
import sys
import unittest

ROOT = Path(__file__).resolve().parents[2]
sys.path.insert(0, str(ROOT / 'scripts'))
import ci


class StepCatalog(unittest.TestCase):
    def test_owner_and_bootstrap_contexts(self):
        _, owners = ci.discover(ROOT)
        for path in (ROOT / 'steps').glob('*/*/action.yml'):
            directory = path.parent.relative_to(ROOT)
            with self.subTest(directory=directory):
                image, ref = ci.image_reference(path)
                recipe = path.with_name('Containerfile')
                if recipe.exists():
                    self.assertEqual(owners[image], str(directory))
                    expected = recipe.read_text().replace(f'COPY {directory}/', 'COPY ')
                    self.assertEqual(path.with_name('Dockerfile').read_text(), expected)
                    self.assertIn('image: docker://', ci.pinned_metadata(path, 'ghcr.io/test/' + image + '@sha256:' + 'b'*64))
                else:
                    self.assertEqual(owners[image], str(directory.relative_to('steps')))
                    self.assertIn('@sha256:', ref)
