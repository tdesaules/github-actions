# Catalog steps

`steps/<family>/<operation>` is the public Docker action interface. A metadata-only
path pins an existing image owned by the original directory. Existing consumers
keep using their original paths. Do not duplicate an owner or silently change its
contract. Update the alias explicitly when upgrading the underlying digest.

Each image owner has a fixed Go executable and a multistage `Containerfile`
built from the repository root. Releases 1.12.0 and 1.13.0 published the
nested steps for AMD64 and ARM64. Consumers use only `docker://` references
with verified manifest-list digests. The one-time control promotion helper
and duplicate Dockerfiles are retired.

For a new owner, follow the [source qualification contract](../docs/source-bootstrap.md).
Keep unpublished sources out of consumer composites. After native qualification
and publication, verify both platforms and the exact digest in GHCR, commit
the composite pins, then update the consumer workflows. Release tags reject
source metadata.

The Python tarfile codec is kept inside the package image to preserve previously
published bytes. The collection validator is bundled inside its validation image;
consumer CI scripts are not entrypoints. Git is scoped to the runner workspace.
The skills planner uses Git's actual full object IDs, not a fixed SHA-1 length.
