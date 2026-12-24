# Native security review — 1.19.0

The [release](https://github.com/tdesaules/github-actions/releases/tag/1.19.0)
contains 260 native subjects and 22 portable archives. Grype reported 146
clean native scans and 114 with findings; the archives were not applicable.
There were no critical findings. The same 37 image owners as in 1.18.0
had high findings on both platforms (74 variants).

Group the `High` matches from `security-reports.tar.gz` by advisory ID
and count each image/architecture pair once per advisory. The 44 IDs span
19 package names. Counts below overlap; these are package matches, not
proof that a vulnerable path executes.

| Priority | Advisory / package | Variants | Next verification |
| --- | --- | ---: | --- |
| 1 | GHSA-fpmh-frq8-7rj8, `klauspost/compress` | 34 | Test 1.20.2 or newer in Buildah, Skopeo, registry, Syft, Grype and Helmfile. Check archive compatibility. |
| 1 | GO-2026-7051, `x/net` | 32 | Check the linked modules of prebuilt Helm, Helmfile, Kyverno, Buildx, Podman, Skopeo and chezmoi. Verify 0.64.0 or newer in the shipped executables. |
| 1 | GHSA-mgcc-cww5-fp2q, `go-jose/v4` | 26 | Replace affected 4.1.5 builds of Podman, Skopeo and Kyverno; check vendor backports against 4.1.6. |
| 2 | GHSA-vwhp-8p66-mq4f, `containerd/v2` | 12 | Qualify both scanner builds with 2.4.2 or newer. |
| 2 | GHSA-w3gc-668g-rf8f, `cross-spawn` | 8 | The previous critical fix at 7.1.0 is affected by a separate advisory. Check 7.1.1 in the Renovate and GTK lockfiles. |

The first three advisories together affect 62 distinct variants. Start with
the actual binary paths from Grype and their SBOMs: updating a Go override
in the shared builder does not patch unrelated binaries copied from donors.
For npm, distinguish bundled `tar`, `pacote`, `sigstore` and `promzard`
from the Renovate dependency tree. Verify major-version compatibility before
overriding packages. Check distro revisions for Python, Mako and Podman.

Three IDs have no reported fix: Docker (GHSA-7cfq-22r6-qp73),
`blakesmith/ar` (GHSA-8r27-mm5g-38ww) and `promzard` (GHSA-fc4x-77cm-c82f).
Their 38 variants also have other findings with reported fixes. Keep these
visible and compare fresh native reports after upgrades. Security findings
remain advisory; functional and archive-integrity tests remain blocking.
