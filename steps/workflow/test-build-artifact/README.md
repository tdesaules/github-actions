# Test build artifact

Verifies a downloaded archive against its untested build receipt and expected
matrix context. Rejects qualified metadata used as a receipt, wrong image,
architecture, revision or version, and changed archive bytes.

Inputs: `archive`, `receipt`, `image`, `architecture`, `revision`, `version`.
Outputs `verified` and `archive-sha256`. Explicit CLI flags override `INPUT_*`.
This fixed Go scratch image does not qualify the image or rebuild anything.
Published in `1.2.0`, it checks the archive both before and after qualification.

After a successful runtime step, qualification plus tested-digest writes a tested receipt. Supply qualification alone during promotion to rehash the archive and require the same tested subject.

The [KVM launcher](kvm/action.yml) is a dedicated exception for the two
agentic products. Docker actions cannot pass a KVM device. On an ephemeral
Ubuntu AMD64 runner it grants only the runner UID device access if needed,
then executes the product tests with rootless Podman and no credentials.
It requires Podman, jq, zstd, tar, KVM and ACL support. The guest scan uses
the tested ext4 filesystem, including tools outside APK. The launcher emits the
tested digest only after verifying both archives again.
