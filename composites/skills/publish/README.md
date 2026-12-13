# Publish one qualified archive

Use as the sole step of a Linux job. See [the contract](action.yml) for inputs and outputs. The caller owns permissions, conditions, dependencies, matrices and timeout.

- Retrieve the qualified artifact
- Verify qualified receipt and bytes
- Reject conflicting registry identities
- Verify existing publication
- Publish with ORAS and verify remote bytes
- Sign with Cosign
- Verify signature
