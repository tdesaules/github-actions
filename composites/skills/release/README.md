# Publish verified catalog release

Use as the sole step of a Linux job. See [the contract](action.yml) for inputs and outputs. The caller owns permissions, conditions, dependencies, matrices and timeout.

- Checkout exact revision
- Retrieve per-skill qualification receipts
- Verify all digests against catalog and receipts
- Create or update GitHub Release
