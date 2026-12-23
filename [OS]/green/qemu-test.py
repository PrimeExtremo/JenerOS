#!/usr/bin/env python3
"""Acceptance test for a Green image running in QEMU. Creates a throwaway owner.

Usage: qemu-test.py <folder> [setup|check|reboot|power|powercut|shutdown|firewall|app|blank]...   (default: setup check firewall app reboot check)
"blank" replaces "setup" as a look at a fresh card without a chosen code. "shutdown" ends the run.
The folder holds code.txt (the card code) and mon (the QEMU monitor), and gets owner.json with the test password.
Ports on localhost: 9443 dashboard, 9022 SSH. This proves the software only, not the real
board: QEMU has its own SD controller, network card and boot loader.
"""
import http.cookiejar, json, os, re, secrets, socket, ssl, stat, subprocess, sys, time, urllib.error, urllib.request

work = os.path.abspath(sys.argv[1])
steps = sys.argv[2:] or ["setup", "check", "firewall", "app", "reboot", "check"]
base = "https://127.0.0.1:9443"
tls = ssl._create_unverified_context()  # self-signed by the box, reached over localhost
jar = http.cookiejar.CookieJar()
web = urllib.request.build_opener(urllib.request.HTTPSHandler(context=tls), urllib.request.HTTPCookieProcessor(jar))
bad = []


def ok(name, good, detail=""):
    print(("PASS " if good else "FAIL ") + name + (f"  [{detail}]" if detail and not good else ""), flush=True)
    if not good:
        bad.append(name)
    return good


def call(path, body=None, method=None):
    data = None if body is None else json.dumps(body).encode()
    req = urllib.request.Request(base + path, data, method=method, headers={"X-JenerOS": "1", "Content-Type": "application/json"})
    try:
        with web.open(req, timeout=60) as r:
            raw, code = r.read(), r.status
    except urllib.error.HTTPError as e:
        raw, code = e.read(), e.code
    try:
        return code, json.loads(raw)
    except ValueError:
        return code, raw.decode(errors="replace")


def wait(what, test, limit=300):
    end = time.time() + limit
    while time.time() < end:
        try:
            if test():
                return True
        except (OSError, ssl.SSLError):
            pass
        time.sleep(3)
    return ok(f"waited {limit}s for {what}", False)


def owner():
    with open(f"{work}/owner.json") as f:
        return json.load(f)


def ssh(cmd, root=False):
    o = owner()
    ask = f"{work}/askpass"
    with open(ask, "w") as f:
        f.write("#!/bin/sh\nprintf '%s\\n' \"$GREEN_PW\"\n")
    os.chmod(ask, stat.S_IRWXU)
    env = dict(os.environ, GREEN_PW=o["password"], SSH_ASKPASS=ask, SSH_ASKPASS_REQUIRE="force")
    stdin = None
    if root:  # sudo reads the password from the first input line, bash the script after it
        cmd, stdin = "sudo -S -p '' bash -s", o["password"] + "\n" + cmd + "\n"
    r = subprocess.run(["ssh", "-p", "9022", "-o", "StrictHostKeyChecking=no", "-o", "UserKnownHostsFile=/dev/null", "-o", "LogLevel=ERROR",
                        "-o", "PubkeyAuthentication=no", "-o", "ConnectTimeout=30", f"{o['username']}@127.0.0.1", cmd],
                       input=stdin, capture_output=True, text=True, env=env, timeout=240)
    return r.returncode, r.stdout, r.stderr


def login():
    o = owner()
    return call("/api/auth/login", {"username": o["username"], "password": o["password"]})[0] == 200


def setup():
    code = open(f"{work}/code.txt").read().strip()
    pw = secrets.token_urlsafe(18)
    with open(os.open(f"{work}/owner.json", os.O_WRONLY | os.O_CREAT | os.O_TRUNC, 0o600), "w") as f:
        json.dump({"username": "tester", "password": pw}, f)
    status, info = call("/api/setup")
    ok("setup is open and uses the card", status == 200 and info.get("cardSetup") is True, str(status))
    ok("setup page does not reveal the code", code not in json.dumps(info))
    ok("private API is closed before setup", call("/api/system")[0] in (401, 403))
    req = {"acceptedPrivacy": True, "language": "en", "code": code, "keymap": "us", "timezone": "UTC", "hostname": "jeneros",
           "username": "tester", "password": pw, "passwordConfirm": pw, "network": {"mode": "automatic"}}
    if not any(k["id"] == "us" for k in info["keymaps"]):
        req["keymap"] = info["keymaps"][0]["id"]
    wrong = f"{(int(code) + 1) % 1000000:06d}"
    status, reply = call("/api/setup", dict(req, code=wrong))
    ok("wrong code is refused", status == 403, f"{status} {reply}")
    status, reply = call("/api/setup", req)
    if not ok("card code is accepted", status == 202, f"{status} {reply}"):
        return
    wait("setup to finish", lambda: call("/api/setup")[0] == 403)
    ok("sign in works", login())
    ok("wrong password is refused", call("/api/auth/login", {"username": "tester", "password": "not-the-password"})[0] == 401)
    status, reply = call("/api/setup", req)
    ok("setup cannot run twice", status == 403, str(status))


def check():
    if not ok("signed in", login()):
        return
    status, info = call("/api/system")
    ok("system page answers", status == 200, str(status))
    print("  system:", json.dumps(info)[:900])
    status, up = call("/api/update")
    print("  update:", status, json.dumps(up)[:300])
    ok("update install is refused", call("/api/update", {})[0] == 501)
    status, info = call("/api/settings/ssh")
    if ok("SSH setting answers", status == 200 and "sshStatus" in info, str(info)) and info["sshStatus"] == "off":
        try:
            with socket.create_connection(("127.0.0.1", 9022), 5) as s:
                s.settimeout(8)
                closed = not s.recv(64).startswith(b"SSH-")
        except OSError:
            closed = True
        ok("SSH is closed until turned on", closed)
    call("/api/settings/ssh", {"enabled": True})
    if not wait("SSH", lambda: ssh("true")[0] == 0, 120):
        return
    rc, out, err = ssh(r"""
echo "failed=$(systemctl --failed --plain --no-legend | tr '\n' ';')"
echo "state=$(systemctl is-system-running)"
echo "jobs=$(systemctl list-jobs --no-legend | tr '\n' ';')"
echo "usr=$(findmnt -nro SOURCE,FSTYPE,OPTIONS /usr)"
echo "verity=$(veritysetup status green-usr | tr -s ' \n' ' ')"
end=0; for p in /sys/block/mmcblk0/mmcblk0p*; do e=$(( $(cat $p/start) + $(cat $p/size) )); [ $e -le $end ] || end=$e; done
echo "tail=$(( ($(cat /sys/block/mmcblk0/size) - end) / 2048 ))"
echo "root=$(df -B1 --output=size / | tail -1 | tr -d ' ')"
echo "nft=$(nft list table inet jeneros | grep -c 'policy drop')"
echo "listen=$(ss -Hltn | awk '{print $4}' | sort -u | tr '\n' ' ')"
echo "hostkeys=$(ls /etc/ssh/ssh_host_*_key | wc -l)"
echo "mem=$(free -m | awk '/Mem:/{print $3"/"$2" MB used"}')"
m=$(mktemp -d); mount -o ro "$(readlink -e "$(findmnt -nro SOURCE /)" | sed 's/4$/1/')" $m
echo "card=$(tr -d '\r\n' < $m/JENEROS-SETUP.txt)"; umount $m; rmdir $m
echo "cardruntime=$(ls -A /run/jeneros-card | tr '\n' ' ')"
journalctl --no-pager > /run/qemu-test.log && [ "$(wc -l < /run/qemu-test.log)" -gt 200 ] && echo "leak=$(grep -cF -- '""" + open(f"{work}/code.txt").read().strip() + r"""' /run/qemu-test.log)"; rm -f /run/qemu-test.log
echo "timers=$(systemctl list-timers --all --no-legend | awk '{print $(NF-1)}' | tr '\n' ' ')"
echo "errors:"; journalctl -b -p err --no-pager -o cat | sort | uniq -c | sort -rn | head -25
""", root=True)
    facts = dict(line.split("=", 1) for line in out.split("errors:")[0].splitlines() if "=" in line)
    print("  " + out.replace("\n", "\n  "), err[:400])
    ok("no failed units", facts.get("failed") == "", facts.get("failed", "no answer"))
    ok("boot finished", facts.get("state") == "running", facts.get("state", ""))
    ok("no job is stuck", facts.get("jobs") == "", facts.get("jobs", ""))
    ok("/usr is verified and read-only", "/dev/mapper/green-usr" in facts.get("usr", "") and "ro" in facts["usr"].split()[-1].split(",") and "status: verified" in facts.get("verity", ""), facts.get("usr", ""))
    ok("root filled the card", int(facts.get("root") or 0) > 7e9  # less with room for a second copy
        and int(facts.get("tail") or 999) < 8, f"{facts.get('root')} bytes, {facts.get('tail')} MiB unused")
    ok("nothing looks for system updates", "sysupdate" not in facts.get("timers", "sysupdate"))
    ok("firewall drops by default", facts.get("nft") == "1")
    ok("code is gone from the card", "code=" not in facts.get("card", "code=") and "setup is done" in facts.get("card", ""), facts.get("card", "")[:60])
    ok("code is not in the journal", facts.get("leak") == "0", facts.get("leak", ""))
    status, apps = call("/api/apps")
    print("  apps:", status, json.dumps(apps)[:500])


def reboot():
    boot = ssh("cat /proc/sys/kernel/random/boot_id")[1]
    ssh("systemctl reboot", root=True)

    def back():
        rc, out, _ = ssh("cat /proc/sys/kernel/random/boot_id")
        return rc == 0 and out and out != boot and ssh("systemctl is-system-running --wait >/dev/null; true")[0] == 0
    if wait("the restart", back, 420):
        ok("restart works", True)
        jar.clear()
        ok("private API needs sign-in after restart", call("/api/system")[0] == 401)


def power(action="restart"):
    """The buttons in Settings > Power. SSH must already be on."""
    saved = list(jar)
    jar.clear()
    ok(f"{action} needs the owner", call(f"/api/power/{action}", {})[0] == 401)
    for c in saved:
        jar.set_cookie(c)
    ok("signed in", login())
    boot = ssh("cat /proc/sys/kernel/random/boot_id")[1]
    page = web.open(base + "/", timeout=30).read().decode()
    ok("dashboard has the buttons", 'id="powerRestart"' in page and 'id="powerShutdown"' in page)
    status, reply = call(f"/api/power/{action}", {})
    ok(f"{action} is accepted", status == 202, f"{status} {reply}")
    if action == "shutdown":
        end = time.time() + 120
        while subprocess.run(["systemctl", "--user", "-q", "is-active", "greenvm"]).returncode == 0 and time.time() < end:
            time.sleep(2)
        ok("the box turned itself off", time.time() < end)
        return

    def back():
        rc, out, _ = ssh("cat /proc/sys/kernel/random/boot_id")
        return rc == 0 and out and out != boot
    if wait("the restart button", back, 420):
        ok("the restart button works", True)
        now = ssh("cat /proc/sys/kernel/random/boot_id")[1]
        time.sleep(45)
        ok("it restarts only once", ssh("cat /proc/sys/kernel/random/boot_id")[1] == now)
        rc, out, _ = ssh("systemctl is-failed jeneros-power.service; ls /run/jeneros/power.request 2>&1", root=True)
        ok("no request is left behind", "No such file" in out, out)


def powercut():
    """Pull the plug, with the empty file such a cut can leave behind. An app must run again."""
    here = os.path.dirname(os.path.abspath(__file__))
    ssh("for f in /var/lib/incus/networks/*/dnsmasq.pid; do : > $f; done; sync", root=True)
    subprocess.run(["systemctl", "--user", "kill", "-s", "KILL", "greenvm"], check=True)
    time.sleep(2)
    subprocess.run(["systemctl", "--user", "reset-failed", "greenvm"], capture_output=True)
    subprocess.run(["bash", f"{here}/qemu-boot.sh", "-"], env=dict(os.environ, KEEP="1", CODE=""), check=True, stdout=subprocess.DEVNULL)
    jar.clear()
    if not wait("the dashboard after a power cut", lambda: call("/api/auth/session")[0] > 0, 420):
        return
    ok("signed in", login())
    rc, out, _ = ssh("timeout 200 systemctl is-system-running --wait")
    ok("the start finishes after a power cut", out.strip() == "running", out)
    rc, out, _ = ssh("cat /run/initramfs/fsck.log", root=True)
    ok("the card was checked at startup", rc == 0 and "e2fsck" in out, out)

    def runs():
        return any(a.get("state") == "running" for a in call("/api/apps")[1].get("apps", []))
    if wait("the app after a power cut", runs, 180):
        ok("the app runs again after a power cut", True)


def forward(host, guest):
    with socket.socket(socket.AF_UNIX) as s:
        s.connect(f"{work}/mon")
        s.settimeout(3)
        for line in (f"hostfwd_remove n tcp:127.0.0.1:{host}", f"hostfwd_add n tcp:127.0.0.1:{host}-:{guest}", "info usernet"):
            s.sendall(line.encode() + b"\n")
            time.sleep(1)
        reply = s.recv(65536).decode(errors="replace")
    ok(f"test port {host} leads to {guest}", re.search(rf"127\.0\.0\.1\s+{host}\s+\S+\s+{guest}\b", reply) is not None, reply[-300:])


def answers(port, want):
    """True if the reply from behind the forwarded port holds this text."""
    try:
        with socket.create_connection(("127.0.0.1", port), 5) as s:
            s.settimeout(8)
            s.sendall(b"GET / HTTP/1.0\r\n\r\n")
            return want in s.recv(64)
    except OSError:
        return False


def firewall():
    # The same small server on a closed port and on an app port that is allowed.
    login()
    call("/api/settings/ssh", {"enabled": True})
    wait("SSH", lambda: ssh("true")[0] == 0, 120)
    for port in (7777, 8096):
        ssh(f"systemd-run -q --collect --unit=fw{port} systemd-socket-activate -a -l {port} --inetd /bin/echo hello", root=True)
        forward(port + 10000, port)
    time.sleep(3)
    inside = ssh("for p in 7777 8096; do curl -s --http0.9 -m 8 http://127.0.0.1:$p/; done")[1]
    ok("both test servers run", inside.count("hello") == 2, inside)
    ok("allowed app port answers from outside", answers(18096, b"hello"))
    ok("other port is blocked from outside", not answers(17777, b"hello"))
    # Proof that only the firewall blocked it: open the port, look again, load the shipped rules back.
    ssh("nft insert rule inet jeneros input tcp dport 7777 accept", root=True)
    ok("the same port answers once opened", answers(17777, b"hello"))
    ssh("systemctl restart jeneros-firewall", root=True)
    ok("shipped rules block it again", not answers(17777, b"hello"))
    ssh("systemctl stop fw7777 fw8096", root=True)


def app(name="notes", port=5230):
    if not login():
        return ok("signed in", False)

    drops = []

    def state():
        while True:
            try:
                a = call("/api/apps")[1]
                break
            except OSError as e:
                drops.append(f"{time.strftime('%T')} {e}")
                if len(drops) > 5:
                    raise
                time.sleep(2)
        return next((x for x in a["apps"] if x["id"] == name), {}), a["progress"]
    status, reply = call(f"/api/apps/{name}/install", method="POST")
    if not ok("app install starts", status == 202, f"{status} {reply}"):
        return
    seen, start = "", time.time()
    while time.time() - start < 1500:
        time.sleep(5)
        a, p = state()
        line = f"{p['stage']} {p['percent']}% {p['message']} {a.get('state', '')} {a.get('message', '')}"
        if line != seen:
            print(f"  {time.time() - start:.0f}s {line}", flush=True)
            seen = line
        if a.get("state") == "running" or p["stage"] in ("failed", "error") or a.get("state") in ("failed", "error"):
            break
    if not ok("app runs", a.get("state") == "running", seen):
        print(ssh("journalctl -b -u 'jeneros*' -u 'incus*' --no-pager -o cat | tail -40", root=True)[1])
        return
    forward(15230, port)
    wait("the app page", lambda: answers(15230, b" 200 "), 180)
    ok("app page opens from outside", answers(15230, b" 200 "))
    for action, want in (("stop", "stopped"), ("start", "running")):
        call(f"/api/apps/{name}/{action}", method="POST")
        wait(f"{action}", lambda: state()[0].get("state") == want, 240)
        ok(f"app {action} works", state()[0].get("state") == want)
    ok("dashboard never dropped a connection", not drops, "; ".join(drops))
    print("  mem:", ssh("free -m | awk '/Mem:/{print $3\"/\"$2\" MB used\"}'")[1].strip())


def blank():
    """After a first boot with an empty code: power off, then read the card."""
    ok("setup is open", call("/api/setup")[1].get("cardSetup") is True)
    end = time.time() + 180
    while subprocess.run(["systemctl", "--user", "-q", "is-active", "greenvm"]).returncode == 0 and time.time() < end:
        try:  # press again now and then: early in a boot nothing listens to the power button yet
            with socket.socket(socket.AF_UNIX) as s:
                s.connect(f"{work}/mon")
                s.sendall(b"system_powerdown\n")
                time.sleep(10)
        except OSError:
            time.sleep(2)
    text = subprocess.run(["mtype", "-i", f"{work}/sd.raw@@16M", "::/JENEROS-SETUP.txt"], capture_output=True, text=True).stdout
    ok("Green shut down and wrote a six-digit code", time.time() < end and re.search(r"^code=\d{6}\r?$", text, re.M) is not None)


wait("the dashboard", lambda: call("/api/auth/session")[0] > 0)
for step in steps:
    print(f"== {step}", flush=True)
    {"setup": setup, "check": check, "reboot": reboot, "power": power, "powercut": powercut, "shutdown": lambda: power("shutdown"), "firewall": firewall, "app": app, "blank": blank}[step]()
print(f"\n{len(bad)} failed" + "".join("\n  - " + b for b in bad))
sys.exit(bool(bad))
