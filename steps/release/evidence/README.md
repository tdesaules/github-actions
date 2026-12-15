# Release evidence v1

Run on a tag checkout with full history, after functional qualification and
registry verification. `HEAD`, the tag and `GITHUB_SHA` must agree. Provide
either verified package maps (see `action.yml`), `repository-tests.json`,
`qualified/qualified-NAME/`
and `security/security-NAME/`, or `verified/catalog.json` from the catalog
verifier with `reports/evidence-IMAGE-ARCH/` for every native variant.
Only current qualifications count as tests. Reused subjects keep their
original source and digest. Missing or failed tests block publication.

The new `release-assets/` directory contains `release-evidence.json`,
`release-notes.md`, `SHA256SUMS`, `test-report.json`, `test-report.junit.xml`,
`security-report.json`, `provenance.intoto.jsonl` and available `sbom.tar.gz`,
`security-reports.tar.gz`, `test-reports.tar.gz`. Detailed bundles contain
only allowlisted files, never the entire job workspace. The in-toto statement
records qualification, not an independent build attestation. Missing security
outputs are not clean results. Sign checksums separately before publication.

Run `go test ./steps/release/evidence` from the catalog root.

The catalog tag consumes local digest-pinned actions. After its GitHub Release
succeeds, run `python3 scripts/activate_skill_evidence.py X.Y.Z` from a clean
catalog checkout with the published tag fetched. It verifies the native
indexes via ORAS and prepares the two consumer composites for review.
Commit and push those changes before referencing the new SHA in `skills`.
The consumer must pin `check`, `qualify` and `release` together, pass the
publication matrix and grant `id-token: write` to the release job.
