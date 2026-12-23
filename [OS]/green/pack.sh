#!/bin/bash
# Run only inside a fresh build directory. No loop devices or physical disks.
set -euo pipefail
(( EUID == 0 )) || { echo 'Pack Green as root to preserve file capabilities.' >&2; exit 1; }
[[ -f green.tar && -f loader && -s loader && ! -e image.raw && ! -L image.raw ]]
(( $(stat -c %s loader) <= 16*1024*1024-64*512 ))
mkdir pack
cd pack
ln -s ../green.tar green.tar
ln -s ../loader loader
ln -s ../green.dtb green.dtb
mkdir tree boot boot/extlinux
tar --xattrs --xattrs-include='*' --numeric-owner --same-owner -xpf green.tar -C tree
test -f tree/usr/bin/jenerd
test ! -e tree/usr/lib/jeneros/update
test ! -e tree/usr/lib/jeneros/kiosk
test ! -e tree/usr/lib/sysupdate.d/20-usr.transfer
if find tree \( -name authorized_keys -o -name 'ssh_host_*' -o -iname '*autologin*' \) -print | grep .; then
    exit 1
fi
kernel=(tree/boot/vmlinuz-*-arm64)
[[ ${#kernel[@]} == 1 ]]
if gzip -t "${kernel[0]}" 2>/dev/null; then
    gzip -dc "${kernel[0]}" > boot/Image
else
    cp "${kernel[0]}" boot/Image
fi
[[ $(od -An -tx1 -j56 -N4 boot/Image | tr -d ' ') == 41524d64 ]]
cp tree/boot/green.initrd boot/initrd
cp -L green.dtb boot/
mv tree/boot saved-boot
mv tree/usr usr
mkdir tree/boot tree/usr
touch usr/lib/clock-epoch
getcap -r usr > capabilities
mkfs.ext4 -q -F -d usr usr.fs 4096M
if [[ -s capabilities ]]; then
    IFS= read -r entry < capabilities
    # getcap can print several space-separated capability sets.
    path=${entry%% cap_*}
    path=${path%% =*}
    debugfs -R "ea_list \"${path#usr}\"" usr.fs | grep -F 'security.capability' || {
        echo "Green: missing security.capability on $path in usr.fs" >&2
        exit 1
    }
fi
truncate -s 128M hash.fs
hash=$(LC_ALL=C veritysetup format usr.fs hash.fs | awk '/Root hash:/ { print $3 }')
[[ $hash =~ ^[0-9a-f]{64}$ ]]
veritysetup verify usr.fs hash.fs "$hash"
(( $(stat -c %s hash.fs) <= 128*1024*1024 ))
uuid=$(cat /proc/sys/kernel/random/uuid)
printf 'PARTUUID=%s / ext4 defaults,x-systemd.growfs 0 1\n' "$uuid" >> tree/etc/fstab
mkfs.ext4 -q -F -d tree root.fs 1536M
cat > boot/extlinux/extlinux.conf <<EOF
default jeneros
timeout 10
label jeneros
    linux /Image
    initrd /initrd
    fdt /green.dtb
    append gpt console=ttyS2,1500000n8 root=PARTUUID=$uuid rootwait rw green.usrhash=$hash systemd.firstboot=off
EOF
bash usr/lib/jeneros/card-setup template > boot/JENEROS-SETUP.txt
mkfs.vfat -F 32 -n JENEROS -C boot.fs 262144
mcopy -i boot.fs -s boot/* ::/
for name in Image initrd green.dtb extlinux/extlinux.conf JENEROS-SETUP.txt; do
    mtype -i boot.fs "::/$name" | cmp - "boot/$name"
done
# MiB offsets: 16 boot, 272 usr, 4368 hash, 4496 root. Reserve tail for GPT.
truncate -s 6033M image.raw
[[ -f image.raw && ! -L image.raw ]]
sfdisk image.raw <<EOF
label: gpt
start=32768, size=256MiB, type=EBD0A0A2-B9E5-4433-87C0-68B6B72699C7, attrs="LegacyBIOSBootable"
start=557056, size=4096MiB, type=linux
start=8945664, size=128MiB, type=linux
start=9207808, size=1536MiB, type=b921b045-1df0-41c3-af44-4c6f280d3fae, uuid=$uuid
EOF
dd if=loader of=image.raw bs=512 seek=64 conv=notrunc status=none
for part in boot:16 usr:272 hash:4368 root:4496; do
    dd if="${part%:*}.fs" of=image.raw bs=1M seek="${part#*:}" conv=sparse,notrunc status=none
done
sfdisk --verify image.raw
mv -T image.raw ../image.raw
