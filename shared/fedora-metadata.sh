#!/bin/sh
# Fedora mirrors can serve repomd.xml from the previous compose. Retry only
# the read-only metadata phase, never the package transaction or its scripts.
set -eu
for delay in 10 30; do
    if dnf --refresh makecache; then
        exit 0
    fi
    dnf clean metadata
    sleep "$delay"
done
exec dnf --refresh makecache
