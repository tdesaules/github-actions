# skills-tests

Run `tests/run.py` (portable validator and repository tests), then discover
`tests/integration` using Git and checksum-verified git-cliff. The check job
executes this once per relevant checkout, with no publication credentials.

Run `go test ./steps/skills/tests` at the catalog root. The source loader uses Dockerfile until the tested native images are pinned.
