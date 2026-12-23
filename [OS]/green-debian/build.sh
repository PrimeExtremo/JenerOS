#!/bin/bash
set -euo pipefail
(( EUID == 0 )) || { echo 'Run as root in the Debian build VM.' >&2; exit 1; }
src=$(cd "$(dirname "$0")" && pwd)
version=${VERSION:-13}
[[ $version =~ ^[a-zA-Z0-9._+-]+$ ]]
mkdir -p "$src/out"
work=$(mktemp -d "$src/out/build.XXXXXXXX")
trap 'rm -rf -- "$work"' EXIT
cp "${GREEN_UBOOT:?}" "$work/loader"
cp "${GREEN_DTB:?}" "$work/green.dtb"
cd "$work"
[[ -s loader ]]
(( $(stat -c %s loader) <= 16*1024*1024-64*512 ))
fdtget green.dtb / compatible | grep -Eiq '(^|[ ,-])green( |$)'
if fdtget green.dtb /mmc@fe2b0000 sd-uhs-sdr104 >/dev/null 2>&1; then
    fdtput -d green.dtb /mmc@fe2b0000 sd-uhs-sdr104
fi
fdtget green.dtb /mmc@fe2b0000 status | grep -qx okay
cp "$src/mkosi.conf" .
install -m755 "$src/finish" mkosi.postinst.chroot
install -Dm755 "$src/green-boot" mkosi.extra/usr/local/sbin/green-boot
mkosi build
bash "$src/pack.sh"
mv -T image.raw "$src/out/debian-green_${version}.raw"
echo "Built $src/out/debian-green_${version}.raw"
