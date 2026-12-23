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
ab= usr_size=4096M
if [[ -f ../boot.cmd ]]; then ab=1 usr_size=2048M; fi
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
# An update writes the whole file system, so the two-copy one is smaller than its partition.
mkfs.ext4 -q -F -d usr usr.fs "$usr_size"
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
    append gpt console=ttyS2,1500000n8 root=PARTUUID=$uuid rootwait rw green.usrhash=$hash systemd.firstboot=off fsck.repair=yes panic=10
EOF
if [[ $ab ]]; then
    mkdir boot/a
    mv boot/Image boot/initrd boot/green.dtb boot/a/
    # A copy that cannot reach its root must fail and restart, not wait forever.
    sed -n 's/ rootwait / rootwait=60 /; s/^ *append \(.*\)/args=\1/p' boot/extlinux/extlinux.conf > boot/a/args.env
    grep -q " rootwait=60 .* panic=10$" boot/a/args.env
    rm -r boot/extlinux
    echo good=a > boot/good.env
    mkimage -A arm64 -T script -C none -d ../boot.cmd boot/boot.scr
    # What an update would carry, for the test.
    mkdir ../update
    cp boot/a/{Image,initrd,green.dtb} ../update/
    cp --sparse=always usr.fs hash.fs ../update/
    echo "$hash" > ../update/usrhash
fi
bash usr/lib/jeneros/card-setup template > boot/JENEROS-SETUP.txt
mkfs.vfat -F 32 -n JENEROS -C boot.fs 262144
mcopy -i boot.fs -s boot/* ::/
(cd boot && find . -type f -printf '%P\n') | while IFS= read -r name; do
    mtype -i boot.fs "::/$name" | cmp - "boot/$name"
done
# MiB offsets: 16 boot, 272 usr, 4368 hash, 4496 root. Reserve tail for GPT.
truncate -s 6033M image.raw
[[ -f image.raw && ! -L image.raw ]]
root_mib=4496
usr_type='type=linux' hash_type='type=linux'
if [[ $ab ]]; then
    # Sector 9207808 holds the start counter, so root begins 1 MiB later.
    usr_type='type=B0E01050-EE5F-4390-949A-9101B17104E9, name="green-usr-a"'
    hash_type='type=6E11A4E7-FBCA-4DED-B9E9-E1A512BB664E, name="green-hash-a"'
    root_mib=4497
    truncate -s 6034M image.raw
fi
sfdisk image.raw <<EOF
label: gpt
start=32768, size=256MiB, type=EBD0A0A2-B9E5-4433-87C0-68B6B72699C7, attrs="LegacyBIOSBootable"
start=557056, size=4096MiB, $usr_type
start=8945664, size=128MiB, $hash_type
start=$((root_mib * 2048)), size=1536MiB, type=b921b045-1df0-41c3-af44-4c6f280d3fae, uuid=$uuid
EOF
dd if=loader of=image.raw bs=512 seek=64 conv=notrunc status=none
for part in boot:16 usr:272 hash:4368 "root:$root_mib"; do
    dd if="${part%:*}.fs" of=image.raw bs=1M seek="${part#*:}" conv=sparse,notrunc status=none
done
sfdisk --verify image.raw
if [[ $ab ]]; then
    printf 'good=a\nleft=0\ntry=none\n' | mkenvimage -s 512 -o state -
    dd if=state of=image.raw bs=512 seek=9207808 conv=notrunc status=none
    echo 'start=9207808, size=1MiB, type=linux, name="green-state"' | sfdisk --append image.raw
fi
mv -T image.raw ../image.raw
