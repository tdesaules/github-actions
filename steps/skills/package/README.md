# skills-package

Package a single skill from its exact revision. See [inputs and outputs](action.yml). Runs from the consumer checkout; invalid input or missing required evidence fails the action.

Run `go test ./steps/skills/package` at the catalog root. The source loader uses Dockerfile until the tested native images are pinned.
