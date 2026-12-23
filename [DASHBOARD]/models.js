// Small 3D models drawn live as ASCII, dots or pixels, and the pixel sky behind them.
// Usage: <canvas data-model="house" aria-hidden="true"></canvas>
// No images and no libraries: every model is a few flat faces, lit and drawn in a low grid.
(() => {
  'use strict';
  const RAMP = ' .:-=+*#%@';
  const BAYER = [0, 8, 2, 10, 12, 4, 14, 6, 3, 11, 1, 9, 15, 7, 13, 5];
  const reduce = matchMedia('(prefers-reduced-motion: reduce)');
  // The box's own screen is drawn without a graphics chip, so it gets still pictures.
  const calm = () => reduce.matches || document.documentElement.classList.contains('box-local');
  const light = () => document.documentElement.dataset.theme === 'light';

  // ---------- shapes: a face is { p: [[x, y, z], ...], glow, part } ----------
  // Neighbouring cells of different parts get a dark seam; a round side is one part.
  let parts = 0;
  const move = (faces, x, y, z) => faces.map(f => ({ ...f, p: f.p.map(q => [q[0] + x, q[1] + y, q[2] + z]) }));
  const tilt = (faces, a) => faces.map(f => ({ ...f, p: f.p.map(([x, y, z]) => [x, y * Math.cos(a) - z * Math.sin(a), y * Math.sin(a) + z * Math.cos(a)]) }));
  const lay = faces => faces.map(f => ({ ...f, p: f.p.map(([x, y, z]) => [x, -z, y]) }));
  // Any flat outline, pushed back to a depth. Outlines run counter-clockwise.
  function extrude(outline, depth, glow) {
    const d = depth / 2, area = outline.reduce((s, [x, y], i) => { const [u, v] = outline[(i + 1) % outline.length]; return s + x * v - u * y; }, 0);
    const o = area < 0 ? [...outline].reverse() : outline, round = o.length > 13 ? ++parts : 0;
    return [
      { p: o.map(([x, y]) => [x, y, d]), glow, part: ++parts },
      { p: [...o].reverse().map(([x, y]) => [x, y, -d]), glow, part: ++parts },
      ...o.map(([x, y], i) => { const [u, v] = o[(i + 1) % o.length]; return { p: [[x, y, d], [x, y, -d], [u, v, -d], [u, v, d]], glow, part: round || ++parts }; }),
    ];
  }
  const rect = (w, h) => [[-w / 2, -h / 2], [w / 2, -h / 2], [w / 2, h / 2], [-w / 2, h / 2]];
  const box = (w, h, d, glow) => extrude(rect(w, h), d, glow);
  const circle = (r, n) => Array.from({ length: n }, (_, i) => [r * Math.cos(i / n * 2 * Math.PI), r * Math.sin(i / n * 2 * Math.PI)]);
  // Spin a profile [[radius, height], ...] from bottom to top around the middle.
  function lathe(profile, n, glow) {
    const faces = [], part = ++parts, at = (r, y, i) => [r * Math.sin(i / n * 2 * Math.PI), y, r * Math.cos(i / n * 2 * Math.PI)];
    for (let k = 0; k + 1 < profile.length; k++) for (let i = 0; i < n; i++) {
      const [r, y] = profile[k], [s, z] = profile[k + 1];
      const p = [at(r, y, i), at(r, y, i + 1), at(s, z, i + 1), at(s, z, i)];
      faces.push({ p: r < .001 ? [p[0], p[2], p[3]] : s < .001 ? [p[0], p[1], p[2]] : p, glow, part });
    }
    return faces;
  }
  const arc = (r, from, to, n) => Array.from({ length: n + 1 }, (_, i) => { const a = from + (to - from) * i / n; return [r * Math.cos(a), r * Math.sin(a)]; });
  const ball = (r, n = 18, glow) => lathe(Array.from({ length: 11 }, (_, i) => [r * Math.sin(i / 10 * Math.PI), -r * Math.cos(i / 10 * Math.PI)]), n, glow);
  const band = (r, w, from, to, n, depth, glow) => extrude([...arc(r, from, to, n), ...arc(r - w, to, from, n)], depth, glow);

  const MODELS = {
    // The JenerOS mark, from logo.svg.
    j: () => {
      const at = ([x, y]) => [(x - 256) / 200, (256 - y) / 200];
      return [
        ...extrude([[128, 80], [416, 80], [416, 336], [320, 432], [96, 432], [96, 272], [192, 272], [192, 336], [280, 336], [320, 296], [320, 176], [128, 176]].map(at), .5),
        ...extrude([[144, 208], [176, 208], [176, 240], [144, 240]].map(at), .5, 1),
      ];
    },
    house: () => [
      ...move(box(1.7, 1.05, 1.3), 0, -.45, 0),
      ...move(extrude([[-1.12, 0], [1.12, 0], [0, .95]], 1.55), 0, .08, 0),
      ...move(box(.24, .6, .24), .52, .72, -.25),
      ...move(box(.36, .66, .06, 1), 0, -.645, .66),
      ...move(box(.32, .3, .06, 1), -.55, -.36, .66), ...move(box(.32, .3, .06, 1), .55, -.36, .66),
      ...move(box(.06, .3, .4, 1), .86, -.36, 0), ...move(box(.06, .3, .4, 1), -.86, -.36, 0),
      ...move(box(2.5, .1, 2), 0, -1.03, 0),
    ],
    disk: () => [
      ...box(1.55, 2.1, .3),
      ...move(extrude(circle(.68, 30), .08), 0, .28, .19), ...move(extrude(circle(.2, 16), .1, 1), 0, .28, .27),
      ...move(extrude([[-.09, -.08], [.09, -.08], [.05, .85], [-.05, .85]], .08), .45, -.62, .28),
      ...move(extrude(circle(.17, 14), .12), .45, -.62, .24), ...move(box(.55, .12, .06, 1), -.38, -.84, .17),
    ],
    folder: () => [
      ...extrude([[-1.15, -.8], [1.15, -.8], [1.15, .62], [-.1, .62], [-.3, .85], [-1.15, .85]], .12),
      ...move(box(1.8, 1.2, .05, 1), .05, .1, .14),
      ...move(tilt(move(extrude([[-1.2, 0], [1.2, 0], [1.12, 1.2], [-1.12, 1.2]], .1), 0, 0, 0), .22), 0, -.8, .24),
    ],
    apps: () => {
      const out = [];
      for (let x = 0; x < 2; x++) for (let y = 0; y < 2; y++) for (let z = 0; z < 2; z++) if (x + y < 2) out.push(...move(box(.84, .84, .84), (x - .5) * .98, (y - .5) * .98, (z - .5) * .98));
      return [...out, ...move(box(.62, .62, .62, 1), .62, .82, .2)];
    },
    globe: () => [
      ...ball(.82), ...tilt(lay(band(1.3, .1, 0, 2 * Math.PI, 36, .06)), .35), ...move(ball(.16, 10, 1), 1.1, .42, .3),
    ],
    person: () => [
      ...move(lathe([[0, -.55], [.2, -.52], [.38, -.3], [.46, .02], [.44, .3], [.3, .52], [0, .6]], 18), 0, .55, 0),
      ...lathe([[0, -1.15], [.55, -1.15], [.62, -1.05], [.5, -.95], [1, -.72], [1, -.5], [.7, -.28], [.26, -.14], [.2, .1]], 18),
      ...move(box(.5, .12, .08, 1), 0, -.72, .98),
    ],
    power: () => [...band(1, .24, Math.PI * .68, Math.PI * 2.32, 30, .36), ...move(box(.24, 1, .36, 1), 0, .62, 0)],
    photo: () => [
      ...box(2.2, 1.7, .16), ...move(box(1.9, 1.4, .06), 0, 0, .1),
      ...move(extrude([[-.95, 0], [.45, 0], [-.3, .85]], .08), 0, -.68, .2), ...move(extrude([[-.6, 0], [.75, 0], [.15, .6]], .1), .2, -.68, .26),
      ...move(extrude(circle(.17, 16), .08, 1), .55, .34, .2),
    ],
  };
  const built = {};
  const model = name => built[name] ||= (MODELS[name] || MODELS.j)();

  // ---------- light and depth ----------
  // Returns brightness 0..1 per cell (-1 is empty) and which cells glow.
  function render(faces, turn, cols, rows, wide) {
    const lum = new Float32Array(cols * rows).fill(-1), glow = new Uint8Array(cols * rows), part = new Uint16Array(cols * rows), depth = new Float32Array(cols * rows).fill(1e9);
    const [sy, cy] = [Math.sin(turn), Math.cos(turn)], [sx, cx] = [Math.sin(.3), Math.cos(.3)], far = 6, zoom = rows * 1.82;
    for (const face of faces) {
      const p = face.p.map(([x, y, z]) => { const a = x * cy + z * sy, b = z * cy - x * sy; return [a, y * cx - b * sx, far - (y * sx + b * cx)]; });
      // Newell's sum over every edge, because the first corner may point inwards.
      let nx = 0, ny = 0, nz = 0;
      p.forEach(([x, y, z], i) => { const [u, v, w] = p[(i + 1) % p.length]; nx += (y - v) * (z + w); ny += (z - w) * (x + u); nz += (x - u) * (y + v); });
      const a = p[0];
      const len = Math.hypot(nx, ny, nz); if (len < 1e-9) continue;
      // z points away from the eye here, so the winding is mirrored.
      nx /= -len; ny /= -len; nz /= -len;
      const d = nx * a[0] + ny * a[1] + nz * a[2];
      if (d >= 0) continue;
      const s = p.map(q => [cols / 2 + q[0] / q[2] * zoom * wide, rows / 2 - q[1] / q[2] * zoom]);
      const top = Math.max(0, Math.floor(Math.min(...s.map(q => q[1])))), end = Math.min(rows - 1, Math.ceil(Math.max(...s.map(q => q[1]))));
      for (let y = top; y <= end; y++) {
        const line = y + .5, cuts = [];
        for (let i = 0; i < s.length; i++) {
          const [x0, y0] = s[i], [x1, y1] = s[(i + 1) % s.length];
          if ((y0 <= line) !== (y1 <= line)) cuts.push(x0 + (line - y0) / (y1 - y0) * (x1 - x0));
        }
        cuts.sort((m, n) => m - n);
        for (let k = 0; k + 1 < cuts.length; k += 2) for (let x = Math.max(0, Math.ceil(cuts[k] - .5)); x <= Math.min(cols - 1, cuts[k + 1] - .5); x++) {
          const rx = (x + .5 - cols / 2) / (zoom * wide), ry = (rows / 2 - line) / zoom, z = d / (nx * rx + ny * ry + nz), i = y * cols + x;
          if (z >= depth[i]) continue;
          depth[i] = z;
          // One warm key lamp up on the left, one weak lamp on the right.
          const lx = -2.6 - rx * z, ly = 3 - ry * z, lz = 1.6 - z, l = Math.hypot(lx, ly, lz);
          const mx = 3 - rx * z, my = -.5 - ry * z, mz = 3 - z, m = Math.hypot(mx, my, mz);
          const key = Math.max(0, (nx * lx + ny * ly + nz * lz) / l) ** 1.5 * (22 / (l * l)) ** 1.7, fill = Math.max(0, (nx * mx + ny * my + nz * mz) / m) * .16;
          lum[i] = Math.min(1, .05 + key * .95 + fill); glow[i] = face.glow ? 1 : 0; part[i] = face.part;
          if (face.glow) lum[i] = Math.max(.7, lum[i]);
        }
      }
    }
    for (let y = 0; y < rows; y++) for (let x = 0; x < cols; x++) {
      const i = y * cols + x; if (lum[i] < 0) continue;
      const right = x + 1 < cols ? i + 1 : i, under = y + 1 < rows ? i + cols : i;
      if ((part[right] !== part[i] && lum[right] >= 0) || (part[under] !== part[i] && lum[under] >= 0)) lum[i] *= .3;
      // A little fixed grain, like stone, so flat faces do not turn into stripes.
      else lum[i] = Math.max(0, Math.min(1, lum[i] * (.86 + ((x * 7919 + y * 104729) % 97) / 97 * .28)));
    }
    return { lum, glow };
  }

  // ---------- the three looks ----------
  function paint(ctx, size, faces, turn, look) {
    const bone = light() ? '92,60,38' : '237,230,218', ember = light() ? '185,86,47' : '224,125,88';
    ctx.clearRect(0, 0, size, size);
    if (look === 'ascii') {
      const font = Math.max(7, Math.min(10, size / 40)), high = font * 1.08;
      ctx.font = `${font}px ui-monospace, "Cascadia Mono", Consolas, "DejaVu Sans Mono", monospace`;
      ctx.textBaseline = 'top';
      const step = ctx.measureText('0').width, cols = Math.floor(size / step), rows = Math.floor(size / high), { lum, glow } = render(faces, turn, cols, rows, high / step);
      for (const warm of [0, 1]) {
        ctx.fillStyle = `rgb(${warm ? ember : bone})`;
        for (let y = 0; y < rows; y++) {
          let text = '', any = false;
          for (let x = 0; x < cols; x++) {
            const i = y * cols + x, on = lum[i] >= 0 && glow[i] === warm;
            text += on ? RAMP[Math.min(9, 1 + Math.floor(lum[i] ** .75 * 9))] : ' '; any ||= on;
          }
          if (any) ctx.fillText(text, (size - cols * step) / 2, y * high);
        }
      }
      return;
    }
    const cells = look === 'dots' ? Math.floor(size / 3) : look, cell = size / cells, { lum, glow } = render(faces, turn, cells, cells, 1);
    for (let y = 0; y < cells; y++) for (let x = 0; x < cells; x++) {
      const i = y * cells + x; if (lum[i] < 0) continue;
      if (look === 'dots') { if (lum[i] <= (BAYER[(y & 3) * 4 + (x & 3)] + .5) / 16) continue; ctx.fillStyle = `rgb(${glow[i] ? ember : bone})`; ctx.fillRect(x * cell, y * cell, 2, 2); }
      else { ctx.fillStyle = `rgb(${glow[i] ? ember : bone} / ${(.14 + Math.round(lum[i] * 7) / 7 * .8).toFixed(2)})`.replace(/(\d+),(\d+),(\d+)/, '$1 $2 $3'); const left = Math.round(x * cell), top = Math.round(y * cell); ctx.fillRect(left, top, Math.round((x + 1) * cell) - left, Math.round((y + 1) * cell) - top); }
    }
  }

  // Big pixels, smaller pixels, dots, then ASCII: the way jener.dev art arrives.
  const arrive = (item, now) => { const t = now - item.shown; return t < 160 ? 14 : t < 380 ? 34 : t < 620 ? 'dots' : item.rest; };
  const items = new Set();
  let ticking = false, last = 0;
  const visible = item => item.inView && item.canvas.isConnected && item.canvas.getClientRects().length > 0;
  function draw(item, now) {
    const size = Math.round(item.canvas.clientWidth); if (!size) return;
    const scale = Math.min(2, devicePixelRatio || 1), px = Math.round(size * scale);
    if (item.canvas.width !== px) { item.canvas.width = item.canvas.height = px; }
    item.ctx.setTransform(scale, 0, 0, scale, 0, 0);
    const still = calm() || item.slow, began = performance.now();
    const turn = -.55 + (still ? 0 : Math.sin((now - item.shown) / 5200) * .75);
    paint(item.ctx, size, model(item.canvas.dataset.model), turn, still && !item.slow ? item.rest : arrive(item, now));
    // A slow computer keeps the finished picture instead of a stuttering one.
    if (performance.now() - began > 28 && now - item.shown > 700 && ++item.late > 6) item.slow = true;
    else if (performance.now() - began < 14) item.late = 0; // one busy moment is not a slow computer
    item.done = still && now - item.shown > 650 || calm();
  }
  function tick(now) {
    ticking = false;
    if (document.hidden) return;
    const live = [...items].filter(i => visible(i) && !i.done);
    if (!live.length) return;
    if (now - last >= 80) { last = now; live.forEach(i => draw(i, now)); }
    wake();
  }
  function wake() { if (!ticking && !document.hidden) { ticking = true; requestAnimationFrame(tick); } }
  const again = item => { item.shown = performance.now(); item.done = false; wake(); };
  const seen = typeof IntersectionObserver === 'function' ? new IntersectionObserver(list => list.forEach(e => {
    const item = [...items].find(i => i.canvas === e.target); if (!item) return;
    const was = item.inView; item.inView = e.isIntersecting; if (item.inView && !was) again(item);
  })) : null;
  function mount(canvas) {
    const ctx = canvas.getContext && canvas.getContext('2d'); if (!ctx || [...items].some(i => i.canvas === canvas)) return;
    const item = { canvas, ctx, shown: performance.now(), late: 0, inView: !seen, rest: canvas.dataset.look === 'pixel' ? 26 : 'ascii' };
    items.add(item);
    if (seen) seen.observe(canvas); else wake();
    new MutationObserver(() => again(item)).observe(canvas, { attributes: true, attributeFilter: ['data-model'] });
  }

  // ---------- pixel sky ----------
  function sky(host) {
    const canvas = document.createElement('canvas'), ctx = canvas.getContext && canvas.getContext('2d'); if (!ctx) return;
    canvas.className = 'pixel-sky'; canvas.setAttribute('aria-hidden', 'true'); host.append(canvas);
    let stars = [], w = 0, h = 0, timer = 0;
    // The same sky every time: it should feel like a place, not noise.
    const seed = () => {
      let n = 7; const rnd = () => (n = n * 16807 % 2147483647) / 2147483647;
      w = canvas.width = innerWidth; h = canvas.height = innerHeight;
      stars = Array.from({ length: Math.round(w * h / 9000) }, () => ({ x: Math.floor(rnd() * w / 3) * 3, y: Math.floor(rnd() * h / 3) * 3, s: rnd() < .14 ? 3 : 2, a: .16 + rnd() * .5, t: rnd() * 6.3, v: .4 + rnd() * 1.3, warm: rnd() < .22, g: rnd() < .3 ? '+*·.:✦'[Math.floor(rnd() * 6)] : '' }));
    };
    const paintSky = () => {
      ctx.clearRect(0, 0, w, h); ctx.font = '11px ui-monospace, "Cascadia Mono", Consolas, monospace'; ctx.textAlign = 'center';
      const now = performance.now() / 1000;
      for (const s of stars) {
        ctx.globalAlpha = s.a * (calm() ? .8 : .55 + .45 * Math.sin(s.t + now * s.v)) * (light() ? .7 : 1);
        ctx.fillStyle = s.warm ? '#d97757' : light() ? '#7a5236' : '#ede6da';
        if (s.g) ctx.fillText(s.g, s.x, s.y); else ctx.fillRect(s.x, s.y, s.s, s.s);
      }
      ctx.globalAlpha = 1;
    };
    const run = () => { clearTimeout(timer); if (document.hidden || !canvas.isConnected) return; if (getComputedStyle(canvas).display !== 'none') paintSky(); if (!calm()) timer = setTimeout(run, 160); };
    addEventListener('resize', () => { seed(); run(); }, { passive: true });
    document.addEventListener('visibilitychange', run);
    new MutationObserver(run).observe(document.documentElement, { attributes: true, attributeFilter: ['data-theme', 'data-wallpaper'] });
    seed(); run();
  }

  function start() {
    const wall = document.querySelector('.desktop-wallpaper'); if (wall) sky(wall.parentNode === document.body ? document.body : wall);
    document.querySelectorAll('canvas[data-model]').forEach(mount);
    const redraw = () => items.forEach(i => { i.done = false; }) || wake();
    new MutationObserver(redraw).observe(document.documentElement, { attributes: true, attributeFilter: ['data-theme'] });
    document.addEventListener('visibilitychange', wake); addEventListener('resize', redraw, { passive: true });
    if (reduce.addEventListener) reduce.addEventListener('change', redraw);
  }
  window.JenerModels = { mount, render, model, names: Object.keys(MODELS) };
  if (document.readyState === 'loading') document.addEventListener('DOMContentLoaded', start); else start();
})();
