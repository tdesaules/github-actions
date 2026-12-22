# check-workflow-components

Match explicit skill jobs to the checkout inventory. See [inputs and outputs](action.yml). Runs from the consumer checkout; invalid input or missing required evidence fails the action.

Run `go test ./steps/check/workflow-components` at the catalog root.
For `AGENTIC_PRODUCT` validate the five explicit jobs, pins and delivery
gates. `PUSH_FILES` and `PUSH_FULL` come from the net diff action, including
deletions. Unknown product paths require a build.
