# Component pipeline rollout

The initial push qualifies the controllers with the existing graph. Do not
rename workflows or move image owners before a catalog release has published
the new selector, validators, packagers, publisher and finalizer. A SHA
containing new Go files can still point at an earlier Docker image.

## Activation order

1. Push the controller commits, wait for branch CI, then dispatch the existing
   `release` on main. Wait for the tag run and verify release assets.
2. Fast-forward to that release on a clean main checkout with full history.
   Run `uv run scripts/test-catalog-topology.py` to rehearse in an isolated
   repository. This test never pushes or publishes.
3. Run `uv run scripts/catalog_topology.py interfaces`. It verifies published
   indexes via ORAS and prepares the public step paths and version policies.
   Inspect and commit this unit with scope `catalog` and a reason body.
4. Run `uv run scripts/catalog_topology.py composites`. Review and commit the
   job contracts as a separate unit. They reference the interface commit.
5. Run `uv run scripts/catalog_topology.py workflows`. Commit the relocation
   and three entry workflows together. It preserves legacy `action.yml` paths,
   rewrites root build inputs, and moves the previous workflow sources to
   `templates/catalog/` outside workflow discovery. These files are input to
   the renderer and qualification dependency tests, not runnable entrypoints.
6. Run `task test-repository`, metadata checks and Actionlint. Push the three
   commits together without squashing. Check the actual branch plan before a
   manual release. Verify the signed assets, OCI references and maintenance
   separately on GitHub. Never promote local smoke-test artifacts.

## Execution

`development.yaml` handles branch and tag pushes. `check` validates scopes
against each non-merge commit and computes changed inputs from the whole push.
On main and tags source checks and `lint` are complete. Each `step-*` has its
own two-row native matrix; `composite-*` runs once. Only `publish` fans out
across products. Publication and release require all selected tag jobs.
`maintenance.yaml` is independent and runs Renovate, advisory link checks,
SBOM generation and rescans. Product identity is never a job matrix in CI.

`release.yaml` is manual on main and has no parameters. It prepares the
version plan, qualifies native archives, publishes the exact digest-addressed
indexes and then runs `release-prepare`. This catalog-specific ordering is
necessary to commit real digests. The single writer promotes both canonical
and compatibility metadata, writes component notes and atomically pushes
one commit and an annotated global tag. A no-op cannot write refs.

The tag uses published images and never rebuilds them. The digest on the
historical repository remains the executable identity. `steps/<family>/<name>`
receives an independent SemVer tag via a digest-preserving copy. Never replace
a different manifest. Each `composites/<path>` archive is produced from its
original version revision, tested against Git and distributed via ORAS as
`application/vnd.tdesaules.github-action.composite.v1`. Consumers still use
Git `uses:` references pinned by commit. Include full OCI references in the
release evidence; keep scans and signing advisory.

## Example

`fix(step-lint-lychee)` changing the Go checker and
`feat(composite-maintenance)` changing the composite select `check`, `lint`,
`step-lint-lychee` on AMD64 and ARM64, and `composite-maintenance` once.
No branch publication occurs. The next manual release increments the step
patch and composite minor independently. A pinned downstream action does
not acquire a different executable just because a new version exists.
