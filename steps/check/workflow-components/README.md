# check-workflow-components

Match explicit skill jobs to the checkout inventory. See [inputs and outputs](action.yml). Runs from the consumer checkout; invalid input or missing required evidence fails the action.

Run `go test ./steps/check/workflow-components` at the catalog root.
For `AGENTIC_PRODUCT` validate the five explicit jobs, pins and delivery
gates. `PUSH_FILES` and `PUSH_FULL` come from the net diff action, including
deletions. Unknown product paths require a build.

`SOURCE_COMPONENT` selects `check`, `lint`, the named source job and `release`. Its
Markdown profiles select qualification, as do main and tags. The release
must depend on the exact source job and take its artifact ID.
Pass `PUSH_CHECKS` from the changed-files step. The `lint` output drops
empty lists and maps Ruff inputs to the generic Python linter.
