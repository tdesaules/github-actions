# skills-plan

On main and tags, `full-checks` selects all tracked sources, lint inputs and
shared tests. Branch component jobs still follow the net diff. A catalog-only
release changes just the root changelog in its preparation commit; trace each
unchanged package back to the annotated tag that introduced its version.

Resolve immutable sources and changed inputs. See [inputs and outputs](action.yml). Runs from the consumer checkout; invalid input or missing required evidence fails the action.

Run `go test ./steps/skills/plan` at the catalog root. The source loader uses Dockerfile until the tested native images are pinned.
