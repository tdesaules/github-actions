# git-push-release

Atomically publish a version commit and annotated tag. See [inputs and outputs](action.yml). Runs from the consumer checkout; invalid input or missing required evidence fails the action.

Run `go test ./steps/git/push-release` at the catalog root. The source loader uses Dockerfile until the tested native images are pinned.
