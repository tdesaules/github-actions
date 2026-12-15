# Sign release checksums

Tag-only, after evidence assembly. Grant `id-token: write` in the release job.
Cosign 3.1.4 signs `release-assets/SHA256SUMS` with the job's Sigstore OIDC
identity. Only a completed bundle is renamed to `SHA256SUMS.sigstore.json`.
Run with `continue-on-error: true`; an absent bundle does not imply a signature.
Verify with `cosign verify-blob` using the expected workflow certificate
identity, GitHub OIDC issuer and downloaded bundle. Test with
`go test ./steps/release/sign-checksums`.
