# Pi team source qualification

Run once on a GitHub-hosted Linux runner. The [action](action.yml) uses
the portable test runner's `tests/run.py` and `tests/integration` contract.
Pass the immutable report artifact ID to the tag release job. The source
is distributed by GitHub at the annotated tag. No registry or KVM access
is required. The offline Pi/Herdr runtime test remains a separate check.
