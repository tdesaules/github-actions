# Prepare a catalog version

Use as the sole step of a Linux job. See [the contract](action.yml) for inputs and outputs. The caller owns permissions, conditions, dependencies, matrices and timeout.

- Checkout exact revision
- Calculate and stage versions and release notes
- Mint repository-scoped App token
- Commit and push annotated tag atomically
