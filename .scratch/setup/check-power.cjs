// Restart and shut down: the root helper with a fake systemctl, then the dashboard.
const fs = require('node:fs'), os = require('node:os'), path = require('node:path'), vm = require('node:vm');
const assert = require('node:assert/strict');
const { spawnSync } = require('node:child_process');
const L = '[OS]/mkosi.extra/usr/lib/';
const read = p => fs.readFileSync(p, 'utf8');
const bash = process.platform === 'win32' ? 'C:/Program Files/Git/usr/bin/bash.exe' : 'bash';

const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'jeneros-power-'));
try {
  const helper = read(L + 'jeneros/power').replace('/run/jeneros/power.request', 'request');
  assert.ok(helper.includes('REQUEST=request'));
  fs.writeFileSync(path.join(dir, 'power'), helper.replace('set -eu', 'set -eu\nsystemctl() { [ ! -e request ] || exit 9; echo "$1" > called; }').replaceAll('exec systemctl', 'systemctl'));
  const run = body => {
    fs.rmSync(path.join(dir, 'called'), { force: true });
    if (body !== null) fs.writeFileSync(path.join(dir, 'request'), body);
    const r = spawnSync(bash, ['power'], { cwd: dir, encoding: 'utf8', env: { ...process.env, PATH: process.platform === 'win32' ? '/usr/bin' : process.env.PATH } });
    assert.ok(!fs.existsSync(path.join(dir, 'request')), 'the request must be gone before acting');
    const called = path.join(dir, 'called');
    return [r.status === 0, fs.existsSync(called) ? read(called).trim() : ''];
  };
  assert.deepEqual(run('restart'), [true, 'reboot']);
  assert.deepEqual(run('shutdown'), [true, 'poweroff']);
  for (const bad of ['', 'halt', 'restart; id', 'restart\nshutdown', 'x'.repeat(500), null]) assert.deepEqual(run(bad), [false, ''], String(bad).slice(0, 20));
} finally { fs.rmSync(dir, { recursive: true, force: true }); }
assert.match(read(L + 'systemd/system/jeneros-power.path'), /^PathExists=\/run\/jeneros\/power\.request$/m);
assert.match(read('[OS]/mkosi.postinst.chroot'), /^want jeneros-power\.path multi-user\.target\.wants$/m);
if (fs.existsSync('[OS]/green/finish')) assert.doesNotMatch(read('[OS]/green/finish'), /power/, 'Green keeps the power buttons');
assert.doesNotMatch(read('[DASHBOARD]/classic.html'), /local console/);

const element = () => ({ disabled: true, hidden: false, textContent: '', on: {}, addEventListener(n, f) { this.on[n] = f; } });
async function page(answers, reply = { ok: true }) {
  const parts = {}, sent = [], notes = [];
  const dialog = Object.assign(element(), { open: false, returnValue: '', setAttribute() {}, querySelector: id => parts[id] ||= element(), showModal() { this.open = true; } });
  let reloads = 0;
  let now = 0, stalled = false;
  const message = { focused: 0, focus() { this.focused++; }, set textContent(text) { notes.push(text); } };
  const context = vm.createContext({ window: {}, AbortController, Date: { now: () => now }, Promise, Error, Object, clearTimeout,
    setTimeout: (f, ms) => ms === 20000 && stalled ? setImmediate(f) : ms === 2000 ? (now += 2000, setImmediate(f)) : setTimeout(f, 1e6).unref(),
    document: { createElement: () => dialog, body: { append() {} } }, location: { reload() { reloads++; } },
    fetch: async () => { if (!(answers.length ? answers.shift() : true)) throw Error('down'); return { ok: true }; },
    JenerSession: { fetch: async (url, options) => { sent.push([url, options.method, options.headers['X-JenerOS']]); return stalled ? new Promise((_, no) => options.signal.addEventListener('abort', () => no(Error('aborted')))) : reply; } },
    JenerUI: { open: d => d.showModal() } });
  vm.runInContext(read('[DASHBOARD]/power.js'), context);
  const buttons = { restart: element(), shutdown: element() }, recovery = element();
  const power = context.window.JenerPower.bind(buttons, recovery, message);
  const choose = async (kind, value) => { buttons[kind].on.click(); assert.equal(dialog.open, true); dialog.open = false; dialog.returnValue = value; await dialog.on.close(); };
  const settle = async () => { for (let i = 0; i < 400; i++) await new Promise(setImmediate); };
  return { parts, sent, notes, buttons, recovery, power, dialog, choose, settle, message, reloads: () => reloads, stall() { stalled = true; } };
}
(async () => {
  let p = await page([true, false, false, true]);
  p.buttons.restart.on.click(); assert.equal(p.dialog.open, false, 'off until the box has answered');
  p.power.render({ board: 'green' }); assert.equal(p.recovery.hidden, true);
  await p.choose('restart', 'cancel'); assert.equal(p.sent.length, 0);
  await p.choose('restart', 'yes'); assert.deepEqual(p.sent, [['/api/power/restart', 'POST', '1']]);
  assert.equal(p.buttons.shutdown.disabled, true); assert.equal(p.message.focused, 1); await p.dialog.on.close(); assert.equal(p.sent.length, 1);
  await p.settle(); assert.equal(p.reloads(), 1, 'reloads only after the box went away and came back');

  p = await page([true, false, true, false, false, true]); p.power.render({ board: 'green' });
  await p.choose('shutdown', 'yes'); assert.match(p.parts['#powerBody'].textContent, /plug it back in/);
  await p.settle(); assert.match(p.notes.at(-1), /Wait 30 seconds/); assert.equal(p.reloads(), 0);

  p = await page([]); p.power.render({ board: 'pc' }); assert.equal(p.recovery.hidden, false);
  await p.choose('shutdown', 'yes'); assert.match(p.parts['#powerBody'].textContent, /power button/);
  await p.settle(); assert.match(p.notes.at(-1), /didn't shut down/); assert.equal(p.buttons.restart.disabled, false);

  p = await page(Array(200).fill(false)); p.power.render({ board: 'green' });
  await p.choose('restart', 'yes'); await p.settle(); assert.ok(p.notes.some(n => /isn't back yet/.test(n))); assert.equal(p.reloads(), 1);

  p = await page([], { ok: false, json: async () => ({ error: 'Busy' }) }); p.power.render({ board: 'pc' });
  await p.choose('restart', 'yes'); assert.equal(p.notes.at(-1), 'Busy'); assert.equal(p.power.pending, false);
  p = await page([], new Promise(() => {})); p.power.render({ board: 'pc' }); p.stall();
  await p.choose('restart', 'yes'); assert.match(p.notes.at(-1), /didn't answer/); assert.equal(p.buttons.restart.disabled, false, 'a stalled request must not lock the buttons');
  console.log('Power checks passed: helper, one-time request, confirm, cancel, return after restart, shutdown, busy and failure.');
})().catch(err => { console.error(err); process.exitCode = 1; });
