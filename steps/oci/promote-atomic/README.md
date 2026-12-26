# Promote verified Atomic tag artifacts to Fedora update channels

Download both native transfers into `.build/qualified/<arch>` and the installer alongside AMD64. Rehash the files, verify GHCR and the remote annotated tag, then update channels only for the newest release. Transfer `.build/atomic-publication.json` to the release job.

See the [action interface](action.yml). Fedora supplies Git for history and ref verification. Replace source metadata after both native archives have been qualified and published.
