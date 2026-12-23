#!/bin/bash
set -euo pipefail
(( EUID == 0 ))
[[ -s debian-green.tar && ! -e image.raw ]]
mkdir tree boot
tar --xattrs --xattrs-include='*' --numeric-owner --same-owner -xpf debian-green.tar -C tree
uuid=$(cat /proc/sys/kernel/random/uuid)
bootid=$(cat /proc/sys/kernel/random/uuid)
cat >> tree/etc/fstab <<EOF
PARTUUID=$uuid / ext4 defaults,x-systemd.growfs 0 1
PARTUUID=$bootid /boot/firmware vfat nofail,umask=0077,nodev,nosuid,noexec 0 2
EOF
cp green.dtb boot/
printf 'instance-id: green-%s\nlocal-hostname: green\n' "$uuid" > boot/meta-data
cat > boot/user-data <<'EOF'
#cloud-config
# Before first boot, replace users: [] with ONE example below.
# Remove the first "# " on each line of that example. Keep the indentation.
# Change alex to your chosen user name. Never paste a private key.
users: []

# Option 1 (recommended). Paste the whole line from your .pub file.
# users:
#   - name: alex
#     shell: /bin/bash
#     sudo: ALL=(ALL) NOPASSWD:ALL
#     lock_passwd: true
#     ssh_authorized_keys:
#       - ssh-ed25519 REPLACE_WITH_YOUR_PUBLIC_KEY

# Option 2. Run openssl passwd -6 on a trusted Linux PC.
# Paste the full result starting with $6$ between the quotes, never the password.
# ssh_pwauth: true
# users:
#   - name: alex
#     shell: /bin/bash
#     groups: [sudo]
#     lock_passwd: false
#     passwd: 'REPLACE_WITH_HASH'
EOF
bash tree/usr/local/sbin/green-boot --pack
mkfs.vfat -F 32 -n CIDATA -C boot.fs 524288
mcopy -i boot.fs -s boot/* ::/
for file in boot/*/* boot/{green.dtb,user-data,meta-data}; do
    mtype -i boot.fs "::/${file#boot/}" | cmp - "$file"
done
mkfs.ext4 -q -F -d tree root.fs 4096M
truncate -s 4625M image.raw
sfdisk image.raw <<EOF
label: gpt
start=32768, size=512MiB, type=EBD0A0A2-B9E5-4433-87C0-68B6B72699C7, uuid=$bootid, attrs="LegacyBIOSBootable"
start=1081344, size=4096MiB, type=b921b045-1df0-41c3-af44-4c6f280d3fae, uuid=$uuid
EOF
dd if=loader of=image.raw bs=512 seek=64 conv=notrunc status=none
for part in boot:16 root:528; do
    dd if="${part%:*}.fs" of=image.raw bs=1M seek="${part#*:}" conv=sparse,notrunc status=none
done
sfdisk --verify image.raw
