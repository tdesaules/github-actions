#!/usr/bin/env bash
set -euo pipefail
root=$(realpath -e -- "$1")
inside() {
    local file
    file=$(realpath -e -- "$root/$1" 2>/dev/null) || return 1
    [[ $file == "$root/"* && -f $file && -s $file ]]
}

# Git can be a relative symlink to a verified mise installation.
inside usr/bin/git || exit 1
if inside lib/apk/db/installed; then
    echo "Found APK package inventory"
elif inside usr/lib/sysimage/rpm/rpmdb.sqlite || inside var/lib/rpm/rpmdb.sqlite; then
    echo "Found RPM package inventory"
else
    exit 1
fi
