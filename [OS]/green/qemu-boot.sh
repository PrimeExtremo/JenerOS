#!/bin/bash
# Boot a COPY of a Green image on an emulated ARM board with an SD card, for qemu-test.py.
# Usage: [CODE=six digits] [KEEP=1] [UBOOT=u-boot.bin] qemu-boot.sh <image>   Files go to ~/green-test. KEEP=1 boots the same card again.
# UBOOT is for images with two system copies: an emulator U-Boot with SD support then runs the card's own boot.scr.
set -eu
img=$1; w=~/green-test; mkdir -p $w; cd $w
[ "${KEEP:-}" = 1 ] || { cp --sparse=always "$img" sd.raw; truncate -s 16G sd.raw; }
mcopy -o -i sd.raw@@16M ::/JENEROS-SETUP.txt .
[ -z "${CODE:-}" ] || { sed -i "s/^code=.*/code=$CODE\r/" JENEROS-SETUP.txt; mcopy -o -i sd.raw@@16M JENEROS-SETUP.txt ::/; }
if [ -n "${UBOOT:-}" ]; then
    if [ "${KEEP:-}" != 1 ]; then
        # Only what the emulated board needs: its own device tree and serial port.
        mcopy -o -i sd.raw@@16M ::/boot.scr . && tail -c +73 boot.scr > boot.cmd # after the 64-byte header and two sizes
        sed -i 's/fdt_addr_r}; fi$/fdt_addr}; fi/; s/ && load [^&]*green.dtb//' boot.cmd
        grep -q 'fdt_addr}; fi' boot.cmd
        mkimage -A arm64 -T script -C none -d boot.cmd boot.scr >/dev/null && mcopy -o -i sd.raw@@16M boot.scr ::/
        mcopy -o -i sd.raw@@16M ::/a/args.env . && sed -i 's/ttyS2,1500000n8/ttyAMA0/' args.env && mcopy -o -i sd.raw@@16M args.env ::/a/
    fi
    start=(-bios "$UBOOT")
else
    for f in Image initrd extlinux/extlinux.conf; do mcopy -o -i sd.raw@@16M "::/$f" .; done
    args=$(sed -n 's/^ *append //p' extlinux.conf | sed 's/ttyS2,1500000n8/ttyAMA0/')
    echo "args: $args"
    start=(-kernel Image -initrd initrd -append "$args")
fi
systemd-run --user --unit=greenvm -q --working-directory=$w qemu-system-aarch64 -M virt -cpu cortex-a55 -smp 4 -m 3584 \
 "${start[@]}" -device sdhci-pci -drive if=none,id=sd,file=sd.raw,format=raw -device sd-card,drive=sd \
 -netdev user,id=n,hostfwd=tcp:127.0.0.1:9443-:443,hostfwd=tcp:127.0.0.1:9080-:80,hostfwd=tcp:127.0.0.1:9022-:22 -device virtio-net-pci,netdev=n \
 -display none -serial file:$w/serial.log -monitor unix:$w/mon,server,nowait
echo started
