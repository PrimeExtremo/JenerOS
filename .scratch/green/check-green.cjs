const assert = require('node:assert/strict');
const fs = require('node:fs');
const {spawnSync} = require('node:child_process');
const read = file => fs.readFileSync('[OS]/' + file, 'utf8');
for (const file of ['build.sh', 'mkosi.postinst.chroot', 'green/build.sh', 'green/pack.sh', 'green/finish', 'green/green-card', 'green/verity-hook', 'green/mount-usr', 'green/green-slot']) {
  assert.ok(!read(file).includes('\r'), file);
  const check = spawnSync('bash', ['-n', '[OS]/' + file], {encoding:'utf8'});
  assert.equal(check.status, 0, check.stderr);
}
const config = read('green/mkosi.conf');
assert.match(config, /Architecture=arm64/);
assert.match(config, /Autologin=no/);
assert.doesNotMatch(config, /plymouth|cage|cog\b|systemd-boot|amd64/);
const build = read('build.sh');
assert.match(build, /BOARD:-pc/);
assert.match(build, /update.board=green/);
assert.match(build, /green\/build.sh"[^\n]+\n    exit 0\nfi\nfor f in .*sysupdate/);
const pack = read('green/pack.sh');
assert.match(pack, /^root_mib=4496$/m);
const partitions = [...pack.replace('$((root_mib * 2048))', String(4496 * 2048)).matchAll(/^start=(\d+), size=(\d+)MiB/gm)];
let offset = 16;
assert.equal(partitions.length, 4);
for (const [,start,size] of partitions) {
  assert.equal(+start, offset * 2048);
  offset += +size;
}
assert.equal(offset + 1, 6033);
assert.match(pack, /bs=512 seek=64/);
// The two-copy test layout is opt-in, and its start counter has one fixed place.
const bootScript = read('green/boot.cmd'), slot = read('green/green-slot');
assert.match(read('green/build.sh'), /if \[\[ \$\{GREEN_AB:-\} == 1 \]\]; then/);
assert.equal(0x8c8000, 9207808);
for (const text of [slot, pack]) assert.match(text, /9207808/);
assert.equal([...bootScript.matchAll(/\b8c8000 1\b/g)].length, 3);
assert.doesNotMatch(bootScript, /^[^#\n]*(setexpr|saveenv)/m, 'the U-Boot on the Green lacks these');
assert.ok(slot.indexOf('state "$good" none 0 #') < slot.indexOf('of="$usr"'), 'cancel old starts before overwriting a copy');
assert.ok(slot.indexOf('state "$good" "$other" 2') > slot.indexOf('cmp "$src/$f"'), 'offer a copy only after checking it');
assert.match(pack, /append gpt console=ttyS2,1500000n8 .* green\.usrhash=/);
// Nobody can answer a prompt on a box without a screen: repair the card, and restart after a crash.
assert.match(pack, /append gpt .* fsck\.repair=yes panic=10$/m);
for (const file of ['green/finish', 'green-debian/finish']) {
  const text = read(file);
  assert.ok(text.indexOf('FSTYPE=ext4') > 0 && text.indexOf('FSTYPE=ext4') < text.search(/^(mkinitramfs|update-initramfs) /m), file);
}
assert.match(read('green/mount-usr'), /in green\.usrhash=\*\)/);
assert.match(read('green/mount-usr'), /veritysetup open/);
assert.match(read('green/build.sh'), /fdtput -d green.dtb \/mmc@fe2b0000 sd-uhs-sdr104/);
const finish = read('green/finish');
assert.doesNotMatch(finish, /green-code|ttyS2/);
assert.match(finish, /ConditionPathExists=!\/var\/lib\/jeneros\/setup-done/);
assert.match(finish, /ExecStopPost=.*green-card@clear.service/);
assert.match(finish, /SupplementaryGroups=jeneros-card/);
const unit = read('green/green-card@.service');
for (const setting of ['Before=jenerd.service', 'Type=oneshot', 'PrivateMounts=yes', 'ProtectSystem=strict', 'NoNewPrivileges=yes']) assert.ok(unit.includes(setting));
const card = read('green/green-card');
assert.doesNotMatch(card, /mmcblk0|eval |source /);
for (const part of ['findmnt', 'nosuid,nodev,noexec', 'ro,$opts', 'remount,rw', 'umount', '/dev/urandom', 'chmod 0440']) assert.ok(card.includes(part));
assert.match(pack, /template > boot\/JENEROS-SETUP.txt/);
assert.match(read('green/mount-usr'), /exit 0\s*$/);
const ab = finish.split('if [ -f /usr/lib/jeneros/green-slot ]; then')[1].split('\nfi')[0];
assert.match(ab, /Requires=green-slot\.service\\nAfter=green-slot\.service.*incus\.service\.d/);
assert.match(ab, /flock -w 15 \/usr\/lib\/jeneros\/green-slot .*card-setup %%i.*green-card@\.service\.d/);
assert.match(slot, /exec 8<\/usr\/lib\/jeneros\/green-slot/);
const copies = read('green/qemu-copies.py');
assert.match(copies, /new != "\$old" && \$new =~ \^0\{64\}\$/);
assert.match(copies, /if ok\("changed the checksum", changed.returncode == 0[\s\S]*?r = install\(\)[\s\S]*?r.returncode == 1 and\s+"veritysetup verify failed" in r.stderr.splitlines\(\)/);
const slots = spawnSync('bash', ['.scratch/green/slot-test.sh'], {encoding:'utf8'});
assert.equal(slots.status, 0, slots.stdout + slots.stderr);
process.stdout.write(slots.stdout);
const parser = spawnSync('bash', ['.scratch/green/card-test.sh'], {encoding:'utf8'});
assert.equal(parser.status, 0, parser.stderr);
assert.ok(fs.readFileSync('[DASHBOARD]/setup.js', 'utf8').includes('in JENEROS-SETUP.txt on the microSD card'));
console.log('Green shell syntax, board selection, package and layout checks passed.');
const hook = read('green/verity-hook');
for (const pkg of ['dmsetup', 'dosfstools', 'e2fsprogs']) assert.ok(config.split('\n').some(line => line.trim() === pkg));
for (const rule of ['55-dm.rules', '95-dm-notify.rules', '60-persistent-storage-dm.rules']) assert.ok(hook.includes(rule));
assert.match(hook, /copy_exec .*\/sbin\/dmsetup/);
const modules = hook.slice(hook.indexOf('for module in'));
function simulateHook(missing) {
  return spawnSync('bash', ['-se'], {encoding:'utf8', input: `
version=test
modinfo() { [[ $1 == -k && $2 == test && $3 != "${missing}" ]]; }
force_load() { echo "force $1"; }
manual_add_modules() { echo "add $1"; }
${modules}`});
}
const run = simulateHook('');
assert.equal(run.status, 0, run.stderr);
assert.deepEqual(run.stdout.match(/^force .+$/gm), ['force dm_verity']);
for (const mod of 'dm_mod sha256-arm64 mmc_block i2c-rk3x rk808-regulator fixed io-domain dw_mmc dw_mmc-rockchip phy-rockchip-naneng-combphy vfat nls_cp437 nls_ascii sdhci-pci'.split(' ')) {
  assert.ok(run.stdout.split('\n').includes('add ' + mod), mod);
}
assert.equal(simulateHook('rk808-regulator').status, 1);
assert.match(finish, /systemd-growfs-root\.service\.d/);
assert.match(finish, /After=systemd-repart.service/);
assert.match(finish, /multi-user.target.wants\/green-card@clear.service/);
assert.match(card, /note \| cmp -s[\s\S]*write=no[\s\S]*remount,rw/);
assert.ok(card.includes('rm -f -- "$tmp"'));
assert.match(card, /sync -f "\$tmp"[\s\S]*mv -fT "\$tmp" "\$file"[\s\S]*sync -f "\$file"/);
assert.doesNotMatch(read('green/build.sh'), /fakeroot/);
assert.match(pack, /EUID == 0/);
assert.match(pack, /touch usr\/lib\/clock-epoch[\s\S]*mkfs.ext4[\s\S]*debugfs .*ea_list .*security\.capability/);
assert.match(pack, /mkfs.vfat -F 32 -n JENEROS/);
const js = fs.readFileSync('[DASHBOARD]/setup.js', 'utf8');
const from = js.indexOf('const url = new URL(location.href)');
const scrub = js.slice(from, js.indexOf("$('codeField').hidden = false", from));
let cleaned;
new Function('location', 'history', scrub)({href:'https://green/setup?code=123456&keep=y&code=12#next'},
  {replaceState: (_, title, url) => { cleaned = url.href; }});
assert.equal(cleaned, 'https://green/setup?keep=y#next');
const handler = js.slice(js.indexOf('if (!res.ok)', js.indexOf("method: 'POST'")), js.indexOf('// Release form-held'));
const check403 = new Function('error', `return (async () => {
  const info = {cardSetup:true}, res = {status:403, json:async () => ({error})};
  let step=1, busy=true, submitted=false;
  const done = () => {step=2};
  try { ${handler} } catch (e) { if (e.message !== error) throw e; }
  finally { assertStep(step); }
  function assertStep(value) { if (value !== (error === 'wrong' ? 0 : 2)) throw Error(error); }
})()`);
const doneMessage = fs.readFileSync('[CORE]/internal/setup/setup.go','utf8').match(/var ErrDone = errors.new\("([^"]+)"/i)[1];
Promise.all([check403('wrong'), check403(doneMessage)]).then(() => console.log('Green setup response checks passed.'));
