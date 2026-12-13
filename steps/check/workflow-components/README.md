# check-workflow-components

Match explicit skill jobs to the checkout inventory. See [inputs and outputs](action.yml). Runs from the consumer checkout; invalid input or missing required evidence fails the action.

Run `go test ./steps/check/workflow-components` at the catalog root. The source loader uses Dockerfile until the tested native images are pinned.
