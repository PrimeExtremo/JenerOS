# Roadmap

Each phase ends with something usable. 0.4.2 is the latest download. "Next version"
means it is built and waiting for the next release.

## Phase 0 — Skeleton (done)
- [x] Architecture + manifest spec
- [x] jenerd: system info API, store catalog API, serves dashboard
- [x] Dashboard shell (works with mock data when jenerd isn't running)
- [x] Five starter manifests: Photos, Drive, Home, TV, Relay

## Phase 1 — Bootable OS (PC version done; the task log is [PHASE-1.md](PHASE-1.md))
- [x] M1: boots in a VM, jenerd serves the dashboard on :80 (2026-10-07)
- [x] M2: read-only system, A/B updates, automatic rollback (2026-10-07)
- [x] M3: btrfs storage pools and the first-boot wizard (0.4.0); Incus 7 (next version)
- [ ] M4: USB installer
- [ ] M5: Raspberry Pi 5 image

## Phase 2 — Store works
- [x] Incus runtime: install/remove OCI apps from manifests (next version)
- [ ] Reverse proxy + `*.jener.local` names
- [ ] Shared pool mounts
- [x] Photos and TV installable in one click (next version)
- [ ] Relay installable in one click

## Phase 3 — One account
- [ ] Built-in OIDC; apps auto-registered
- [ ] Drive + Home with SSO

## Phase 4 — Storage (TrueNAS part)
- [ ] Pools, disk health (SMART), SMB shares, snapshots, scheduled backups

## Phase 5 — Machines (Proxmox part)
- [ ] Create/console/start/stop VMs and containers from the dashboard
- [ ] Import an existing HAOS install as a VM

## Phase 6 — Anywhere access
- [ ] WireGuard mesh; phone apps reach JenerOS away from home

## Phase 7 — Router mode
- [ ] WAN/LAN setup, firewall, DHCP, Relay as DNS, VPN

## Phase 8 — Clients
- [ ] Jener TV (Fire TV / Android TV)
- [ ] Phone app (photo backup, files, home controls)
