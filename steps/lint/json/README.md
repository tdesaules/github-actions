# lint-json

Check selected JSON files. See [inputs and outputs](action.yml). Runs from the consumer checkout; invalid input or missing required evidence fails the action.

Run `go test ./steps/lint/json` at the catalog root. The source loader uses Dockerfile until the tested native images are pinned.
