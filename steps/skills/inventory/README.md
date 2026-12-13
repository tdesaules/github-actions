# Skill archive inventory

Read `packages/receipt.json`, its qualified archive and `syft.spdx.json` from
Syft with source name/version and all file metadata enabled. Match every file
by SHA-256, add the Git revision, license and archive digest, retain package
findings and include pinned PEP 723 dependencies. Output `sbom.spdx.json` and
`scan`. A file-only inventory emits `summary.json` with `not_applicable` instead
of a clean Grype verdict. Unknown dependency ranges and missing evidence return
an advisory error, not a clean result. Test with `go test ./steps/skills/inventory`.
