# Qualify Atomic installer media

Run on native AMD64 after both OS matrix rows succeed. Pass the same
`source` and `version` and grant `contents: read` and `actions: read`.
The isolated Lorax worker receives the tested archive, not registry credentials.
Download `artifact-id` beside the AMD64 OS files for bundle verification.
The installer inherits the embedded OS inventory; media qualification checks
the payload and its provenance, not a VM boot.
