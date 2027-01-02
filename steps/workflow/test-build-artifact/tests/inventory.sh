#!/usr/bin/env bash
set -euo pipefail
check=$(realpath "$(dirname "$0")/../kvm/inventory.sh")
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
cd "$tmp"
mkdir -p root/{usr/bin,lib/apk/db,usr/lib/sysimage/rpm,opt/mise}
echo git > root/opt/mise/git
ln -s ../../opt/mise/git root/usr/bin/git
if bash "$check" root; then exit 1; fi
echo packages > root/lib/apk/db/installed
bash "$check" root
rm root/lib/apk/db/installed
echo packages > root/usr/lib/sysimage/rpm/rpmdb.sqlite
bash "$check" root
echo outside > external
ln -sf "$tmp/external" root/usr/bin/git
if bash "$check" root; then exit 1; fi
