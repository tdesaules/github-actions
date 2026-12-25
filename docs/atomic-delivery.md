# Atomic delivery rollout

The existing Atomic interfaces retain the evidence-in-Git protocol. The new
delivery graph prepares a changelog-only commit and builds from its annotated
tag. Do not mix protocols in one workflow.

## Catalog activation

1. Qualify the five new source owners and the updated release evidence image
   on both native architectures. Check the literal candidate routes in the
   hosted logs. The OS, ISO and maintenance composites use published step pins.
2. Use the normal artifact-first catalog release to publish the tested pairs.
   Verify the tag run and release, then start a clean activation branch at
   that release commit. Keep the referenced commits reachable.
3. Run `uv run scripts/catalog_topology.py atomic` locally. This checks the
   registry indexes before materializing the four pending bundles from
   `templates/atomic/` and adding their portable jobs and delivery dependencies.
   Review the diff, validate metadata, run Actionlint and `task test-repository`.
   After committing, run `uv run scripts/test-catalog-topology.py`.
4. Publish and verify the composite archives in a subsequent catalog release.
   Only then pin the consumer to that commit. The input templates are offline
   activation material, never callable actions. Retire them and the activation
   command once the four public composites are live.

## Consumer contract

Use `development.yaml` for branch and tag pushes. Use list-form `needs` in
the order below and the exact gates defined by `gate` in the
[planner](../steps/workflow/plan-atomic-delivery/main.go). The planner rejects
extra jobs, weakened conditions and missing edges. Export the check outputs
without renaming them. Keep `lychee-offline.toml` tracked with `offline = true`
and use a separate config for advisory external maintenance.

| Job | Needs | Inputs and permissions |
| --- | --- | --- |
| `check` | none | Full history, `contents: read` |
| `lint` | check | Shared `composites/lint`, `target` and `lint` |
| `os` | check, lint | `source` from `target`, `version`, native `arch`, `actions: read` |
| `iso` | check, lint, os | Same source and version, AMD64, `actions: read`; expose `artifact-id` |
| `publish` | check, lint, os, iso | `iso-id`, `signing-key`, `actions: read`, `packages: write`; expose `publication-id` |
| `release` | check, lint, os, iso, publish | `publication-id`, `packages: read`, `contents: write`, `id-token: write` for advisory signing |

Keep `contents: read` for checkout. Serialize tag runs without cancellation.
The source scopes are `os`, `iso`, `ci`, `actions`, `deps`, `docs` and `repo`;
the planner checks each non-merge commit against its own paths. An unavailable
nonzero push base fails the check. A new branch uses the merge base with main.
The installer always consumes the tested AMD64 OS. Every tag qualifies both
components, including the native ARM64 OS. A rerun may use successful earlier
attempts of that same run, never a branch-run receipt.

Use `release.yaml` only for `release-prepare` on a manual main dispatch. Supply
`vars.BOT_APP_ID` and `secrets.BOT_APP_PRIVATE_KEY`. The action requires an
existing stable release, a tracked changelog and a complete Git history.
Use `composites/atomic/maintenance` for scheduled and manual main checks.
It rescans the published OS on both architectures. Pass the external link
configuration separately from the required offline configuration.
Do not grant either qualification job package write access.
