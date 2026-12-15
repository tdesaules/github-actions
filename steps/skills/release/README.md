# skills-release

Publish one GitHub Release from verified immutable references. See [inputs and outputs](action.yml). Runs from the consumer checkout; invalid input or missing required evidence fails the action.

Run `go test ./steps/skills/release` at the catalog root.

On verified tag pushes `RELEASE_ASSETS=true` requires `release-assets/`
from the evidence action. The publisher verifies local and remote hashes,
resumes missing uploads and rejects conflicting bytes.
