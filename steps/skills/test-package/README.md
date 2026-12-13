# skills-test-package

Verify the skill archive and qualification receipt. See [inputs and outputs](action.yml). Runs from the consumer checkout; invalid input or missing required evidence fails the action.

Run `go test ./steps/skills/test-package` at the catalog root. The source loader uses Dockerfile until the tested native images are pinned.
