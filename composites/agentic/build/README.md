# Agentic candidate build

Build the root Containerfile on native AMD64. The run-scoped artifact holds
`image.oci.tar` and `build.json` with `tested: false`. For Gondolin the OCI
archive only transports the guest tarball. Publication requires a separate
boot test of the exact candidate on an isolated KVM runner.
