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
Ubuntu AMD64 runner it temporarily assigns the device to the runner UID
and maps it to Pi with rootless Podman. It verifies read/write access from
the runtime before boot and restores ownership even on test failure.
Local runs never change device ownership.
It requires Podman, jq, zstd, tar and KVM. The guest scan uses
the tested ext4 filesystem, including tools outside APK or RPM. The launcher
requires a nonempty distribution database and a Git executable resolving
inside the extracted tree. `bash tests/inventory.sh` exercises both formats
and rejects missing or out-of-tree evidence. The launcher emits the
tested digest only after verifying both archives again.
