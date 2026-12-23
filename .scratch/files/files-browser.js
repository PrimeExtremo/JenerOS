(async () => {
  const assert = (ok, text) => { if (!ok) throw Error(text); };
  const wait = ms => new Promise(resolve => setTimeout(resolve, ms));
  const $ = s => document.querySelector(s);
  const until = async (fn, what) => { for (let i = 0; i < 300; i++) { if (fn()) return; await wait(10); } throw Error('Timed out: ' + what); };
  const row = name => [...document.querySelectorAll('.file-row')].find(r => r.querySelector('.file-name').textContent === name);
  const press = (name, part) => { const el = row(name)?.querySelector(part); assert(el, `Missing ${part} for ${name}`); el.click(); };
  try {
    await until(() => window.JenerFiles && window.JenerSession, 'scripts');
    if (mode === 'large-text') document.documentElement.style.fontSize = '200%';
    const evil = '<img src=x onerror=alert(1)>.txt';
    const tree = { '': ['Files/', 'Photos/'], Files: ['Taxes/', evil, 'budget.xlsx', 'a-very-long-name-without-any-spaces-that-keeps-going-and-going-until-the-end.pdf'], 'Files/Taxes': [], Photos: [] };
    let bin = [], down = false; const calls = [];
    const up = p => p.split('/').slice(0, -1).join('/'), base = p => p.split('/').pop();
    const reply = (code, body) => new Response(JSON.stringify(body), { status: code });
    const real = JenerSession.fetch.bind(JenerSession);
    JenerSession.fetch = async (url, options = {}) => {
      if (!url.startsWith('/api/files/')) return real(url, options);
      if (down) return reply(503, { error: 'Files is starting. Try again in a moment.' });
      const u = new URL(url, location.origin), what = u.pathname.slice(11), path = u.searchParams.get('path') || '';
      if (options.method === 'POST') {
        assert(options.headers['X-JenerOS'] === '1', 'CSRF header required');
        const o = JSON.parse(options.body); calls.push([what, o]);
        if (what === 'folder') { tree[up(o.path)].push(base(o.path) + '/'); tree[o.path] = []; return reply(201, null); }
        if (what === 'move') { if (tree[up(o.to)].includes(base(o.to))) return reply(409, { error: 'There is already an item with that name.' }); tree[up(o.from)] = tree[up(o.from)].filter(n => n !== base(o.from)); tree[up(o.to)].push(base(o.to)); }
        if (what === 'trash') { tree[up(o.path)] = tree[up(o.path)].filter(n => n !== base(o.path)); bin.push({ id: 'f'.repeat(20), path: o.path, name: base(o.path), kind: 'file', deleted: '2026-12-23T10:00:00Z' }); }
        if (what === 'restore') { bin.forEach(b => tree[up(b.path)].push(b.name)); bin = []; }
        if (what === 'empty') bin = [];
        return reply(200, null);
      }
      if (what === 'places') return reply(200, [{ id: 'home', name: 'This box', free: 5e9, total: 9e9 }, { id: 'pool-family', name: 'family', free: 7e11, total: 1e12 }]);
      if (what === 'trash') return reply(200, bin);
      if (what === 'content') return new Response('Hello <b>there</b>');
      return tree[path] ? reply(200, { entries: tree[path].map(n => ({ name: n.replace('/', ''), kind: n.endsWith('/') ? 'folder' : 'file', size: 1234, modified: '2026-12-23T10:00:00Z' })), truncated: false }) : reply(404, { error: 'That file or folder could not be found.' });
    };
    window.XMLHttpRequest = class {
      constructor() { this.upload = {}; this.headers = {}; }
      open(method, url) { this.url = new URL(url, location.origin); assert(method === 'PUT', 'upload method'); }
      setRequestHeader(k, v) { this.headers[k] = v; }
      abort() { this.stopped = true; this.onabort(); }
      send(file) {
        assert(this.headers['X-JenerOS'] === '1', 'CSRF header on uploads');
        this.upload.onprogress({ loaded: 1, total: 2 });
        setTimeout(() => {
          if (this.stopped) return;
          const path = this.url.searchParams.get('path'), here = tree[up(path)], replace = this.url.searchParams.get('replace');
          calls.push(['put', path, replace, file.size]);
          if (here.includes(base(path)) && !replace) { this.status = 409; this.responseText = '{"error":"There is already an item with that name."}'; }
          else { this.status = 201; this.responseText = 'null'; if (!here.includes(base(path))) here.push(base(path)); }
          this.onload();
        }, 30);
      }
    };
    const pick = names => { const d = new DataTransfer(); names.forEach(n => d.items.add(new File(['hi'], n))); $('#filesPick').files = d.files; $('#filesPick').dispatchEvent(new Event('change')); };
    const layout = () => {
      const win = $('#filesWindow').getBoundingClientRect(), scroll = $('#filesScroll');
      assert(win.left >= -1 && win.right <= innerWidth + 1 && win.bottom <= innerHeight + 1, 'window fits');
      assert(scroll.scrollWidth <= scroll.clientWidth + 1, 'rows do not run off sideways');
      for (const b of document.querySelectorAll('.file-open, .file-more')) assert(b.getBoundingClientRect().height >= 43.9, 'touch target');
    };
    const answer = async (text, value) => { await until(() => $('.files-ask'), 'question'); if (value !== undefined) $('.files-ask input').value = value; [...document.querySelectorAll('.files-ask button')].find(b => b.textContent.trim() === text).click(); await until(() => !$('.files-ask'), 'question closed'); };

    $('[data-app="files"]').click(); await until(() => row('Photos'), 'top level'); await wait(450); await Promise.all($('#filesWindow').getAnimations().map(a => a.finished)); layout();
    assert(!$('#filesActions').textContent, 'nothing can be added at the top');
    press('Files', '.file-open'); await until(() => row(evil), 'folder'); layout();
    assert(!$('#filesList img'), 'names are escaped');
    $('[data-files="folder"]').click(); await answer('Create', 'Trips'); await until(() => row('Trips'), 'new folder');
    pick(['one.txt', 'budget.xlsx']); await answer('Keep both'); await until(() => row('budget (2).xlsx') && row('one.txt') && /2 files uploaded/.test($('#filesNotice').textContent), 'uploads');
    pick(['budget.xlsx']); await answer('Replace'); await until(() => /1 file uploaded/.test($('#filesNotice').textContent), 'replace');
    assert(calls.some(c => c[0] === 'put' && c[1] === 'Files/budget.xlsx' && c[2] === '1'), 'replace only after asking');
    pick(['slow.txt', 'never.txt']); $('[data-files="stop"]').click(); await until(() => /stopped/.test($('#filesNotice').textContent), 'stop');
    await wait(60); assert(!row('never.txt') && !row('slow.txt'), 'stop cancels the rest');
    press('one.txt', '.file-more'); assert(document.activeElement.textContent === 'Download' && /download=1/.test(document.activeElement.href), 'menu focus');
    document.activeElement.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true, cancelable: true })); assert(!$('.file-menu') && $('#filesWindow').open, 'Escape closes only the menu');
    press('one.txt', '.file-more'); $('[data-do="rename"]').click(); await answer('Rename', 'budget.xlsx'); await until(() => /already/.test($('#filesNotice').textContent) || row('one.txt'), 'clash');
    assert(row('one.txt'), 'a rename never replaces');
    press('one.txt', '.file-more'); $('[data-do="move"]').click(); await until(() => $('.files-pick'), 'mover'); [...document.querySelectorAll('.files-pick button')].find(b => b.textContent === 'Trips').click(); await until(() => /Trips/.test($('.files-ask .lede')?.textContent), 'folder opened'); await answer('Move here'); await until(() => !row('one.txt'), 'moved');
    assert(tree['Files/Trips'].includes('one.txt'), 'moved into the folder');
    press(evil, '.file-open'); await until(() => /Hello <b>/.test($('.files-view pre')?.textContent), 'text preview'); $('.files-view [data-shut]').click(); await until(() => !$('.files-view'), 'preview closed');
    press('budget.xlsx', '.file-more'); $('[data-do="delete"]').click(); await until(() => !row('budget.xlsx') && /Recently deleted/.test($('#filesNotice').textContent), 'delete');
    $('[data-files="trash"]').click(); await until(() => row('budget.xlsx'), 'bin'); layout(); press('budget.xlsx', '[data-restore]'); await until(() => $('.files-empty'), 'put back'); assert(tree.Files.includes('budget.xlsx'), 'restored');
    $('[data-place="home"]').click(); await until(() => row('Files'), 'home'); down = true; press('Photos', '.file-open'); await until(() => /starting/.test($('#filesNotice').textContent), 'honest error');
    down = false; $('[data-files="close"]').click(); await until(() => !$('#filesWindow').open, 'closed');
    parent.postMessage({ ok: true }, '*');
  } catch (error) { parent.postMessage({ error: error.stack || error.message }, '*'); }
})();
