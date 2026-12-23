#!/bin/bash
set -euo pipefail
(( EUID == 0 )) || { echo 'Green requires root in the build VM to preserve file capabilities.' >&2; exit 1; }
os=$1 stage=$2 version=$3
mkdir -p "$os/out"
work=$(mktemp -d "$os/build/green.XXXXXXXX")
trap 'rm -rf -- "$work"' EXIT
cp "$GREEN_UBOOT" "$work/loader"
cp "$GREEN_DTB" "$work/green.dtb"
cd "$work"
fdtget green.dtb / compatible | grep -qi 'green'
if fdtget green.dtb /mmc@fe2b0000 sd-uhs-sdr104 >/dev/null 2>&1; then
    fdtput -d green.dtb /mmc@fe2b0000 sd-uhs-sdr104
fi
fdtget green.dtb /mmc@fe2b0000 status | grep -qx okay
# Separate project so mkosi cannot discover PC repart definitions or stale artifacts.
cp "$os/mkosi.prepare.chroot" .
cp -a "$os/mkosi.extra" .
cp -a "$stage/usr/." mkosi.extra/usr/
cp "$os/green/mkosi.conf" .
cp "$os/green/verity-hook" "$os/green/mount-usr" mkosi.extra/usr/lib/jeneros/
cp "$os/mkosi.postinst.chroot" .
cp "$os/green/green-card" "$os/green/green-card@.service" "$os/green/finish" mkosi.extra/usr/lib/jeneros/
mkosi --image-version="$version" build
# mkosi versions may append ImageVersion to the archive name.
archives=(green*.tar)
[[ ${#archives[@]} == 1 && -f "${archives[0]}" ]]
if [[ "${archives[0]}" != green.tar ]]; then mv "${archives[0]}" green.tar; fi
bash "$os/green/pack.sh"
mv -T image.raw "$os/out/jeneros-green_${version}.raw"
echo "Built $os/out/jeneros-green_${version}.raw"
