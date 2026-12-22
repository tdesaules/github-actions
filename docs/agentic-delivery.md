# Agentic delivery

The two products run on GitHub-hosted Ubuntu AMD64. Their Docker actions
are catalog products, built on both native architectures. Only the dedicated
KVM launcher may run product smoke tests with rootless Podman. It has no
App credentials, socket mount or registry writes. The two pinned checkouts
break the bootstrap cycle: a runtime tests against a known guest source,
and a guest tests against a known runtime source.

## Activation order

1. Merge the step changes with their commit IDs intact. Qualify the catalog
   on main and run its manual release. Check both native jobs and the tag
   publication. The current planner rejects the KVM exception by design
   until upgraded. Do not tag either product at this stage.
2. From a clean checkout of the released catalog tag, run
   `python3 .github/scripts/activate-agentic.py --release TAG` with the actual
   tag. The script verifies published Docker indexes via containerized ORAS.
   It refuses to generate the delivery jobs against the old executables.
   Commit only `composites/catalog/check/action.yml` with scope
   `composite-catalog-check`. Run the same script with `--bundles`.
   Commit the agentic bundles with their component scopes
   and register the two new jobs with `ci(catalog)`. Run `task test-repository`
   and `task test-action-metadata`. Push those commits without squashing.
3. After the catalog main run succeeds, from that clean main revision run
   `python3 .github/scripts/activate-agentic.py --consumer PATH` separately
   for each clean agentic repository. Review and commit each rendered graph.
   The offline renderer never pushes, tags, or dispatches anything. Use
   `--preview NEW_DIRECTORY` for a disposable syntax and contract rehearsal
   only. Retire the staging templates once both consumers use the published
   check, publish and release bundles.
4. Verify the branch KVM job and manually exercise maintenance with the
   dedicated App. Only then dispatch release on main. A versioned tag must
   pass all five jobs. Verify the package is public with an anonymous pull
   and compare the release attachments to `SHA256SUMS`.

## Promotion

Branch artifacts are never release inputs. The tag job transfers an exact
artifact ID and retains the original build receipt alongside the successful
test receipt. Only the current run and attempt are accepted. Rerun all jobs
if a receipt expired. A conflicting package fails closed: never overwrite it.
The guest's scratch OCI image is only a transport. Its registry package
contains the tested `gondolin-linux-amd64.tar.zst` layer. The runtime keeps
the native OCI manifest. Both use the product version, not the catalog tag.
