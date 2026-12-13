# skills-prepare

Combine repository-scoped impact from the root `cliff.toml` with independent
skill bumps. Apply the largest impact once to the catalog. A repository-only
release stages just `CHANGELOG.md`; no releasable changes produce no tag.

Stage per-skill version changes and catalog release notes. See [inputs and outputs](action.yml). Runs from the consumer checkout; invalid input or missing required evidence fails the action.

Run `go test ./steps/skills/prepare` at the catalog root. The source loader uses Dockerfile until the tested native images are pinned.
