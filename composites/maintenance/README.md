# Maintain repository dependencies and links

Use as the sole step of a Linux job. See [the contract](action.yml) for inputs and outputs. The caller owns permissions, conditions, dependencies, matrices and timeout.

- Require main
- Checkout exact revision
- Mint repository-scoped App token
- Renovate
- Select documentation
- Check links
- Inventory with Syft
- Report Grype findings
- Summarize advisory results
- Retain security-maintenance
