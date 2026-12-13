# Qualify one skill

Use as the sole step of a Linux job. See [the contract](action.yml) for inputs and outputs. The caller owns permissions, conditions, dependencies, matrices and timeout.

- Checkout exact revision
- Validate skill, references and evaluations
- Create deterministic archive
- Verify exact members, modes and bytes
- Retain qualified-${{ inputs.name }}
- Inventory with Syft
- Bind the SPDX inventory to the archive and report Grype findings only for identifiable dependencies
- Summarize advisory results
- Retain security-${{ inputs.name }}
