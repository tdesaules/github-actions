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
| `skills/prepare-release` | Stage version metadata; mint a repository App token only for an atomic version commit and tag |
| `maintenance` | Independently run Renovate, link checks and advisory source scans on main |

Publish the step commit before the composite commit and both before updating
consumers. Preserve the commit history (no squash). The initial consumer pin
uses source bootstrap for new actions. Once their native images are qualified,
update literal step references to the digest-bearing commit, validate the
contracts, and repin consumers. Do not roll back shared actions used by older
repositories. Do not pass App keys into other composites.
