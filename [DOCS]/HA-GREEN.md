# JenerOS on Home Assistant Green

**Experimental.** On 2026-12-22 one real Green started from the microSD card, finished setup and restarted. Installing apps and long use have only been tried in an emulator (QEMU) or not at all. This builds a microSD image. There is no eMMC installer. Leave the internal drive alone during tests.

**New here?** Follow the [beginner guide](HA-GREEN-START.md). This page is for building and testing the image.

## Setup code details

**To let Green choose**, leave `code=` empty on a fresh card. Invalid digits work the same way. Wait for the setup page, power off completely, then read the file on the PC. Eject, reinsert and start Green again. The same code should still work. Never pull the card while Green has power.

After ten wrong guesses the code changes in memory. Restart Green to use the card code again. Requests are also rate limited. Keep the card private. If the file is missing, unsafe, over 4096 bytes or unreadable, Green falls back to a random code you cannot see. Power off, restore a small plain text file with one valid code line and start again. For a failed cleanup, check the green-card@clear.service log. The old code cannot reopen completed setup.

Green ignores and removes setup codes from the page URL. A wrong code returns you to code entry. If someone already finished setup, you see the sign-in link.

Green flushes JSETUP.TMP before replacing the text file and flushes again after renaming it. If power fails after setup, the next boot checks for a leftover code. A clean card stays read-only. FAT32 cannot guarantee recovery from every interrupted write.

## Build on the amd64 Debian 13 VM

Use a Linux filesystem with room for the build. The following commands are for the VM owner. Package installation and a normal mkosi build need repository access or a prepared mirror and cache. The build uses the same Zabbly Incus 7.0 source as the PC.

```bash
sudo apt-get update
sudo apt-get install -y mkosi golang-go qemu-utils rsync curl librsvg2-bin qemu-user qemu-user-binfmt systemd device-tree-compiler u-boot-tools libcap2-bin fdisk util-linux e2fsprogs dosfstools mtools cryptsetup-bin gzip tar kmod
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
5. Check that Settings explains why updates are off. No PC transfers, timer, update helper or rollback service belong here. The API refuses checks, installs and rollback. There is one OS slot. See the two-copy layout below.
6. All 14 app.json files already list arm64. On 2026-12-22 the registries listed linux/arm64 for every service image they use. Only notes was installed and opened, in QEMU. Still test audiobooks, docs, drive, flows, home, monitor, music, news, notes, pdf, photos, recipes, relay and tv. Test Incus and app memory use on the 4 GB board.

## Safe updates: the two-copy test layout

**Emulator only, never started on a real Green, and off in normal images.** Build it with `GREEN_AB=1` added to the build command. There is no download or signature check yet, so nothing in the dashboard uses it.

* The card holds two system copies, a and b. The second one gets its space on the first start. Files, settings and apps are shared.
* `green-slot install <folder>` checks the unmounted FAT partition with fsck.vfat while setup waits its turn. It saves the running good copy in the counter and flushes /good.env before clearing the recovery sector and replacing the unused copy. It reads the new files back before offering two starts.
* If U-Boot skipped unreadable start files, install adopts the running copy and repairs the broken one. An unaccepted trial cannot install.
* `green-slot back` gives the other copy two starts. Run it from the good copy. The other copy needs args.env, Image, initrd and green.dtb. Restart to try it.
* U-Boot runs `boot.cmd` before Linux. It takes one start off the count and saves that before it tries the new copy. The count and the name of the good copy sit in one checksummed sector, so a power cut leaves the old or the new choice.
* A trial needs a local dashboard response and a wired network device. No cable or address is needed. Health tries up to 140 times, stopping new attempts after 280 seconds. Incus waits for acceptance before opening the app database.
* At acceptance, sector 9207809 gets a checksummed choice for the previous copy if all four start files are present. Outside a trial, if verity or the /usr mount fails, the initrd checks that choice, copies it to sector 9207808, syncs, clears the spare, syncs and restarts. It cannot switch back again on the same spare.
* If the kernel hangs completely before systemd starts, someone has to unplug the power, twice at most. After that point the watchdog below should restart it.

Earlier QEMU checks used U-Boot 2025.01. The old wrong-checksum case could pass for an unrelated error. The revised checks require a changed hash and a failure from veritysetup verify. The new cases cover a blocked Ethernet driver, back, missing start files and a broken verity header. These changes have only had local file checks. The new emulator cases have not run.

To repeat it, build QEMU's U-Boot (`qemu_arm64_defconfig`) with MMC_PCI, MMC_SDHCI and CMD_MMC on, SDMA off, PREBOOT "pci enum" and BOOTCOMMAND "bootflow scan -b mmc". Then start the image with `UBOOT=<u-boot.bin>` and `qemu-boot.sh`, run `qemu-test.py <folder> setup check` and `qemu-copies.py`.

### Known gaps, to fix before anyone uses it

* The Green uses U-Boot 2023.07.02. Its commands were checked, but the countdown, recovery and watchdog still need real hardware tests.
* A device can exist without working network access. The check does not test a cable, DHCP or access from a phone.
* Recovery needs a saved spare. It cannot fix two damaged copies, a lost boot script or a failed card. The write order assumes completed sector writes survive a sync.
* Going back does not undo changes to shared app data after acceptance. Updates still need trusted local files.

### Watchdog design

The Green's chip has a timer that restarts the board when nothing resets it. This is what the sources say. **None of it has run on a real Green.**

* The board tree has `watchdog@fe600000` (`snps,dw-wdt`), not disabled. Debian ships the driver, `dw_wdt`, as a module that loads by itself. Its clock is 24 MHz, so it can count at most about 89 seconds.
* Home Assistant OS turns this driver off for the Green in its kernel settings, without a reason we could find. Treat that as a warning.
* The Green's U-Boot has no watchdog driver and no `wdt` command. It does have `mw`, which writes to a hardware address.

**Step 1, in the two-copy layout only.** systemd resets the timer (`RuntimeWatchdogSec=3min`). For times longer than the chip can count, the kernel resets it in between. This covers a kernel crash, a full lockup or a hang of systemd itself, once the driver has loaded. It does not cover a single hung service. By the source code, Shut down still leaves the box off. In QEMU, with a different watchdog (i6300ESB) and a one-minute limit, a crashed kernel restarted by itself. The same crash without the setting stayed dead.

**Step 2, not written.** Only U-Boot can cover a kernel that hangs before systemd. Before `booti`, and only for a copy on trial, `boot.cmd` would write `mw.l 0xfe600004 0xff` (longest time), `mw.l 0xfe600000 1` (on) and `mw.l 0xfe60000c 0x76` (start counting). But Linux turns off clocks that no driver uses late in its own start, and this driver is a module, so the timer should then stop until the driver loads. Covering that gap needs `clk_ignore_unused` or a built-in driver. A later hang is covered only if `watchdog.open_timeout` is set too. Otherwise the kernel keeps resetting the timer for a system that never comes up.

Risks to settle on a real board first, with the serial cable connected:

* With `clk_ignore_unused`, a start that takes longer than 89 seconds to load the driver would restart a healthy new copy, twice, and reject it. Measure the time first.
* The Linux driver cannot switch the timer off, because this tree gives it no reset line.
* It is unproven that this timer resets the whole board, that its clocks run in U-Boot, and that the card starts cleanly after such a reset. Rockchip chips may need a setting in the clock unit first. On the serial console, `md.l 0xfdd20368 1` (bits 13 and 14 are 0 when the clocks run) and `md.l 0xfdd200dc 1` only read and answer part of this.
* A wrong address in `mw` can hang the board. The start is counted before that, so unplugging the power still leads back to the good copy.
* Never arm it for the good copy. A slow card could then restart the box forever.

## Damaged cards

Up to image 0.4.8-green4 the start files had no repair tool, so a file system damaged by a power cut was never repaired. Now `e2fsck` runs before the card's root is mounted, and it answers its own questions with yes because nobody can. A kernel crash or a failed start restarts the box after 10 seconds. Tried in QEMU with rebuilt start files on a card with deliberate damage: the old ones skipped the check, the new ones repaired it. Image 0.4.8-green5 has the change and passed the same test. The plain Debian image had the same gap, and its start files passed too, but that image has not been built again.

Windows can change the partition table at the start of the card. The kernel option `gpt` lets Linux use the backup table, but that one sits at the end of the image until the first start moves it to the end of the card. A damaged first table has not been tested. Never run Clear-Disk or `diskpart clean` on a finished card: that erases the boot loader.

## Plain Debian 13 on Green

This separate image is a writable Debian computer with Ethernet and SSH, without JenerOS. **Experimental and untested on a real Green.** Use the VM and trusted files above. From the repository root run

```bash
sudo env GREEN_UBOOT="$HOME/green-uboot.bin" GREEN_DTB="$HOME/rk3566-ha-green.dtb" VERSION=13 bash '[OS]/green-debian/build.sh'
```

Write `[OS]/green-debian/out/debian-green_13.raw` to a spare microSD. **Writing the card erases it.** Before first boot, open `user-data` on CIDATA. Delete `users: []`, uncomment one example, keep its spacing and replace the name and public key or password hash. Save as UTF-8 without a .txt extension. The unchanged template gives no login. Keep the card private. Eject it, boot with Ethernet and use `ssh alex@green.local` with your chosen name.

## Reuse and licensing

This repository holds no image, U-Boot or device tree file. Build U-Boot from [NabuCasa/buildroot-installer](https://github.com/NabuCasa/buildroot-installer) and the board tree from the [Home Assistant OS](https://github.com/home-assistant/operating-system) Green patches. No UmbrelOS source or boot script is included.

| Part | Source | Licence |
| --- | --- | --- |
| JenerOS | this repository | GPL-3.0, see [LICENSE](../LICENSE) |
| Linux kernel | Debian 13 `linux-image-arm64` | GPL-2.0 |
| Debian packages | [Debian 13](https://sources.debian.org) | each package's file in `/usr/share/doc` |
| Incus | [Zabbly](https://github.com/zabbly/incus) 7.0 packages | Apache-2.0, bundled parts have their own |
| U-Boot | Nabu Casa's build, linked above | GPL-2.0 or later |
| Board tree | Home Assistant OS patches, linked above | not checked yet |
| Rockchip memory and firmware files inside U-Boot | Rockchip | not checked yet |
| Apps from the store | downloaded by the owner from each project | each app's own |

**Do not share a finished image until the two unchecked rows are settled.** Whoever shares one must also offer the matching GPL source code and keep the licence notices.
