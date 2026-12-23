# JenerOS on Home Assistant Green

**Experimental.** On 2026-12-22 one real Green started from the microSD card, finished setup and restarted. Installing apps and long use have only been tried in an emulator (QEMU) or not at all. This builds a microSD image. There is no eMMC installer. Leave the internal drive alone during tests.

## First test from Windows

Use a spare microSD with the Green image already on it. Writing an image erases the selected card. Never format a partition when Windows asks. No screen or serial cable is needed.

1. In File Explorer, open the first partition (JENEROS, FAT32). Open JENEROS-SETUP.txt in Notepad. Keep the name and save as UTF-8.
2. Choose six private digits. Type them directly after `code=`, with no spaces. Leading zeros work. Save, eject the card and put it in Green with the power off.
3. Connect Ethernet and power. On a trusted network, open https://jeneros.local on your PC. If the name fails, look for Green in your router and use its IP address with HTTPS. Green makes its own certificate. Stop if you cannot confirm the device.
4. Enter the digits and finish setup. Sign in and check that restarting takes you back to login. After a full shutdown, check the card on the PC. The file should say setup is done and contain no code.

**To let Green choose**, leave `code=` empty on a fresh card. Invalid digits work the same way. Wait for the setup page, power off completely, then read the file on the PC. Eject, reinsert and start Green again. The same code should still work. Never pull the card while Green has power.

After ten wrong guesses the code changes in memory. Restart Green to use the card code again. Requests are also rate limited. Keep the card private. If the file is missing, unsafe, over 4096 bytes or unreadable, Green falls back to a random code you cannot see. Power off, restore a small plain text file with one valid code line and start again. For a failed cleanup, check the green-card@clear.service log. The old code cannot reopen completed setup.

Green ignores and removes setup codes from the page URL. A wrong code returns you to code entry. If someone already finished setup, you see the sign-in link.

Green flushes JSETUP.TMP before replacing the text file and flushes again after renaming it. If power fails after setup, the next boot checks for a leftover code. A clean card stays read-only. FAT32 cannot guarantee recovery from every interrupted write.

## Build on the amd64 Debian 13 VM

Use a Linux filesystem with room for the build. The following commands are for the VM owner. Package installation and a normal mkosi build need repository access or a prepared mirror and cache. The build uses the same Zabbly Incus 7.0 source as the PC.

```bash
sudo apt-get update
sudo apt-get install -y mkosi golang-go qemu-utils rsync curl librsvg2-bin qemu-user qemu-user-binfmt systemd device-tree-compiler libcap2-bin fdisk util-linux e2fsprogs dosfstools mtools cryptsetup-bin gzip tar kmod
cat /proc/sys/fs/binfmt_misc/qemu-aarch64
```

Check that the entry is enabled and the flags include F. Use the existing PC build VM's mkosi version. Put these two trusted local files in your home directory.

* `green-uboot.bin` is Nabu Casa's combined Green U-Boot payload for sector 64. Do not use an installer disk or a whole SD image.
* `rk3566-ha-green.dtb` is the board tree from the working port. The reference used Linux 6.12.96 with HAOS Green patches at revision `00ade1a907f1bf405c7af819eccf46006b764f78`. The build checks the board and removes SDR104 from the copy at /mmc@fe2b0000. It leaves the original alone.

From the repository root, run one build at a time. Both use the same staging folder. Green needs real root in the VM and a filesystem that supports extended attributes. If getcap finds a file with capabilities under /usr, debugfs checks that file in usr.fs before verity runs.

```bash
(cd '[CORE]' && go test ./... && CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build ./...)
sudo env BOARD=green RELEASE=1 GREEN_UBOOT="$HOME/green-uboot.bin" GREEN_DTB="$HOME/rk3566-ha-green.dtb" bash '[OS]/build.sh'
```

The image is `[OS]/out/jeneros-green_<version>.raw`. The version comes from VERSION or [OS]/mkosi.conf. Both Green modes require owner setup and exclude developer keys and autologin. TEST_SSH=1 fails. This image is unsigned. Do not publish it as a verified release. For the usual PC development build run `bash '[OS]/build.sh'` with BOARD unset.

## What to check

* For Debian 6.12.122 arm64, inspect green.initrd with lsinitramfs. Look for dmsetup, veritysetup, 55-dm.rules, 95-dm-notify.rules and 60-persistent-storage-dm.rules if supplied. Check the module list in verity-hook. Generic SHA256, Rockchip pin control, RK3568 clocks, power domains and RK8xx I2C support are built in. Check dwmac-rockchip, stmmac, realtek and motorcomm in the installed kernel tree for Ethernet.
* Check the JENEROS volume label, short names and long names in U-Boot. Keep /Image, /initrd and /green.dtb at the root. Check /extlinux/extlinux.conf by its full name. The build reads the files back with mtools. Only a board test confirms U-Boot can read them.
* Boot offline. The tree has an I2C RTC at rtc@51. Battery status is unknown. The mtime of /usr/lib/clock-epoch sets a build-time floor without waiting for network time. With unchanged names and addresses, check that a backward clock jump keeps the HTTPS fingerprint. Check renewal near expiry. An old image can still need correct time.
* With setup complete on a test copy, put a dummy code back in the file. Check that the next boot clears it and another boot leaves the file untouched. Check the boot journal for systemd-repart finishing before systemd-growfs-root and confirm root fills the available space.

0. In the build VM run `CODE=135790 bash "[OS]/green/qemu-boot.sh" <image>`, put the code in `~/green-test/code.txt`, then run `python3 "[OS]/green/qemu-test.py" ~/green-test`. It covers setup, sign-in, verity, root growth, firewall, restart and an app install. It says nothing about U-Boot, the SD controller or Ethernet on the real board.
1. Inspect the raw file with `sfdisk -l '[OS]/out/jeneros-green_<version>.raw'`. U-Boot starts at sector 64. GPT partitions start at 16, 272, 4368 and 4496 MiB. They hold FAT boot files, read-only /usr, its verification data and writable root.
2. Test only on a spare microSD. Confirm the card identity before imaging. Connect Ethernet. For optional boot diagnostics, capture ttyS2 at 1500000 baud, 8N1. Check that U-Boot loads extlinux, Image, initrd and the Green tree. The kernel needs gpt. Check SD detection and Ethernet with the Debian kernel.
3. Test both card choices above. Check green-card@prepare.service, the private runtime file permissions and unmounting. Check that logs, serial and API replies contain no code. Test the SSH toggle and confirm there is no key or automatic login before setup.
4. Check `findmnt /usr`, `veritysetup status green-usr`, `lsblk` and `df -h /`. The initramfs reads green.usrhash from extlinux and opens partitions 2 and 3 on the root card. Check that a damaged test copy fails to mount. The build verifies the hash before packing. Boot and root growth work in QEMU and on one board. Anyone who can replace the boot files can replace the hash too.
5. Check that Settings explains why updates are off. No PC transfers, timer, update helper or rollback service belong here. The API refuses checks, installs and rollback. There is one OS slot. Safe A/B switching with this U-Boot remains unproven.
6. All 14 app.json files already list arm64. On 2026-12-22 the registries listed linux/arm64 for every service image they use. Only notes was installed and opened, in QEMU. Still test audiobooks, docs, drive, flows, home, monitor, music, news, notes, pdf, photos, recipes, relay and tv. Test Incus and app memory use on the 4 GB board.

## Plain Debian 13 on Green

This separate image is a writable Debian computer with Ethernet and SSH, without JenerOS. **Experimental and untested on a real Green.** Use the VM and trusted files above. From the repository root run

```bash
sudo env GREEN_UBOOT="$HOME/green-uboot.bin" GREEN_DTB="$HOME/rk3566-ha-green.dtb" VERSION=13 bash '[OS]/green-debian/build.sh'
```

Write `[OS]/green-debian/out/debian-green_13.raw` to a spare microSD. **Writing the card erases it.** Before first boot, open `user-data` on CIDATA. Delete `users: []`, uncomment one example, keep its spacing and replace the name and public key or password hash. Save as UTF-8 without a .txt extension. The unchanged template gives no login. Keep the card private. Eject it, boot with Ethernet and use `ssh alex@green.local` with your chosen name.

## Reuse and licensing

This repository holds no image, U-Boot or device tree file. Build U-Boot from [NabuCasa/buildroot-installer](https://github.com/NabuCasa/buildroot-installer) and the board tree from the [Home Assistant OS](https://github.com/home-assistant/operating-system) Green patches. Whether a finished image may be shared is still an open question: U-Boot also contains Rockchip's own binary files. The kernel and U-Boot include GPL code. Check the exact DT source licence and the terms of any bundled Rockchip firmware. Keep notices and corresponding GPL sources for distribution. No UmbrelOS source or boot script is included.
