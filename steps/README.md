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

The Python tarfile codec is kept inside the package image to preserve previously
published bytes. The collection validator is bundled inside its validation image;
consumer CI scripts are not entrypoints. Git is scoped to the runner workspace.
The skills planner uses Git's actual full object IDs, not a fixed SHA-1 length.
