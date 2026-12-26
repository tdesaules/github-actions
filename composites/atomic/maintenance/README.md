# Maintain Atomic dependencies, external links and native inventories

On main, schedule real Renovate updates or dispatch a dry run. Supply
`app-id` and `private-key` from the shared bot App. Pass `link-config` only
for external Lychee overrides. Use a runner with `contents: read`.
Dependency failures block maintenance. External links and both published
architecture rescans retain their real outcomes independently of Renovate.
These scans do not qualify artifacts for distribution.
