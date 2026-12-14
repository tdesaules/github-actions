# skills-validate

Validate skill metadata, release policy and documentation. See [inputs and outputs](action.yml). Runs from the consumer checkout; invalid input or missing required evidence fails the action.

Run `go test ./steps/skills/validate` at the catalog root. The source loader uses Dockerfile until the tested native images are pinned.

The image build runs the Python regression suite. For local checks use
`uv run steps/skills/validate/validate.py /path/to/skills` (all skills and
repository files). The Docker entrypoint passes `--name` explicitly: an empty
value checks the repository and a skill name checks that component.
