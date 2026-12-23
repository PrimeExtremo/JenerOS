# Build JenerOS in a VM

Use a Debian 13 x86-64 build VM and a separate VMware Workstation VM for testing. Keep both disks on a drive with room for large images. These steps follow the scripts. A full build and boot have not been tested here.

## Prepare the build VM

Set up SSH so the host can reach the build VM as jeneros-build. The setup script expects a dedicated build account with passwordless sudo for package installation.

From the repo root in Git Bash, run the following. **Sync replaces the entire jeneros checkout in the VM.** Save local edits and build files first.

    bash './[OS]/sync-to-vm.sh'
    ssh jeneros-build

In the VM, start from the login directory. Run setup once to install mkosi, Go, qemu-utils, rsync, curl and librsvg2-bin.

    cd jeneros
    './[OS]/setup-build-vm.sh'
    './[OS]/build.sh'

The default version comes from mkosi.conf. Repeat sync and build after source changes. Development images skip owner setup, so a fresh one has no account to sign in with; use a release build to test the signed-in dashboard. They also use console autologin and can copy the build account's authorized keys for root SSH. Keep them on an isolated test network.

## Boot the test disk

Power off the test VM. Fetching replaces jeneros.vmdk, so use a fresh destination or back up the disk. In PowerShell at the repo root, choose a destination on your VM drive.

    & '.\[OS]\fetch-vm.ps1' -BuildHost jeneros-build -Dest 'D:\VMs\JenerOS'

The script expects the default jeneros-out directory and adds jeneros.vmx if missing. Open that file in VMware Workstation.

## Try an update

Before building the initial disk, set UPDATE_URL to the build VM's reachable HTTP address on port 8000 with a trailing slash. The default address is network specific. With that disk running, build a higher VERSION in the same checkout. For example, if the disk runs 0.3.0, run these commands in the build VM.

    VERSION=0.3.1 NO_VMDK=1 './[OS]/build.sh'
    './[OS]/serve-updates.sh'

Leave the server running while you check for and apply the update in the dashboard. It uses Python 3 to serve jeneros-updates. Development updates are unsigned.

## Test release setup

Release builds need GPG, gpgv and a preconfigured .jeneros-signing directory with the secret key, its full 40-digit hexadecimal fingerprint in signing-key and the trusted-keys.gpg keyring.

    RELEASE=1 VERSION=0.3.0 './[OS]/build.sh'

Keep TEST_SSH unset for a normal release. Fetch the new disk into a fresh destination to test owner setup. The build also writes a compressed image and signed checksums under jeneros-release in a version folder. It does not publish them.

## Test first-boot setup with a phone

Phones cannot reach VMware NAT addresses. In the test VM's settings, set Network Adapter to **Bridged** and tick **Connected** and **Connect at power on**. If Automatic picks the wrong adapter, choose the one your home network uses. The build VM can stay on NAT.

Put the phone on the same Wi-Fi (guest networks often block this) and scan the QR code. Then try `https://jeneros.local`.
