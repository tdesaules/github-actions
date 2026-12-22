# Catalog activation

The three entry workflows are maintained directly. `templates/catalog/` keeps
only the catalog, image and maintenance graphs still consumed by compatibility
checks and the qualification baseline. The former branch and release wrappers
and the one-time directory migration are retired. Do not regenerate the live
workflows from historical graphs.

## Activation order

1. Commit new step sources and explicit component jobs first. An unpublished
   owner may use its own `Containerfile` only during bootstrap. For hosted
   suites follow [native qualification](../workflow/catalog-native/README.md).
   Run `uv run scripts/test-catalog-topology.py` in a committed checkout.
2. After branch qualification, prepare a release. Verify the tag run and its
   published native pairs, then fast-forward to that clean release revision.
3. If also [activating Agentic](agentic-delivery.md), first commit its planner
   pin alone and render and commit its bundles as documented. Then run
   `uv run scripts/catalog_topology.py controls --release TAG` with the same
   published tag. The tag must be an ancestor with unchanged step sources.
   Otherwise run `uv run scripts/catalog_topology.py controls` directly on
   the clean release. It checks published
   indexes before updating catalog check, maintenance and lint. Review and
   commit each composite separately. The JSON, Ruff, Go and Renovate routes
   require the updated changed-file selector and published Go formatter.
4. From the committed composites run `uv run scripts/catalog_topology.py callers`.
   Review the limited pin changes in all three entrypoints, run Actionlint,
   metadata checks and `task test-repository`, then commit the workflow pins.
   Keep the intervening commits reachable. Verify the nested actions in hosted
   logs; a successful outer job does not prove a conditional step ran.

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
