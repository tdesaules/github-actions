# Publish verified catalog release

Use as the sole step of a Linux job. See [the contract](action.yml) for inputs and outputs. The caller owns permissions, conditions, dependencies, matrices and timeout.

- Checkout exact revision
- Retrieve per-skill qualification receipts
- Verify all digests against catalog and receipts
- Download the shared qualification and available skill security reports
- Assemble release evidence and sign `SHA256SUMS` with job-scoped OIDC
- Create or update the GitHub Release and verify uploaded assets

Pin `skills/check`, `skills/qualify` and `skills/release` together. Pass the
publication matrix even for a single component. Grant `contents: write`,
`packages: read` and `id-token: write` to the tag release job. Missing tests
or mismatched assets block publication; signing and security scans are advisory.
