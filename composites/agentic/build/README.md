# Agentic candidate build

Build the root Containerfile once on a GitHub-hosted AMD64 runner. The
companion repository is pinned for the boot test and never published.
Only after KVM succeeds, transfer the exact OCI archive, original build
receipt, tested receipt, runtime tests and (for Gondolin) ORAS payload.
Outputs are the immutable artifact ID and tested digest. Security reports
are kept separately and never turn a failed boot into a successful test.
