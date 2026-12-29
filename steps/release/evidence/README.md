# Release evidence v1

Run on a tag checkout with full history, after functional qualification and
registry verification. `HEAD`, the tag and `GITHUB_SHA` must agree. Provide
either verified package maps (see `action.yml`), `repository-tests.json`,
`qualified/qualified-NAME/`
and `security/security-NAME/`, or `verified/catalog.json` from the catalog
verifier with `reports/evidence-IMAGE-ARCH/` for every native variant.
Only current qualifications count as tests. Reused subjects keep their
original source and digest. Missing or failed tests block publication.

For a single agentic product, provide `AGENTIC_REFERENCE` from the last
authenticated registry verification and `QUALIFIED_DIGEST` from the KVM
job. Download its payload and reports under `delivery/` and `security/`.

For `tdesaules-agentic/pi-team`, download the tag job's exact artifact ID
under `team-qualification/`. Both portable test suites must match the tagged
source in `repository-tests.json`. The portable subject digest identifies
the NUL-delimited `git ls-tree -rz --full-tree` manifest. The source archive
is GitHub's automatic tag download; its compressed checksum is separate.

For Atomic delivery, set `ATOMIC_PUBLICATION=true` and download the promotion
receipt as `.build/atomic-publication.json`. The index, native manifest digests,
installer digest and qualification receipts must match the current tag run.
Optional OS diagnostics belong under `security/amd64` and `security/arm64`.

The new `release-assets/` directory contains `release-evidence.json`,
`release-notes.md`, `SHA256SUMS`, `test-report.json`, `test-report.junit.xml`,
`security-report.json`, `provenance.intoto.jsonl` and available `sbom.tar.gz`,
`security-reports.tar.gz`, `test-reports.tar.gz`. Detailed bundles contain
only allowlisted files, never the entire job workspace. The in-toto statement
records qualification, not an independent build attestation. Missing security
outputs are not clean results. Sign checksums separately before publication.

Run `go test ./steps/release/evidence` from the catalog root.

The catalog tag consumes local digest-pinned actions. For upgrades, verify
the native indexes at the tagged revision via ORAS before pinning the
shared test, evidence, checksum signing and release publisher steps.
Commit and push the composites before referencing the new SHA in `skills`.
The consumer must pin `check`, `qualify` and `release` together, pass the
publication matrix and grant `id-token: write` to the release job.
