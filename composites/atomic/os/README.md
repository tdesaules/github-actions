# Qualify a native Atomic OS

Call once per native architecture with `source`, `version` and `arch`.
Requires `contents: read` and `actions: read`. Only the Atomic constructor
uses the approved BuildKit socket. No registry writes are performed.
Consumers resolve `qualified-os-<arch>-<run>-<attempt>` by immutable ID.
`tested.json` binds the manifest to the transfer; `qualification.json` records
the userspace checks. This is not a boot test. Security uploads are advisory.
