#!/usr/bin/env python3
"""Try updates that work and updates that fail on an image built with GREEN_AB=1.

First: UBOOT=<u-boot.bin> CODE=<six digits> qemu-boot.sh <image>, then qemu-test.py <folder> setup check
Usage: qemu-copies.py <folder> <update folder> <u-boot.bin> [resume [late]]
resume: the card already runs copy b. late: only the last two cases.
Works in QEMU only. The countdown on the real Green needs its own test.
"""
import json, os, re, shutil, stat, subprocess, sys, time

work, update, uboot = map(os.path.abspath, sys.argv[1:4])
here = os.path.dirname(os.path.abspath(__file__))
bad = []


def ok(name, good, detail=""):
    print(time.strftime("%H:%M:%S ") + ("PASS " if good else "FAIL ") + name + (f"  [{detail}]" if detail and not good else ""), flush=True)
    if not good:
        bad.append(name)
    return good


def run(cmd, feed=None, limit=3000):
    with open(f"{work}/owner.json") as f:
        o = json.load(f)
    ask = f"{work}/askpass"
    with open(ask, "w") as f:
        f.write("#!/bin/sh\nprintf '%s\\n' \"$GREEN_PW\"\n")
    os.chmod(ask, stat.S_IRWXU)
    env = dict(os.environ, GREEN_PW=o["password"], SSH_ASKPASS=ask, SSH_ASKPASS_REQUIRE="force")
    base = ["ssh", "-p", "9022", "-o", "StrictHostKeyChecking=no", "-o", "UserKnownHostsFile=/dev/null", "-o", "LogLevel=ERROR",
            "-o", "PubkeyAuthentication=no", "-o", "ConnectTimeout=10", "-o", "ServerAliveInterval=5",
            # The firewall allows six new connections a minute, so share one.
            "-o", "ControlMaster=auto", "-o", f"ControlPath={work}/ssh", "-o", "ControlPersist=60", f"{o['username']}@127.0.0.1"]
    if feed:
        return subprocess.run(base + [cmd], stdin=feed, capture_output=True, text=True, env=env, timeout=limit)
    for _ in range(4):
        r = subprocess.run(base + ["sudo -S -p '' bash -s"], input=o["password"] + "\n" + cmd + "\n", stdout=subprocess.PIPE, stderr=subprocess.PIPE, text=True, env=env, timeout=limit)
        if r.returncode != 255 or "reboot" in cmd:
            break
        time.sleep(11)
    return r


def boot_id():
    try:
        return run("cat /proc/sys/kernel/random/boot_id", limit=90).stdout.strip()
    except subprocess.TimeoutExpired:
        return ""


def came_back(old, limit=600):
    end = time.time() + limit
    while time.time() < end:
        now = boot_id()
        if now and now != old:
            run("timeout 300 systemctl is-system-running --wait >/dev/null")
            return True
        time.sleep(3)
    return ok("the box came back", False)


FACTS = r"""for i in $(seq 100); do [ "$(systemctl show -p ActiveState --value green-slot.service)" = activating ] || break; sleep 2; done
echo "$(tr ' ' '\n' < /proc/cmdline | sed -n s/green.slot=//p) $(dd if=/dev/mmcblk0 bs=512 skip=9207808 count=1 status=none | tail -c +5 | tr '\0' '\n' | grep = | sort | cut -d= -f2 | tr '\n' ' ')" """


def state(name, want, tried="none"):
    got = run(FACTS).stdout.strip()
    return ok(name, got == f"{want} {tried}", f"running, good, starts left, last tried: {got}; wanted {want} {tried}")


def send(folder):
    names = ["Image", "initrd", "green.dtb", "usr.fs", "hash.fs", "usrhash"]
    tar = subprocess.Popen(["tar", "-C", folder, "-Schf", "-"] + names, stdout=subprocess.PIPE)
    r = run("rm -rf up && mkdir up && tar -xSf - -C up", feed=tar.stdout)
    return ok("update copied to the box", r.returncode == 0 and tar.wait() == 0, r.stderr[-200:])


def install():
    return run('/usr/lib/jeneros/green-slot install "$(eval echo ~$SUDO_USER)/up"')


def restart():
    old = boot_id()
    ok("restart asked", old != "" and run("systemctl reboot").returncode == 0)
    came_back(old)


def serial_starts(copy):
    if not os.path.exists(f"{work}/serial.log"):
        return 0
    with open(f"{work}/serial.log", errors="replace") as f:
        return f.read().count(f"starting copy {copy}")


def power_cycle():
    subprocess.run(["systemctl", "--user", "kill", "-s", "KILL", "greenvm"])
    time.sleep(2)
    start()


def start():
    subprocess.run(["systemctl", "--user", "reset-failed", "greenvm"], capture_output=True)
    if os.path.exists(f"{work}/serial.log"):  # never count starts from the run before
        os.replace(f"{work}/serial.log", f"{work}/serial.old.log")
    subprocess.run(["bash", f"{here}/qemu-boot.sh", "-"], env=dict(os.environ, KEEP="1", UBOOT=uboot), check=True, stdout=subprocess.DEVNULL)


def offer(folder, copy="a", damage=False):
    """Put an update on the switched-off card the way green-slot install leaves it. Much faster than the emulated card."""
    run("systemctl poweroff")
    end = time.time() + 180
    while subprocess.run(["systemctl", "--user", "-q", "is-active", "greenvm"]).returncode == 0 and time.time() < end:
        time.sleep(2)
    if not ok("switched off", time.time() < end):
        subprocess.run(["systemctl", "--user", "kill", "-s", "KILL", "greenvm"])
        time.sleep(2)
    sd, fat = f"{work}/sd.raw", f"{work}/sd.raw@@16M"
    table = json.loads(subprocess.run(["/usr/sbin/sfdisk", "-J", sd], check=True, capture_output=True, text=True).stdout)
    at = {p.get("name"): p["start"] for p in table["partitiontable"]["partitions"]}
    for name, part in (("usr.fs", f"green-usr-{copy}"), ("hash.fs", f"green-hash-{copy}")):
        subprocess.run(["dd", f"if={folder}/{name}", f"of={sd}", "bs=4M", "oflag=seek_bytes", f"seek={at[part] * 512}", "conv=notrunc", "status=none"], check=True)
    if damage:
        subprocess.run(["dd", "if=/dev/urandom", f"of={sd}", "bs=1M", "count=8", "oflag=seek_bytes", f"seek={at['green-usr-' + copy] * 512}", "conv=notrunc", "status=none"], check=True)
    good = "b" if copy == "a" else "a"
    args = subprocess.run(["mtype", "-i", fat, f"::/{good}/args.env"], check=True, capture_output=True, text=True).stdout
    with open(f"{folder}/usrhash") as f:
        args = re.sub(r"green\.usrhash=\w+", "green.usrhash=" + f.read().strip(), args)
    with open(f"{work}/args.new", "w") as f:
        f.write(args)
    subprocess.run(["mmd", "-D", "s", "-i", fat, f"::/{copy}"], capture_output=True, stdin=subprocess.DEVNULL)
    for name in ("Image", "initrd", "green.dtb"):
        subprocess.run(["mcopy", "-o", "-i", fat, f"{folder}/{name}", f"::/{copy}/{name}"], check=True)
    subprocess.run(["mcopy", "-o", "-i", fat, f"{work}/args.new", f"::/{copy}/args.env"], check=True)
    subprocess.run(["mkenvimage", "-s", "512", "-o", f"{work}/state", "-"], input=f"good={good}\nleft=2\ntry={copy}\n", text=True, check=True)
    subprocess.run(["dd", f"if={work}/state", f"of={sd}", "bs=512", "seek=9207808", "conv=notrunc", "status=none"], check=True)
    start()


def variant(name):
    d = f"{work}/{name}"
    shutil.rmtree(d, ignore_errors=True)
    os.mkdir(d)
    for f in os.listdir(update):
        os.symlink(f"{update}/{f}", f"{d}/{f}")
    return d


def replace(folder, name, data):
    os.unlink(f"{folder}/{name}")
    with open(f"{folder}/{name}", "wb") as f:
        f.write(data)


if "resume" in sys.argv:  # a card that already runs copy b
    came_back("")
    if run(FACTS).stdout.split()[:2] != ["b", "b"]:
        sys.exit("The box is not ready, so nothing else was tried.")
else:
    came_back("")
    if not state("starts on copy a", "a a 0"):
        sys.exit("The box is not ready, so nothing else was tried.")

    print("== good update")
    if send(update):
        r = install()
        if not ok("installs into copy b", r.returncode == 0, r.stderr[-300:]):
            sys.exit("Nothing after this can work.")
        restart()
        state("copy b runs and is kept", "b b 0")
        restart()
        state("copy b is still used later", "b b 0")

    print("== wrong checksum")
    run("printf '%064d\\n' 0 > \"$(eval echo ~$SUDO_USER)/up/usrhash\"")
    ok("is refused", install().returncode != 0)
    restart()
    state("copy b is unaffected", "b b 0")

if "late" not in sys.argv:
    print("== update that crashes early")
    v = variant("crash")
    replace(v, "initrd", bytes(5000000))
    offer(v)
    came_back("")
    state("goes back to copy b by itself", "b b 0", "a")
    ok("after two starts", serial_starts("a") == 2, str(serial_starts("a")))

    print("== system damaged after the install")
    offer(update, damage=True)
    came_back("")
    state("goes back to copy b by itself", "b b 0", "a")
    ok("after two starts", serial_starts("a") == 2, str(serial_starts("a")))

    print("== kernel hangs, someone pulls the power twice")
    with open(f"{update}/Image", "rb") as f:
        image = bytearray(f.read())
    image[0:4] = b"\x00\x00\x00\x14"  # jump to itself, with the rest of the header intact
    v = variant("hang")
    replace(v, "Image", image)
    offer(v)
    for turn in ("first", "second"):
        end = time.time() + 120
        while serial_starts("a") == 0 and time.time() < end:
            time.sleep(2)
        time.sleep(30)
        with open(f"{work}/serial.log", errors="replace") as f:
            ok(f"{turn} start hangs", "Starting kernel" in (log := f.read()) and "Booting Linux" not in log)
        power_cycle()
    came_back("")
    state("third start is copy b", "b b 0", "a")

print("== dashboard never answers")
v = variant("no-dashboard")
os.unlink(f"{v}/usr.fs")
os.unlink(f"{v}/hash.fs")
subprocess.run(["cp", "--sparse=always", f"{update}/usr.fs", f"{v}/usr.fs"], check=True)
subprocess.run(["/usr/sbin/debugfs", "-w", "-R", "rm /bin/jenerd", f"{v}/usr.fs"], check=True, capture_output=True)
out = subprocess.run(["/usr/sbin/veritysetup", "format", f"{v}/usr.fs", f"{v}/hash.fs"], check=True, capture_output=True, text=True).stdout
replace(v, "usrhash", out.split("Root hash:")[1].split()[0].encode() + b"\n")
offer(v)
end = time.time() + 1200
while time.time() < end and serial_starts("b") == 0:
    time.sleep(5)
came_back("")
state("goes back to copy b by itself", "b b 0", "a")
ok("after two starts", serial_starts("a") == 2, str(serial_starts("a")))
shutil.rmtree(v)

print("== power cut while an update is written")
if ok("update files are still on the box", run("test -s \"$(eval echo ~$SUDO_USER)/up/usr.fs\"").returncode == 0):
    run(f"cat > \"$(eval echo ~$SUDO_USER)/up/usrhash\" <<< {open(update + '/usrhash').read().strip()}")
    run("systemd-run -q --unit=cut /usr/lib/jeneros/green-slot install \"$(eval echo ~$SUDO_USER)/up\"")
    time.sleep(60)
    ok("still writing", run("systemctl is-active cut").stdout.strip() == "active", run("journalctl -u cut -o cat | tail -3").stdout)
    power_cycle()
    came_back("")
    state("copy b still runs", "b b 0")
    ok("a later update still works", install().returncode == 0)
    restart()
    state("copy a runs and is kept", "a a 0")

print(f"\n{len(bad)} failed" + "".join("\n  - " + b for b in bad))
sys.exit(bool(bad))
