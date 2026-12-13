# check-commit-messages

Check component scopes in a push range. See [inputs and outputs](action.yml). Runs from the consumer checkout; invalid input or missing required evidence fails the action.

Run `go test ./steps/check/commit-messages` at the catalog root. The source loader uses Dockerfile until the tested native images are pinned.
