#!/bin/bash
# Boot a COPY of a Green image on an emulated ARM board with an SD card, for qemu-test.py.
# Usage: [CODE=six digits] [KEEP=1] qemu-boot.sh <image>   Files go to ~/green-test. KEEP=1 boots the same card again.
set -eu
img=$1; w=~/green-test; mkdir -p $w; cd $w
[ "${KEEP:-}" = 1 ] || { cp --sparse=always "$img" sd.raw; truncate -s 16G sd.raw; }
for f in Image initrd extlinux/extlinux.conf JENEROS-SETUP.txt; do mcopy -o -i sd.raw@@16M "::/$f" .; done
[ -z "${CODE:-}" ] || { sed -i "s/^code=.*/code=$CODE\r/" JENEROS-SETUP.txt; mcopy -o -i sd.raw@@16M JENEROS-SETUP.txt ::/; }
args=$(sed -n 's/^ *append //p' extlinux.conf | sed 's/ttyS2,1500000n8/ttyAMA0/')
echo "args: $args"
systemd-run --user --unit=greenvm -q --working-directory=$w qemu-system-aarch64 -M virt -cpu cortex-a55 -smp 4 -m 3584 \
 -kernel Image -initrd initrd -append "$args" -device sdhci-pci -drive if=none,id=sd,file=sd.raw,format=raw -device sd-card,drive=sd \
 -netdev user,id=n,hostfwd=tcp:127.0.0.1:9443-:443,hostfwd=tcp:127.0.0.1:9080-:80,hostfwd=tcp:127.0.0.1:9022-:22 -device virtio-net-pci,netdev=n \
 -display none -serial file:$w/serial.log -monitor unix:$w/mon,server,nowait
echo started
