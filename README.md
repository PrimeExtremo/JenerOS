<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="%5BBRAND%5D/logo/jeneros-wordmark-light.svg">
    <source media="(prefers-color-scheme: light)" srcset="%5BBRAND%5D/logo/jeneros-wordmark.svg">
    <img src="%5BBRAND%5D/logo/jeneros-wordmark.svg" width="420" alt="JenerOS">
  </picture>
</p>

<h3 align="center">Your stuff lives at home.</h3>

<p align="center">
  One install turns a spare PC into your own little cloud.<br>
  Photos, files, movies and your smart home, all in one place, with one friendly dashboard.
</p>

<p align="center">
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-GPL--3.0-1F1913?style=flat-square" alt="License: GPL-3.0-or-later"></a>
  <img src="https://img.shields.io/badge/status-early%20preview-D97757?style=flat-square" alt="Status: early preview">
  <img src="https://img.shields.io/badge/built%20on-Debian%2013-1F1913?style=flat-square&logo=debian&logoColor=F6F1E7" alt="Built on Debian 13">
</p>

<p align="center">
  <a href="#install">Install</a> ·
  <a href="#how-updates-stay-safe">Safe updates</a> ·
  <a href="#roadmap">Roadmap</a> ·
  <a href="#build-from-source">Build</a> ·
  <a href="https://jener.dev">jener.dev</a>
</p>

<p align="center">
  <picture><source media="(prefers-color-scheme: dark)" srcset="%5BDOCS%5D/screenshots/glass-home.webp"><img src="%5BDOCS%5D/screenshots/glass-home-light.webp" width="860" alt="JenerOS Glass home screen: a greeting, liquid-glass widgets and floating app icons"></picture>
</p>

<p align="center">
  <picture><source media="(prefers-color-scheme: dark)" srcset="%5BDOCS%5D/screenshots/glass-settings.webp"><img src="%5BDOCS%5D/screenshots/glass-settings-light.webp" width="280" alt="Settings window with sections on the left"></picture>
  <picture><source media="(prefers-color-scheme: dark)" srcset="%5BDOCS%5D/screenshots/glass-apps.webp"><img src="%5BDOCS%5D/screenshots/glass-apps-light.webp" width="280" alt="Per-app manager: start, stop, update, back up, memory limit and port"></picture>
  <picture><source media="(prefers-color-scheme: dark)" srcset="%5BDOCS%5D/screenshots/glass-store.webp"><img src="%5BDOCS%5D/screenshots/glass-store-light.webp" width="280" alt="App Store window with categories, a featured banner and popular apps"></picture>
</p>

<p align="center"><sub>The JenerOS Glass dashboard, shown with sample data. Screenshots follow your light or dark mode.</sub></p>

> [!WARNING]
> **Early preview.** Expect rough edges. Keep it off the internet, and don't trust it with your only copy of anything.

## What works right now

| | 0.4.2, the version you can download | Next version, still in development |
|---|---|---|
| Setup from your phone, owner account and login | Yes | Yes |
| Live dashboard and storage pools | Yes | Yes, redesigned |
| Updates that roll back if they fail | Yes | Yes |
| Installing apps | **No**, the App Store is only a preview | Yes, 12 apps |
| Encrypted dashboard (`https`) | No, plain `http` on your home network | Yes |
| Update downloads | Checked by SHA-256 hash | Checked by hash and signature |

The rest of this page describes the next version. It has no release date yet.

## What is it?

Running your own home server usually means a pile of separate tools: one for photos, one for files, one for movies, one for the smart home, one for blocking ads. Each has its own install, its own login and its own updates.

JenerOS puts all of that into one operating system. You install it once. You get one dashboard, one app store and one update button. It feels a bit like iCloud, except the box sits on your shelf and your stuff never leaves the house.

JenerOS is made by [JenerDev](https://jener.dev) and is free software.

## What's inside

<table>
  <tr>
    <td width="33%" valign="top"><b>Dashboard</b><br>See your box at a glance: address, storage, memory and how busy it is.<br><sub>Works today</sub></td>
    <td width="33%" valign="top"><b>Safe updates</b><br>Press Update. If the new version fails, the old one comes back by itself.<br><sub>Works today</sub></td>
    <td width="33%" valign="top"><b>Locked-down system</b><br>A read-only, tamper-checked core that can't drift or break over time.<br><sub>Works today</sub></td>
  </tr>
  <tr>
    <td valign="top"><b>Photos</b><br>Back up every picture from every phone in the house.<br><sub>Next version · powered by Immich</sub></td>
    <td valign="top"><b>Drive</b><br>Your files and folders, on all your devices.<br><sub>Next version · powered by Nextcloud</sub></td>
    <td valign="top"><b>TV</b><br>Your movies and shows, streamed to any screen.<br><sub>Next version · powered by Jellyfin</sub></td>
  </tr>
  <tr>
    <td valign="top"><b>Home</b><br>Lights, plugs and sensors in one app.<br><sub>Next version · powered by Home Assistant</sub></td>
    <td valign="top"><b>Relay</b><br>Blocks ads and trackers for every device on your network.<br><sub>Coming soon · powered by AdGuard Home</sub></td>
    <td valign="top"><b>App Store</b><br>Add more apps in a few clicks: notes, music, recipes, documents and more.<br><sub>Next version · 12 apps</sub></td>
  </tr>
  <tr>
    <td valign="top"><b>Storage</b><br>Pool your disks. Any Linux can still read them.<br><sub>Works today</sub></td>
    <td valign="top"><b>Machines</b><br>Run your own virtual machines.<br><sub>Planned</sub></td>
    <td valign="top"><b>Router mode</b><br>Let the box run your whole home network.<br><sub>Planned, last on the list</sub></td>
  </tr>
</table>

## How updates stay safe

JenerOS keeps two copies of the system, slot A and slot B. You always run one. Updates go into the other.

```mermaid
flowchart LR
    A["Running version<br>(slot A)"] -->|You press Update| B["New version is written<br>to slot B"]
    B --> C["Restart into slot B"]
    C --> D{"Health check<br>passes?"}
    D -->|Yes| E["Keep the new version"]
    D -->|No| F["Go back to slot A<br>by itself"]
```

- The box checks for new versions every few hours. Nothing installs until you say so.
- The system files are read-only and checked against a fingerprint (dm-verity) on every read. If something changes them, the box notices.
- Every update is checked against its SHA-256 hash. From the next version on, release updates must also carry the JenerOS signature.
- Your settings and data live on a separate partition, so updates and rollbacks never touch them.

## Install

**You need:** a 64-bit PC with UEFI (most PCs from 2012 on), 4 GB of RAM, and a drive of 32 GB or more.

> [!CAUTION]
> Installing **erases the whole drive** you flash. Pick it carefully.

1. Download `jeneros_<version>.img.xz` from the [Releases page](https://github.com/PrimeExtremo/JenerOS/releases).
2. Flash it onto the drive the PC will boot from. Any of these work:
   - [balenaEtcher](https://etcher.balena.io): pick the file, pick the drive, press Flash.
   - [Raspberry Pi Imager](https://www.raspberrypi.com/software/): choose **Use custom** and pick the file.
   - `dd` on Linux or macOS:
     ```bash
     xz -dc jeneros_<version>.img.xz | sudo dd of=/dev/sdX bs=4M status=progress conv=fsync
     ```
3. In the PC's firmware settings, turn **Secure Boot off**, then boot from that drive.

A USB SSD works too. An `.iso` installer that copies JenerOS onto an internal disk is planned.

<details>
<summary><b>Trying it in a virtual machine</b></summary>
<br>

Unpack the image and convert it for your hypervisor:

```bash
xz -d jeneros_<version>.img.xz
qemu-img convert -f raw -O vmdk  jeneros_<version>.img jeneros.vmdk    # VMware
qemu-img convert -f raw -O qcow2 jeneros_<version>.img jeneros.qcow2   # Proxmox / QEMU
```

Create the VM with **UEFI firmware** (Secure Boot off), 2 CPUs and 4 GB of RAM. Grow the disk to 32 GB or more before the first boot. JenerOS fills the extra space by itself.

</details>

## First boot

1. When the box starts, its screen shows a QR code and a 6-digit code. Finish setup right there, or scan the QR code with a phone on the same Wi-Fi.
2. Pick your owner name and password, name your box, and set the time zone.
3. From then on, open the address on the screen and sign in. In 0.4.2 that is `http://jeneros.local`; from the next version on it is `https://jeneros.local`.

With `https`, your browser will warn you the first time, because the box makes its own security certificate. The box's screen shows a fingerprint you can compare before you continue.

## How apps are kept apart

Apps arrive with the next version.

- Each app runs in its own container on its own private network. Apps can't reach the dashboard or each other's databases.
- Apps can use the internet, but they can't reach other devices in your home. Home and Monitor are the two exceptions, because talking to your devices is their job.
- Every app is locked to one exact, checked download.
- Most apps ask you to make an account the first time you open them. Do that right after installing.

## Build from source

JenerOS is Debian 13 "trixie", built into a disk image with [mkosi](https://github.com/systemd/mkosi). The dashboard is served by `jenerd`, a small Go service that uses only the standard library.

Builds run inside a Debian 13 VM. Set it up once with [BUILD-VM.md](%5BDOCS%5D/BUILD-VM.md), then:

```bash
./[OS]/setup-build-vm.sh                          # once: mkosi, Go, qemu-utils
RELEASE=1 VERSION=<version> ./[OS]/build.sh       # image + update files
```

More reading: [ARCHITECTURE.md](%5BDOCS%5D/ARCHITECTURE.md) · [STORAGE.md](%5BDOCS%5D/STORAGE.md) · [RELEASING.md](%5BDOCS%5D/RELEASING.md) · [App manifest format](%5BSPEC%5D/app-manifest.md)

| Folder | What's in it |
|---|---|
| `[OS]/` | Image build: mkosi config, partitions, update rules, boot splash |
| `[CORE]/` | `jenerd`, the Go service behind the dashboard |
| `[DASHBOARD]/` | The web dashboard |
| `[STORE]/` | App store catalog |
| `[BRAND]/` | Logo files |
| `[DOCS]/` | Plans, research and the work log |

## Roadmap

- [x] Boots on x86-64 PCs and in VMs
- [x] Live dashboard
- [x] Read-only, tamper-checked system with A/B updates
- [x] Automatic rollback when an update fails
- [x] Setup wizard on screen and on your phone (QR + 6-digit code)
- [x] Owner account and login
- [x] Storage pools that any Linux can still read
- [ ] App Store with Photos, Drive, TV, Home and eight more (built, coming in the next version)
- [ ] Relay, the ad blocker for your whole network
- [ ] App updates from the dashboard
- [ ] One login for every app
- [ ] `.iso` installer
- [ ] Raspberry Pi 5 image
- [ ] Virtual machines
- [ ] Reach your box safely from anywhere
- [ ] Router mode
- [ ] TV and phone apps
- [ ] Signed updates (built, coming in the next version)

The full plan lives in [ROADMAP.md](%5BDOCS%5D/ROADMAP.md).

## Contributing

JenerOS is young, and help is welcome.

- Found a bug or have an idea? [Open an issue](https://github.com/PrimeExtremo/JenerOS/issues).
- Want to send code? Read [ARCHITECTURE.md](%5BDOCS%5D/ARCHITECTURE.md) first. It explains how the project is put together.
- Keep pull requests small and say how you tested them.

## License

JenerOS is free software under the [GNU General Public License v3.0 or later](LICENSE). It builds on Debian, systemd, mkosi and many other open-source projects, each under its own license. The apps in the store keep their own licenses too.

<p align="center">
  <sub>Made at home by <a href="https://jener.dev">JenerDev</a></sub>
</p>
