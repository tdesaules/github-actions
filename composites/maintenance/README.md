# Maintain repository dependencies and links

Use as the sole step of a Linux job. See [the contract](action.yml) for inputs and outputs. The caller owns permissions, conditions, dependencies, matrices and timeout.

- Require main
- Checkout exact revision
- Mint repository-scoped App token
- Renovate
- Select documentation
- Check external links (advisory)
- Retain external link report
- Inventory with Syft
- Report Grype findings
- Summarize advisory results
- Retain security-maintenance

The `external-links` artifact contains `external-links.json`. Findings and
tool errors are advisory. Optionally supply `link-config` for host-specific
TOML overrides. Grype runs after a successful inventory even if Renovate failed.
Authentication and Renovate errors still fail the job.
