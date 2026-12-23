// Files window and the ASCII models, with sample folders and no real disk.
const fs = require('node:fs'), vm = require('node:vm');
const assert = require('node:assert/strict');
const read = p => fs.readFileSync(p, 'utf8');
const unit = '[OS]/mkosi.extra/usr/lib/systemd/system/';
assert.match(read(unit + 'jenerd.service'), /^Wants=jeneros-files\.socket$/m);
assert.match(read(unit + 'jeneros-files.socket'), /^SocketMode=0660$/m);
assert.match(read(unit + 'jeneros-files.service'), /^User=jeneros-files$/m);
assert.match(read(unit + 'jeneros-files.service'), /^CapabilityBoundingSet=$/m);
assert.match(read(unit + 'jeneros-files.service'), /^PrivateNetwork=yes$/m);

// Every model must draw something from every side it turns to, and stay inside its frame.
const context = vm.createContext({ window: {}, matchMedia: () => ({ matches: true }), document: { documentElement: { dataset: {}, classList: { contains: () => false } }, readyState: 'loading', addEventListener() {} } });
vm.runInContext(read('[DASHBOARD]/models.js'), context);
const { names, model, render } = context.window.JenerModels;
assert.ok(names.length >= 8);
for (const name of names) for (const turn of [-1.3, -.55, 0, .2]) {
  const n = 48, { lum, glow } = render(model(name), turn, n, n, 1);
  const on = [...lum].filter(v => v >= 0).length;
  assert.ok(on > n * n * .06 && on < n * n * .8, `${name} at ${turn}: ${on} cells`);
  assert.ok([...lum].every(v => v <= 1), name + ' brightness');
  assert.ok([...glow].some(Boolean), name + ' keeps its orange part in view');
  for (let i = 0; i < n; i++) assert.ok(lum[i] < 0 && lum[i * n] < 0 && lum[i * n + n - 1] < 0, name + ' is cut off');
}
process.env.JENER_UI_FIXTURE = 'files';
require('../setup/check-welcome-browser.cjs');
