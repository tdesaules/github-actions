# Native coverage and security review — 1.17.0

Baseline: [published evidence](https://github.com/tdesaules/github-actions/releases/tag/1.17.0)
and [tag qualification](https://github.com/tdesaules/github-actions/actions/runs/51027169108).
This is an inventory of that immutable release, not a rescan of later builds.

## Hosted coverage

Of 129 native owners, 109 had dedicated runner suites. The remaining 20
all had native version checks; 19 had Go tests. A version check cannot
demonstrate that GitHub inputs, outputs or workspace mounts work.

| Owners without a dedicated candidate suite | Coverage and next test boundary |
| --- | --- |
| `lint/json`, `lint/python` | Local tests reject escaping paths. Added real file and rejection cases to the native routes alongside the new Go formatter. |
| `check/commit-messages`, `check/source`, `check/workflow-components` | Git histories, text hygiene and missing jobs have unit coverage. Use disposable checkouts for rewritten branches and invalid consumer graphs. |
| `git/prepare-agentic`, `git/push-release` | Preparation and ref checks exist. Test pushes against a disposable bare remote, never the live release remote. |
| `skills/inventory`, `skills/plan`, `skills/prepare`, `skills/release` | Inventory, selection, version impact and latest-release cases exist. Use synthetic tags and mock APIs for writes. |
| `skills/package`, `skills/test-package`, `skills/tests`, `skills/validate` | Names, codec, corruption and invalid inputs have tests. The tests launcher currently fails on missing scripts in its negative fixture; add a valid consumer tree to establish positive execution. |
| `oci/inspect-artifact`, `release/evidence`, `release/sign-checksums` | Manifest identity, tampering, receipts and refusal outside tag context have tests. Keep signing credentials out of branch fixtures. |
| `maintenance/check-links` | Tests distinguish findings from scanner failure. Keep external HTTP checks in maintenance. |
| `workflow/start-test-registry` | Used as a service rather than a terminating action. Added a TLS identity test; future service qualification must probe the candidate, not just the published service. |

## Grype triage

`security-report.json` records 258 native subjects: 70 clean and 188 with
findings. Of these, 52 have critical and 178 high findings (overlap possible).
The 20 portable archives report not applicable. Grouping the raw
`security-reports.tar.gz` Grype matches by advisory ID gives four critical
and 78 high IDs. These are package matches, not proof of exploitability.

| Critical advisory | Installed → reported fix | Native variants | Priority action |
| --- | --- | ---: | --- |
| CVE-2026-4738 | zlib 1.3.2-r1 → 1.4-r0 | 26 | Verify Alpine branch availability and rebuild the Git/Python runtimes with the fixed library. |
| GO-2026-6888 | andybalholm/brotli 1.2.0 → 1.2.7 | 12 | Update Syft/Grype and their module pins together; test untrusted compressed inventories. |
| GO-2026-6612 | Go stdlib 1.25.10 → 1.26.9 | 8 | Rebuild the release, signing and registry tools with a supported patched compiler. |
| GHSA-ghv9-86vm-4v8m | cross-spawn 7.0.6 → 7.1.0 | 8 | Trace bundled npm dependencies in Renovate and Rust/GTK, refresh lockfiles and test subprocess handling. |

For high severity, prioritize Go 1.27.4 → 1.27.5 (GO-2026-7038, 94
variants) and `golang.org/x/net` 0.60.0 → 0.64.0 (GO-2026-7051, 54
variants). Check OpenSSL package revisions alongside zlib. Grype reports
no fixed version for Docker (GHSA-7cfq-22r6-qp73), blakesmith/ar
(GHSA-8r27-mm5g-38ww) and promzard (GHSA-fc4x-77cm-c82f); track upstream
and review actual call paths before assigning any exception. Verify fixes
against fresh scans of both architectures. Security reports remain advisory.
