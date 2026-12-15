# Consumer job composites

A consumer job calls one composite, even for one Docker step. Keep its runner,
permissions, timeout, dependencies and conditions in the consumer workflow.
Each composite owns checkout and artifact transfer where needed. Nested `uses`
must name the remote action at the full step commit, not `./steps/...` (which
would resolve inside the caller). Do not combine independent operations into
one script. Step-level diagnostics appear inside the job's composite log.

| Composite | Contract |
| --- | --- |
| `skills/check` | Validate the explicit job graph, push or recovery and emit `components`, `sources`, `versions`, `lint`, `target`, `tag`, `reused`, `publish` and `matrix` |
| `lint` | Run only the named checks with selected literal paths |
| `skills/qualify` | Validate one original skill revision, upload `qualified-<name>` and separate advisory reports |
| `skills/publish` | Match the qualified receipt, verify existing bytes or publish via ORAS with package write and optional OIDC |
| `skills/release` | Verify receipts and registry digests before writing the global release |
| `skills/release-prepare` | Stage version metadata; mint a repository App token only for an atomic version commit and tag |
| `maintenance` | Independently run Renovate, link checks and advisory source scans on main |

Publish the step commit before the composite commit and both before updating
consumers. Preserve the commit history (no squash). Pin each nested step to
a revision whose `action.yml` references its verified multi-platform GHCR
digest. Check the metadata at that literal commit, not just at HEAD. Validate
the contracts and then repin consumers. Do not pass App keys into other composites.
