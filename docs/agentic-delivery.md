# Agentic delivery

The two products run on GitHub-hosted Ubuntu AMD64. Their Docker actions
are catalog products, built on both native architectures. Only the dedicated
KVM launcher may run product smoke tests with rootless Podman. It has no
App credentials, socket mount or registry writes. The two pinned checkouts
break the bootstrap cycle: a runtime tests against a known guest source,
and a guest tests against a known runtime source.

## Updating the delivery graph

The four delivery bundles are published from catalog 1.19.0 onwards. Their
sources are the actions under `composites/agentic/`. The consumers own their
three workflow files. The example under `steps/check/workflow-components/testdata/`
is a regression fixture, not a workflow generator.

1. Qualify new Docker steps on both architectures and verify their published
   indexes. Update only the affected bundle pins, preserving prior commits.
2. After catalog qualification and publication, update the consumer workflow
   pins to the verified catalog commit. Keep `check`, `lint`, the product,
   `publish` and `release` explicit. Never grant the build package write access.
3. Verify both hosted branch boots and the main maintenance workflows. Confirm
   the repository-scoped App can operate in each repository before dispatching
   a release. For each product, verify the annotated tag, five successful jobs,
   anonymous GHCR pull and signed release checksums.

## Promotion

Branch artifacts are never release inputs. The tag job transfers an exact
artifact ID and retains the original build receipt alongside the successful
test receipt. Only the current run and attempt are accepted. Rerun all jobs
if a receipt expired. A conflicting package fails closed: never overwrite it.
The guest's scratch OCI image is only a transport. Its registry package
contains the tested `gondolin-linux-amd64.tar.zst` layer. The runtime keeps
the native OCI manifest. Both use the product version, not the catalog tag.
