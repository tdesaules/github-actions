# Catalog steps

`steps/<family>/<operation>` is the public Docker action interface. A metadata-only
path pins an existing image owned by the original directory. Existing consumers
keep using their original paths. Do not duplicate an owner or silently change its
contract. Update the alias explicitly when upgrading the underlying digest.

New owners have a fixed Go executable and a multistage Containerfile built from
the catalog root. Until native qualification and GHCR publication, `image: Dockerfile`
uses the equivalent recipe with COPY relative to the action directory, as required
by GitHub's source loader. `test_step_catalog` checks parity. Replace source
references only with real digests after testing both native platforms; then pin
composites to the new step commit. Do not publish a release with source metadata.

## One-time activation of nested image discovery

The previous published selector does not see `steps/*/*/Containerfile`. Do
not dispatch the catalog release with those old control pins. The transition
helper uses the [successful qualification run](https://github.com/tdesaules/github-actions/actions/runs/49146804836)
for the **control images only**. It checks out no code and creates no Git refs.
It requires Python 3.11+, Git, authenticated `gh` with Actions read access,
and a dedicated external cache directory. Verify first from the catalog root:

```bash
cache=/tmp/opencode/catalog-controls-49146804836
python3 scripts/bootstrap_step_controls.py "$cache"
```

The helper checks the exact run, attempt and revision, all artifact pages,
ZIP digests, native build and qualification receipts, platform and archive
hashes. It refuses to use the evidence after relevant control sources change.
For the one-time promotion, the operator supplies `GHCR_USERNAME` and
`GHCR_TOKEN` with package write access via the environment, using rootless
Podman and the existing pinned index action. The following **writes to GHCR**:

```bash
python3 scripts/bootstrap_step_controls.py "$cache" --publish
git apply --check "$cache/controls.patch"
git apply "$cache/controls.patch"
```

Review, commit and push that patch manually. It is generated only after
checking remote index and child digests; this bootstrap does not sign images.
Confirm the new selector on a branch run and then use the regular `release`
dispatch on `main` for both architectures of the new steps. Verify the step
metadata contains real GHCR digests at the resulting release commit. Repin
the `steps/` references in the composites to that commit, then the consumer
workflows to the composite commit. Retire this helper after activation.
If the run has expired, stop and requalify the controls instead of changing
the expected revision or accepting incomplete evidence.

The Python tarfile codec is kept inside the package image to preserve previously
published bytes. The collection validator is bundled inside its validation image;
consumer CI scripts are not entrypoints. Git is scoped to the runner workspace.
The skills planner uses Git's actual full object IDs, not a fixed SHA-1 length.
