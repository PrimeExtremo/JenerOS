// Files: the owner's folders on this box. Every action goes through /api/files.
window.JenerFiles = (() => {
  'use strict';
  const esc = v => String(v == null ? '' : v).replace(/[&<>"']/g, c => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[c]));
  const use = id => `<svg class="ui-icon" viewBox="0 0 24 24" aria-hidden="true"><use href="#${id}"/></svg>`;
  const size = n => n >= 1e12 ? `${(n / 1e12).toFixed(1)} TB` : n >= 1e9 ? `${(n / 1e9).toFixed(1)} GB` : n >= 1e6 ? `${(n / 1e6).toFixed(1)} MB` : n >= 1e3 ? `${Math.round(n / 1e3)} KB` : `${n || 0} bytes`;
  const when = v => { const d = new Date(v); return isNaN(d) ? '' : d.toLocaleDateString([], { day: 'numeric', month: 'short', year: 'numeric' }); };
  const join = (a, b) => a ? a + '/' + b : b;
  const query = o => new URLSearchParams(o).toString();
  const content = (path, more) => '/api/files/content?' + query({ place, path, ...more });

  // Pixel icons, drawn from letters: # is the shape, o is the orange part.
  const ART = {
    folder: ['            ', ' ####       ', ' #####      ', ' ########## ', ' #oooooooo# ', ' ########## ', ' ########## ', ' ########## ', ' ########## ', ' ########## ', '            '],
    photo: ['            ', ' ########## ', ' #        # ', ' #     oo # ', ' #     oo # ', ' #  #     # ', ' # ###  # # ', ' ########## ', ' ########## ', ' ########## ', '            '],
    video: ['            ', ' # ###### # ', ' ########## ', ' #  o     # ', ' ## ooo  ## ', ' #  oooo  # ', ' ## ooo  ## ', ' #  o     # ', ' ########## ', ' # ###### # ', '            '],
    music: ['            ', '    ####### ', '    ####### ', '    #     # ', '    #     # ', '    #     # ', '    #   ooo ', '  ooo   ooo ', '  ooo   ooo ', '  ooo       ', '            '],
    text: ['            ', '  ######    ', '  #    ##   ', '  #    ###  ', '  #      #  ', '  # oooo #  ', '  #      #  ', '  # oooo #  ', '  #      #  ', '  ########  ', '            '],
    file: ['            ', '  ######    ', '  #    ##   ', '  #    ###  ', '  #      #  ', '  #      #  ', '  #  oo  #  ', '  #  oo  #  ', '  #      #  ', '  ########  ', '            '],
  };
  const art = name => `<svg class="file-art" viewBox="0 0 12 11" aria-hidden="true" shape-rendering="crispEdges">${ART[name].flatMap((row, y) => [...row.matchAll(/#+|o+/g)].map(m => `<rect x="${m.index}" y="${y}" width="${m[0].length}" height="1"${m[0][0] === 'o' ? ' class="hot"' : ''}/>`)).join('')}</svg>`;
  const KINDS = { photo: /\.(png|jpe?g|gif|webp|avif)$/i, video: /\.(mp4|webm|mov|m4v)$/i, music: /\.(mp3|m4a|ogg|wav|flac)$/i, text: /\.(txt|md|log|csv)$/i, pdf: /\.pdf$/i };
  const type = name => Object.keys(KINDS).find(k => KINDS[k].test(name)) || 'file';
  const icon = e => art(e.kind === 'folder' ? 'folder' : { pdf: 'text' }[type(e.name)] || type(e.name));

  let win, places = [], place = 'home', path = '', entries = [], trash = false, turn = 0, busy = false;
  const queue = []; let active = null, finished = 0;
  const $ = s => win.querySelector(s);

  async function api(url, options) {
    const res = await JenerSession.fetch('/api/files/' + url, options);
    const body = await res.json().catch(() => null);
    if (!res.ok) { const e = new Error(body?.error || 'Something went wrong. Please try again.'); e.status = res.status; throw e; }
    return body;
  }
  const send = (route, body) => api(route, { method: 'POST', headers: { 'X-JenerOS': '1', 'Content-Type': 'application/json' }, body: JSON.stringify(body) });
  function say(text) { $('#filesNotice').textContent = text; $('#filesNotice').hidden = !text; }

  // One small dialog for every question. Resolves to the button's value, or '' when closed.
  function ask({ title, body = '', value, label = 'Name', yes = 'OK', choices, danger }) {
    const d = document.createElement('dialog');
    d.className = 'rollback-dialog files-ask'; d.setAttribute('aria-labelledby', 'filesAskTitle');
    d.innerHTML = `<form method="dialog"><h2 id="filesAskTitle" class="panel-title">${esc(title)}</h2>${body ? `<p class="lede">${esc(body)}</p>` : ''}${value === undefined ? '' : `<label class="files-field">${esc(label)}<input name="answer" value="${esc(value)}" maxlength="255" autocomplete="off" spellcheck="false" required></label>`}<div class="row"><button class="pill" value="" formnovalidate>Cancel</button>${(choices || [[yes, 'yes']]).map(([text, v], i, all) => `<button class="pill ${i === all.length - 1 ? 'pill-accent' : ''} ${danger ? 'is-danger' : ''}" value="${v}">${esc(text)}</button>`).join('')}</div></form>`;
    document.body.append(d);
    return new Promise(resolve => {
      const input = d.querySelector('input');
      // Enter must press the main button, not Cancel, which comes first.
      if (input) input.addEventListener('keydown', e => { if (e.key === 'Enter') { e.preventDefault(); d.querySelector('.pill-accent').click(); } });
      d.addEventListener('close', () => { const v = d.returnValue; d.remove(); resolve(v === 'yes' && input ? input.value.trim() : v); });
      JenerUI.open(d);
      if (input) { input.focus(); const dot = input.value.lastIndexOf('.'); input.setSelectionRange(0, dot > 0 ? dot : input.value.length); }
    });
  }

  function build() {
    if (win) return;
    document.body.insertAdjacentHTML('beforeend', `<dialog class="settings-window files-window" id="filesWindow" aria-labelledby="filesTitle">
  <aside class="settings-sidebar"><div class="settings-brand"><h2 id="filesTitle">Files</h2></div><nav aria-label="Places" id="filesPlaces"></nav></aside>
  <div class="settings-body"><canvas class="panel-model" data-model="folder" aria-hidden="true"></canvas>
    <header class="window-header"><h3 id="filesHere" tabindex="-1">Files</h3><button class="icon-button" data-files="close" aria-label="Close Files">${use('i-close')}</button></header>
    <div class="files-bar"><nav class="files-crumbs" aria-label="Folder path" id="filesCrumbs"></nav><div class="files-actions" id="filesActions"></div><input type="file" id="filesPick" multiple hidden></div>
    <p class="window-feedback" id="filesNotice" role="status" hidden></p>
    <div class="settings-scroll files-scroll" id="filesScroll"><ul class="files-list" id="filesList" aria-label="Files and folders"></ul></div>
    <div class="files-uploads" id="filesUploads" role="status" hidden></div>
    <p class="files-drop" aria-hidden="true">Drop to upload here</p>
  </div></dialog>`);
    win = document.getElementById('filesWindow');
    window.JenerModels?.mount($('.panel-model'));
    window.JenerSheets?.addGrabber(win);
    win.addEventListener('click', onClick);
    // Escape closes an open menu first, also where dialogs are not built in.
    window.addEventListener('cancel', e => { if (e.target === win && $('.file-menu')) { e.preventDefault(); e.stopPropagation(); closeMenu(); } }, true);
    $('#filesPick').addEventListener('change', e => { add([...e.target.files].map(file => ({ file, path: join(path, file.name) }))); e.target.value = ''; });
    let depth = 0; const body = $('.settings-body');
    const files = e => !trash && path && [...(e.dataTransfer?.types || [])].includes('Files');
    body.addEventListener('dragenter', e => { if (files(e)) { e.preventDefault(); depth++; body.classList.add('is-drop'); } });
    body.addEventListener('dragover', e => { if ([...(e.dataTransfer?.types || [])].includes('Files')) e.preventDefault(); });
    body.addEventListener('dragleave', () => { if (depth && !--depth) body.classList.remove('is-drop'); });
    body.addEventListener('drop', async e => {
      e.preventDefault(); depth = 0; body.classList.remove('is-drop');
      if (!files(e)) return say('Open a folder first, then drop your files in it.');
      const into = path, found = [], items = [...e.dataTransfer.items].map(i => i.webkitGetAsEntry?.()).filter(Boolean);
      if (!items.length) return add([...e.dataTransfer.files].map(file => ({ file, path: join(into, file.name) })));
      try { for (const item of items) await walk(item, into, found); add(found); } catch { say('Some of those files could not be read.'); }
    });
    win.addEventListener('close', () => { if (location.hash === '#/files') history.replaceState(null, '', '#/home'); });
    addEventListener('beforeunload', e => { if (active) e.preventDefault(); });
  }
  async function walk(entry, into, found) {
    const at = join(into, entry.name);
    if (entry.isFile) { found.push({ file: await new Promise((ok, no) => entry.file(ok, no)), path: at }); return; }
    found.push({ folder: true, path: at });
    const reader = entry.createReader();
    for (;;) { const some = await new Promise((ok, no) => reader.readEntries(ok, no)); if (!some.length) break; for (const e of some) await walk(e, at, found); }
  }

  // ---------- showing a folder ----------
  const placeName = () => places.find(p => p.id === place)?.name || 'This box';
  function frame() {
    $('#filesPlaces').innerHTML = places.map(p => `<button data-place="${esc(p.id)}" ${!trash && p.id === place ? 'aria-current="page"' : ''}>${use(p.id === 'home' ? 'i-system' : 'i-disk')}<span class="files-place">${esc(p.name)}<small>${size(p.free)} free</small></span></button>`).join('')
      + `<button data-files="trash" ${trash ? 'aria-current="page"' : ''}>${use('i-backup')}Recently deleted</button>`;
    const parts = path ? path.split('/') : [];
    $('#filesHere').textContent = trash ? 'Recently deleted' : parts[parts.length - 1] || placeName();
    $('#filesCrumbs').innerHTML = trash ? `<span>${esc(placeName())}</span>` : [placeName(), ...parts].map((name, i, all) => i === all.length - 1 ? `<span aria-current="page">${esc(name)}</span>` : `<button data-go="${esc(parts.slice(0, i).join('/'))}">${esc(name)}</button>`).join('<i aria-hidden="true">/</i>');
    // The top level holds the four fixed folders, so there is nothing to add there.
    $('#filesActions').innerHTML = trash ? `<button class="pill" data-files="empty" ${entries.length ? '' : 'disabled'}>Delete all forever</button>` : path ? `<button class="pill" data-files="folder">New folder</button><button class="pill pill-accent" data-files="upload">Upload</button>` : '';
    $('.panel-model').dataset.model = /^Photos/.test(path) ? 'photo' : /^Backups/.test(path) ? 'disk' : 'folder';
  }
  const row = (e, i) => `<li class="file-row"><button class="file-open" data-open="${i}">${icon(e)}<span class="file-name">${esc(e.name)}</span><span class="file-meta">${e.kind === 'folder' ? 'Folder' : e.kind === 'other' ? 'Link or special file' : size(e.size)}</span><span class="file-date">${path ? when(e.modified) : ''}</span></button>${path && e.kind !== 'other' ? `<button class="icon-button file-more" data-more="${i}" aria-label="More for ${esc(e.name)}" aria-haspopup="true"><span aria-hidden="true">⋯</span></button>` : ''}</li>`;
  const gone = (e, i) => `<li class="file-row"><span class="file-open">${icon(e)}<span class="file-name">${esc(e.name)}</span><span class="file-meta">From ${esc(e.path.split('/').slice(0, -1).join(' / '))}</span><span class="file-date">${when(e.deleted)}</span></span><button class="pill file-back" data-restore="${i}">Put back</button><button class="icon-button file-more" data-forever="${i}" aria-label="Delete ${esc(e.name)} forever">${use('i-close')}</button></li>`;
  function paint(more) {
    frame();
    $('#filesList').innerHTML = entries.length ? entries.map(trash ? gone : row).join('') : `<li class="files-empty"><canvas data-model="folder" data-look="pixel" aria-hidden="true"></canvas><strong>${trash ? 'Nothing here.' : 'Room for something good.'}</strong><p>${trash ? 'Deleted files wait here until you remove them.' : 'Drop files here, or press Upload.'}</p></li>`;
    const model = $('.files-empty canvas'); if (model) window.JenerModels?.mount(model);
    // The corner model only shows where no row would cover it.
    $('.panel-model').hidden = !entries.length || entries.length > (innerWidth <= 680 ? 4 : 5);
    if (more) $('#filesList').insertAdjacentHTML('beforeend', '<li class="files-empty"><p>Only the first 5000 are shown.</p></li>');
  }
  async function load(keep) {
    const mine = ++turn;
    if (!keep) { say(''); $('#filesList').setAttribute('aria-busy', 'true'); }
    try {
      const [p, list] = await Promise.all([api('places'), trash ? api('trash?' + query({ place })) : api('list?' + query({ place, path }))]);
      if (mine !== turn) return;
      places = p; entries = trash ? list : list.entries;
      paint(list.truncated);
    } catch (e) {
      if (mine !== turn) return;
      say(e.message || 'Could not open this folder.');
      if (!places.length) { places = []; entries = []; frame(); }
      if (e.status === 404 && path) { path = path.split('/').slice(0, -1).join('/'); load(true); }
    } finally { if (mine === turn) $('#filesList').removeAttribute('aria-busy'); }
  }
  function go(to, where = place) { closeMenu(); trash = false; place = where; path = to; load().then(() => { $('#filesScroll').scrollTop = 0; $('#filesHere').focus({ preventScroll: true }); }); }

  // ---------- actions ----------
  async function act(work) {
    if (busy) return; busy = true; say('');
    try { await work(); } catch (e) { say(e.message); } finally { busy = false; }
    await load(true);
  }
  function closeMenu() { win.querySelector('.file-menu')?.remove(); }
  function menu(button, e, i) {
    const open = button.parentNode.querySelector('.file-menu'); closeMenu(); if (open) return;
    button.parentNode.insertAdjacentHTML('beforeend', `<div class="file-menu" role="menu">${e.kind === 'file' ? `<a role="menuitem" href="${esc(content(join(path, e.name), { download: 1 }))}" download>Download</a>` : ''}<button role="menuitem" data-do="rename" data-i="${i}">Rename</button><button role="menuitem" data-do="move" data-i="${i}">Move</button><button role="menuitem" data-do="delete" data-i="${i}">Delete</button></div>`);
    const items = [...button.parentNode.querySelectorAll('[role=menuitem]')]; items[0].focus();
    button.parentNode.querySelector('.file-menu').addEventListener('keydown', ev => {
      const at = items.indexOf(document.activeElement);
      if (ev.key === 'Escape') { ev.preventDefault(); ev.stopPropagation(); closeMenu(); button.focus(); }
      if (ev.key === 'ArrowDown' || ev.key === 'ArrowUp') { ev.preventDefault(); items[(at + (ev.key === 'ArrowDown' ? 1 : -1) + items.length) % items.length].focus(); }
    });
  }
  async function choose(e) {
    // A small folder browser inside the same place.
    let at = path;
    for (;;) {
      const list = (await api('list?' + query({ place, path: at }))).entries.filter(x => x.kind === 'folder' && join(at, x.name) !== join(path, e.name));
      const d = document.createElement('dialog'); d.className = 'rollback-dialog files-ask'; d.setAttribute('aria-label', `Move ${e.name}`);
      d.innerHTML = `<form method="dialog"><h2 class="panel-title">Move ${esc(e.name)}</h2><p class="lede">To: ${esc([placeName(), ...(at ? at.split('/') : [])].join(' / '))}</p><div class="files-pick">${at ? '<button class="pill" value="..">Back</button>' : ''}${list.map(x => `<button class="pill" value="/${esc(x.name)}">${art('folder')}${esc(x.name)}</button>`).join('')}</div><div class="row"><button class="pill" value="">Cancel</button><button class="pill pill-accent" value="here" ${!at || at === path ? 'disabled' : ''}>Move here</button></div></form>`;
      document.body.append(d);
      const v = await new Promise(ok => { d.addEventListener('close', () => { d.remove(); ok(d.returnValue); }); JenerUI.open(d); });
      if (!v) return ''; if (v === 'here') return at;
      at = v === '..' ? at.split('/').slice(0, -1).join('/') : join(at, v.slice(1));
    }
  }
  async function preview(e) {
    const at = join(path, e.name), kind = type(e.name);
    if (kind === 'pdf') { window.open(content(at), '_blank', 'noopener'); return; }
    const d = document.createElement('dialog'); d.className = 'desktop-dialog files-view'; d.setAttribute('aria-label', e.name);
    const src = esc(content(at));
    d.innerHTML = `<header class="window-header"><h2>${esc(e.name)}</h2><button class="icon-button" data-shut aria-label="Close">${use('i-close')}</button></header><div class="files-show">${kind === 'photo' ? `<img src="${src}" alt="${esc(e.name)}">` : kind === 'video' ? `<video src="${src}" controls autoplay playsinline></video>` : kind === 'music' ? `${art('music')}<audio src="${src}" controls autoplay></audio>` : kind === 'text' ? '<pre tabindex="0">Opening…</pre>' : `${art('file')}<p>This kind of file opens on your own device.</p>`}</div><footer class="row"><span class="muted">${size(e.size)}</span><a class="pill pill-accent" href="${esc(content(at, { download: 1 }))}" download>Download</a></footer>`;
    document.body.append(d);
    d.addEventListener('click', ev => { if (ev.target === d || ev.target.closest('[data-shut]')) JenerUI.close(d); });
    d.addEventListener('close', () => { d.querySelectorAll('video,audio').forEach(m => { m.pause(); m.removeAttribute('src'); m.load(); }); d.remove(); });
    d.querySelectorAll('img,video,audio').forEach(m => m.addEventListener('error', () => { d.querySelector('.files-show').innerHTML = `${art('file')}<p>Your browser can't show this one. You can still download it.</p>`; }));
    JenerUI.open(d);
    if (kind === 'text') {
      try { const res = await JenerSession.fetch(content(at), { headers: { Range: 'bytes=0-262143' } }); if (!res.ok) throw Error(); d.querySelector('pre').textContent = await res.text() + (e.size > 262144 ? '\n\n… Download the file to read the rest.' : ''); }
      catch { d.querySelector('pre').textContent = 'This file could not be opened.'; }
    }
  }
  function onClick(event) {
    const hit = s => event.target.closest(s), near = hit('.file-menu, .file-more');
    if (!near) closeMenu();
    if (event.target === win || hit('[data-files="close"]')) return JenerMotion.close(win);
    const to = hit('[data-place]'); if (to) return go('', to.dataset.place);
    const crumb = hit('[data-go]'); if (crumb) return go(crumb.dataset.go);
    const more = hit('[data-more]'); if (more) return menu(more, entries[more.dataset.more], more.dataset.more);
    const open = hit('[data-open]');
    if (open) { const e = entries[open.dataset.open]; if (e.kind === 'folder') go(join(path, e.name)); else if (e.kind === 'file') preview(e); else say('Links and special files stay closed here.'); return; }
    const back = hit('[data-restore]'); if (back) return act(() => send('restore', { place, id: entries[back.dataset.restore].id }));
    const last = hit('[data-forever]');
    if (last) { const e = entries[last.dataset.forever]; return ask({ title: `Delete ${e.name} forever?`, body: 'You cannot get it back.', yes: 'Delete forever', danger: true }).then(v => v && act(() => send('empty', { place, id: e.id }))); }
    const todo = hit('[data-do]');
    if (todo) {
      const e = entries[todo.dataset.i], from = join(path, e.name); closeMenu();
      if (todo.dataset.do === 'delete') return act(() => send('trash', { place, path: from })).then(() => { if ($('#filesNotice').hidden) say(`${e.name} is in Recently deleted.`); });
      if (todo.dataset.do === 'rename') return ask({ title: `Rename ${e.name}`, value: e.name, yes: 'Rename' }).then(v => v && v !== e.name && act(() => send('move', { place, from, to: join(path, v) })));
      return choose(e).then(v => v && act(() => send('move', { place, from, to: join(v, e.name) })), err => say(err.message));
    }
    switch (hit('[data-files]')?.dataset.files) {
      case 'trash': trash = true; load(); return;
      case 'upload': $('#filesPick').click(); return;
      case 'folder': ask({ title: 'New folder', value: 'New folder', yes: 'Create' }).then(v => v && act(() => send('folder', { place, path: join(path, v) }))); return;
      case 'empty': ask({ title: 'Delete everything here forever?', body: `${entries.length} item${entries.length === 1 ? '' : 's'} on ${placeName()}. You cannot get them back.`, yes: 'Delete all', danger: true }).then(v => v && act(() => send('empty', { place }))); return;
      case 'stop': queue.length = 0; active?.abort(); return;
    }
  }

  // ---------- uploads: one at a time, in order ----------
  const other = (name, n) => { const dot = name.lastIndexOf('.'); return dot > 0 ? `${name.slice(0, dot)} (${n})${name.slice(dot)}` : `${name} (${n})`; };
  function add(items) { if (!items.length) return; queue.push(...items.map(i => ({ ...i, place }))); if (!active) next(); }
  function bar(name, part) {
    const box = $('#filesUploads'); box.hidden = false;
    if (!box.firstChild) box.innerHTML = '<div class="files-up"><span></span><progress max="100" aria-label="Upload"></progress></div><button class="pill" data-files="stop">Stop</button>';
    box.querySelector('span').textContent = `Uploading ${name}${queue.length ? ` · ${queue.length} more` : ''}`;
    box.querySelector('progress').value = part;
  }
  function put(item, replace) {
    return new Promise((ok, no) => {
      const x = new XMLHttpRequest(); active = x;
      x.open('PUT', '/api/files/content?' + query({ place: item.place, path: item.path, ...(replace ? { replace: 1 } : {}) }));
      x.setRequestHeader('X-JenerOS', '1'); x.setRequestHeader('Content-Type', 'application/octet-stream');
      let shown = 0;
      x.upload.onprogress = e => { if (Date.now() - shown > 150) { shown = Date.now(); bar(item.file.name, e.total ? e.loaded / e.total * 100 : 0); } };
      x.onload = () => { let body; try { body = JSON.parse(x.responseText); } catch { /* No details. */ } if (x.status < 300) return ok(); if (x.status === 401) location.replace(JenerSession.loginURL()); no(Object.assign(Error(body?.error || 'The upload did not finish. Please try again.'), { status: x.status })); };
      x.onerror = () => no(Error('Your box stopped answering, so the upload did not finish.')); x.onabort = () => no(Object.assign(Error('Upload stopped.'), { stop: true }));
      x.send(item.file);
    });
  }
  async function next() {
    let problem = '', answer = '';
    active = { abort() {} }; finished = 0;
    while (queue.length) {
      const item = queue.shift(), folder = item.path.split('/').slice(0, -1).join('/'), name = item.path.split('/').pop();
      try {
        if (item.folder) { await send('folder', { place: item.place, path: item.path }).catch(e => { if (e.status !== 409) throw e; }); continue; }
        bar(name, 0);
        try { await put(item); } catch (e) {
          if (e.status !== 409) throw e;
          answer = await ask({ title: `${name} is already here`, body: 'Keep both, or replace the one on your box?', choices: [['Replace', 'replace'], ['Keep both', 'both']] });
          if (!answer) continue;
          if (answer === 'replace') await put(item, true);
          else for (let n = 2; ; n++) { try { await put({ ...item, path: join(folder, other(name, n)) }); break; } catch (e2) { if (e2.status !== 409 || n > 99) throw e2; } }
        }
        finished++;
        if (finished % 10 === 0 && win.open && !trash) load(true);
      } catch (e) { problem = e.stop ? e.message : `${name}: ${e.message}`; if (e.stop || !e.status || e.status === 507) queue.length = 0; }
    }
    active = null; $('#filesUploads').hidden = true; $('#filesUploads').textContent = '';
    if (win.open && !trash) await load(true);
    say(problem || (finished ? `${finished} file${finished === 1 ? '' : 's'} uploaded.` : ''));
  }

  function open() {
    build();
    document.querySelectorAll('dialog[open]').forEach(d => { if (d !== win) JenerUI.close(d); });
    JenerMotion.open(win);
    load();
  }
  return { open, add, ask };
})();
