#!/usr/bin/env bash
set -euo pipefail

[[ $(uname -m) == x86_64 && -c /dev/kvm && $EUID != 0 ]]
[[ $(podman info --format '{{.Host.Security.Rootless}}') == true ]]
[[ $CANDIDATE_SUM =~ ^[0-9a-f]{64}$ && $FIXTURE_SUM =~ ^[0-9a-f]{64}$ ]]
candidate=.build/candidate/image.oci.tar
fixture=.build/fixture.oci.tar
check_archives() {
    printf '%s  %s\n' "$CANDIDATE_SUM" "$candidate" "$FIXTURE_SUM" "$fixture" | sha256sum -c -
}
check_archives
case "$GITHUB_REPOSITORY" in
    tdesaules-agentic/agentic-runtime) runtime=. guest=.peer ;;
    tdesaules-agentic/gondolin-image) runtime=.peer guest=. ;;
    *) exit 1 ;;
esac
mkdir qualified
tmp=$(mktemp -d)
original_owner=
restore_kvm() {
    if [[ -n $original_owner ]]; then
        sudo -n chown --from="$UID" "$original_owner" /dev/kvm
        original_owner=
    fi
}
cleanup() {
    restore_kvm
    if [[ -n ${cid:-} ]]; then podman rm -f "$cid" >/dev/null; fi
    rm -rf "$tmp"
}
trap cleanup EXIT

# Address loaded images by the config digest from the single native manifest.
# A stale tag in the runner store must never select the test subject.
load_archive() {
    local archive=$1 blob
    manifest=$(tar -xOf "$archive" index.json | jq -er '.manifests | select(length == 1) | .[0].digest')
    [[ $manifest =~ ^sha256:[0-9a-f]{64}$ ]]
    blob="blobs/sha256/${manifest#sha256:}"
    tar -xOf "$archive" "$blob" > "$tmp/manifest"
    printf '%s  %s\n' "${manifest#sha256:}" "$tmp/manifest" | sha256sum -c -
    image=$(jq -er '.config.digest' "$tmp/manifest")
    [[ $image =~ ^sha256:[0-9a-f]{64}$ ]]
    podman load -q -i "$archive"
    [[ $(podman image inspect --format '{{.Os}}/{{.Architecture}}' "$image") == linux/amd64 ]]
}
load_archive "$fixture"
peer=$image
load_archive "$candidate"
if [[ $runtime == . ]]; then
    PI_IMAGE=$image
    guest_image=$peer
else
    PI_IMAGE=$peer
    guest_image=$image
fi
export PI_IMAGE
cid=$(podman create --pull=never "$guest_image" /unused)
file=gondolin-linux-amd64.tar.zst
for part in "$file" "$file.sha256"; do
    podman cp "$cid:/$part" "$tmp/$part"
    [[ -f $tmp/$part && ! -L $tmp/$part ]]
done
podman rm "$cid"
cid=
(cd "$tmp" && sha256sum "$file" | cmp - "$file.sha256")
export GUEST_DIR="$tmp/guest"
mkdir "$GUEST_DIR"
tar --zstd -xf "$tmp/$file" --no-same-owner -C "$GUEST_DIR" \
    manifest.json initramfs.cpio.lz4 krun-empty-initrd krun-kernel rootfs.ext4 vmlinuz-virt
for member in "$GUEST_DIR"/*; do [[ -f $member && ! -L $member ]]; done

# Like Gondolin's upstream hosted tests, use device ownership: a named
# user ACL can disappear between VM starts. Never modify a local device.
if [[ ${GITHUB_ACTIONS:-} == true && ${RUNNER_ENVIRONMENT:-} == github-hosted ]]; then
    original_owner=$(stat -c %u /dev/kvm)
    sudo -n chown "$UID" /dev/kvm
fi
# Pi runs as 1000 even when the runner account uses a different UID.
export PODMAN_USERNS=keep-id:uid=1000,gid=1000
podman run --rm --pull=never --network=none --device=/dev/kvm --cap-drop=ALL \
    --security-opt=no-new-privileges "$PI_IMAGE" sh -ec 'test "$(id -u)" = 1000; : <>/dev/kvm'
timeout 3m bash "$runtime/test.sh"
if [[ $guest == . ]]; then
    timeout 6m bash test.sh
fi
timeout 6m bash "$runtime/tests/mission.sh"
restore_kvm
check_archives
subject=$CANDIDATE_SUM
source=oci-archive:.build/candidate/image.oci.tar
digest=$manifest
if [[ $guest == . ]]; then
    (cd "$tmp" && sha256sum "$file" | cmp - "$file.sha256")
    subject=$(cut -d' ' -f1 "$tmp/$file.sha256")
    digest=sha256:$subject
    mv "$tmp/$file" qualified/
    # Inventory the Alpine filesystem rather than the scratch transport.
    # Failure to extract this scan-only copy is advisory.
    source=dir:guest-scan
    # Gondolin adds tools outside the minirootfs APK inventory.
    # Rootless rdump cannot restore root ownership. Keep that per-file noise
    # out of the runner log; fail the inventory on actual extraction errors.
    ownership_noise='^(debugfs |(rdump|dump_file): Operation not permitted while changing ownership of guest-scan/)'
    if mkdir guest-scan && debugfs -R 'rdump / guest-scan' "$GUEST_DIR/rootfs.ext4" 2>"$tmp/rdump.log" &&
        ! grep -Evq "$ownership_noise" "$tmp/rdump.log" &&
        [[ -s guest-scan/lib/apk/db/installed && -s guest-scan/usr/bin/git ]]; then
        echo 'Extracted the guest filesystem for Syft'
    else
        source=dir:missing-guest-inventory
        echo '::warning::Guest package inventory unavailable'
        grep -Ev "$ownership_noise" "$tmp/rdump.log" | head -5 || true
    fi
fi
jq -n --arg name "${GITHUB_REPOSITORY#*/}" --arg sha "$GITHUB_SHA" --arg version "$GITHUB_REF_NAME" \
    --arg run "$GITHUB_RUN_ID" --arg attempt "$GITHUB_RUN_ATTEMPT" --arg digest "$digest" \
    --arg fixture "$FIXTURE_SUM" --arg sum "$subject" --arg archive "$CANDIDATE_SUM" \
    '{name:$name,version:$version,source:$sha,run:$run,attempt:$attempt,arch:"amd64",tested:true,
      digest:$digest,fixture_sha256:$fixture,sha256:$sum,archive_sha256:$archive}' > qualified/receipt.json
jq -n --arg name "${GITHUB_REPOSITORY#*/}" \
    '["runtime smoke","mission isolation and delegation"] +
     (if $name=="gondolin-image" then ["guest KVM boot and developer tools"] else [] end)
     | map({name:.,passed:true})' > qualified/runtime-tests.json
printf 'digest=%s\nsubject=%s\nscan-source=%s\n' "$digest" "$subject" "$source" >> "$GITHUB_OUTPUT"
