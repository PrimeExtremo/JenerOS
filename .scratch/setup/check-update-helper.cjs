// Run a rewritten copy of the update and health helpers with fake commands.
const fs = require('fs'), path = require('path'), assert = require('assert/strict');
const { spawnSync } = require('child_process');
const base = path.resolve('.scratch/setup/fixtures-update');
const rel = p => path.relative(process.cwd(), p).replace(/\\/g, '/');
const helper = name => fs.readFileSync('[OS]/mkosi.extra/usr/lib/jeneros/' + name, 'utf8');

function run(name, script, args, mocks) {
  const dir = path.join(base, name);
  for (const d of ['bin', 'run', 'status', 'esp']) fs.mkdirSync(path.join(dir, d), { recursive: true });
  for (const f of ['update.request', 'check.request']) fs.writeFileSync(path.join(dir, 'run', f), '');
  const all = { flock: 'exit 0', systemctl: 'echo "$*" >> "$LOG"', curl: 'echo 200', sleep: 'exit 0', sysupdate: 'case $1 in check-new) echo 9.9.9;; esac', bless: 'echo "$*" >> "$LOG"; echo indeterminate', ...mocks };
  for (const [k, v] of Object.entries(all)) fs.writeFileSync(path.join(dir, 'bin', k), '#!/bin/sh\n' + v + '\n', { mode: 0o755 });
  const text = `PATH='${rel(path.join(dir, 'bin'))}':"$PATH"\nLOG='${rel(path.join(dir, 'log'))}'\nexport PATH LOG\n: > "$LOG"\n` + helper(script)
    .replaceAll('/usr/lib/systemd/systemd-sysupdate', rel(path.join(dir, 'bin/sysupdate')))
    .replaceAll('/usr/lib/systemd/systemd-bless-boot', rel(path.join(dir, 'bin/bless')))
    .replaceAll('/run/jeneros-update', rel(path.join(dir, 'status')))
    .replaceAll('/run/jeneros/', rel(path.join(dir, 'run')) + '/')
    .replaceAll('/boot/EFI/Linux/', rel(path.join(dir, 'esp')) + '/');
  fs.writeFileSync(path.join(dir, 'helper.sh'), text);
  const r = spawnSync('sh', [rel(path.join(dir, 'helper.sh')), ...args], { encoding: 'utf8', timeout: 20000 });
  const json = f => { try { return JSON.parse(fs.readFileSync(path.join(dir, 'status', f), 'utf8')); } catch { return {}; } };
  return { code: r.status, out: r.stdout + r.stderr, status: json('status.json'), available: json('available.json'), log: fs.readFileSync(path.join(dir, 'log'), 'utf8'),
    left: fs.readdirSync(path.join(dir, 'run')) };
}

try {
  let r = run('good', 'update', ['apply'], {});
  assert.equal(r.status.state, 'rebooting', r.out);
  assert.equal(r.log.trim(), 'reboot');
  assert.ok(!r.left.includes('update.request'));

  // Pressing Update while a check runs waits for it instead of dropping the press.
  r = run('busy-short', 'update', ['apply'], { flock: 'case " $* " in *" -w "*) exit 0;; esac\nexit 1' });
  assert.equal(r.status.state, 'rebooting', 'the update request was dropped');
  r = run('busy-long', 'update', ['apply'], { flock: 'exit 1' });
  assert.equal(r.status.state, 'failed', 'a dropped update must be reported');
  assert.ok(!r.left.includes('update.request'));

  r = run('no-reboot', 'update', ['apply'], { systemctl: 'exit 1' });
  assert.equal(r.status.state, 'failed', 'a failed restart must not block later updates');
  r = run('stopped', 'update', ['apply'], { sysupdate: 'case $1 in check-new) echo 9.9.9;; update) kill -TERM $PPID; exit 1;; esac' });
  assert.equal(r.status.state, 'failed', 'an interrupted install must not look busy forever');

  // The server answers but its files cannot be trusted: say so.
  r = run('unverified', 'update', ['check'], { sysupdate: 'exit 1' });
  assert.equal(r.available.reason, 'unverified');
  r = run('offline', 'update', ['check'], { sysupdate: 'exit 1', curl: 'echo 000' });
  assert.equal(r.available.reason, undefined);
  assert.ok(r.available.error);

  r = run('healthy', 'health-check', [], { curl: 'exit 0' });
  assert.equal(r.code, 0);
  r = run('no-page', 'health-check', [], { curl: 'case "$*" in */api/system*) exit 0;; esac\nexit 22' });
  assert.notEqual(r.code, 0, 'a dashboard without its pages must not count as healthy');
  assert.match(r.log, /bad/);
  assert.match(r.log, /reboot/);
  console.log('Update and health helpers report every failure and can be retried.');
} finally {
  if (path.basename(base) === 'fixtures-update') fs.rmSync(base, { recursive: true, force: true });
}
