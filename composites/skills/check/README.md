# Plan and check a skill collection

Use as the sole step of a Linux job. See [the contract](action.yml) for inputs and outputs. The caller owns permissions, conditions, dependencies, matrices and timeout.

- Checkout exact revision
- Verify explicit component jobs
- Resolve event and affected sources
- Checkout the recovery revision for legacy callers
- Validate scoped subjects and explanatory bodies (the push range or the annotated tag)
- Validate tracked sources
- Check repository links and release configuration
- Run the applicable validator, repository and integration suites once
- On tags, transfer `repository-tests.json` as the required `repository-tests` artifact
- Select components and verify OCI identities
