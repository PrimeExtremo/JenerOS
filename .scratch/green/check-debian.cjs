const assert = require('node:assert/strict');
const fs = require('node:fs');
const {spawnSync} = require('node:child_process');
const dir = '[OS]/green-debian/';
const read = name => fs.readFileSync(dir + name, 'utf8');
for (const file of ['build.sh', 'pack.sh', 'finish', 'green-boot', 'mkosi.conf']) {
  assert.doesNotMatch(read(file), /\r|jeneros|jenerd|verity/i);
  if (file === 'mkosi.conf') continue;
  assert.match(read(file), /^#!\/bin\/bash\nset -euo pipefail/);
  const check = spawnSync('bash', ['-n', dir + file], {encoding:'utf8'});
  assert.equal(check.status, 0, check.stderr);
}
const config = read('mkosi.conf').split(/\s+/);
for (const item of ['Release=trixie', 'Format=tar', 'Architecture=arm64', 'Bootable=no', 'ToolsTree=default',
  'cloud-init', 'linux-image-arm64', 'systemd-repart', 'openssh-server']) assert.ok(config.includes(item), item);
assert.match(read('build.sh'), /fdtput -d green.dtb \/mmc@fe2b0000 sd-uhs-sdr104/);
const finish = read('finish');
const modules = fs.readFileSync('[OS]/green/verity-hook', 'utf8').match(/mmc_block[^;]+/)[0];
for (const mod of [...modules.split(/[\\\s]+/), 'ext4']) assert.ok(finish.split('\n').includes(mod), mod);
for (const item of ['trixie-updates', 'trixie-security', 'After=systemd-repart.service', 'NoCloud, None',
  '/etc/kernel/postinst.d', '/etc/initramfs/post-update.d']) assert.ok(finish.includes(item), item);
const pack = read('pack.sh');
assert.deepEqual([...pack.matchAll(/^start=(\d+), size=(\d+)MiB/gm)].map(m => m.slice(1)),
  [['32768','512'], ['1081344','4096']]);
for (const item of ['bs=512 seek=64', 'LegacyBIOSBootable', 'boot:16 root:528', '-n CIDATA',
  'x-systemd.growfs', 'boot/user-data', 'boot/meta-data', 'users: []', '--xattrs', 'mkfs.ext4 -q -F -d tree'])
  assert.ok(pack.includes(item), item);
const boot = read('green-boot');
assert.match(boot, /append gpt console=ttyS2,1500000n8 root=PARTUUID=\$uuid rootwait rw fsck\.repair=yes panic=10$/m);
assert.match(boot, /Image\.tmp" "\$slot\/Image"[\s\S]*initrd\.tmp" "\$slot\/initrd"[\s\S]*sync -f "\$slot"[\s\S]*entry previous[\s\S]*sync -f "\$conf.tmp"\nmv -fT "\$conf.tmp" "\$conf"/);
console.log('Debian Green shell syntax, image layout and boot checks passed.');
