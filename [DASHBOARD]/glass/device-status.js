// Real device readings stay separate from the Glass design's sample widgets.
(() => {
  'use strict';
  const label = document.getElementById('device-status');
  if (!label || !window.JenerSession) return;
  let timer, request, stopped = false;
  const read = async () => {
    if (stopped || document.hidden || request) return;
    const controller = new AbortController();
    request = controller;
    const timeout = setTimeout(() => controller.abort(), 5000);
    try {
      const response = await window.JenerSession.fetch('/api/system', { signal: controller.signal, cache: 'no-store' });
      if (!response.ok) throw Error('Device unavailable');
      const info = await response.json();
      if (!info || typeof info.hostname !== 'string' || !info.hostname.trim() ||
          !Number.isFinite(info.memTotalMB) || info.memTotalMB <= 0 ||
          !Number.isFinite(info.memFreeMB) || info.memFreeMB < 0 || info.memFreeMB > info.memTotalMB) {
        throw Error('Invalid device readings');
      }
      if (controller.signal.aborted || stopped || document.hidden) return;
      const used = Math.round((info.memTotalMB - info.memFreeMB) / info.memTotalMB * 100);
      label.textContent = `This box: ${info.hostname} · memory ${used}% used`;
    } catch {
      if (!stopped && !document.hidden) label.textContent = 'Device readings unavailable';
    } finally {
      clearTimeout(timeout);
      request = null;
      if (!stopped && !document.hidden) timer = setTimeout(read, 15000);
    }
  };
  document.addEventListener('visibilitychange', () => {
    clearTimeout(timer);
    if (document.hidden) {
      label.textContent = 'Device readings paused';
      request?.abort();
    } else if (!request) {
      label.textContent = 'Checking this box…';
      read();
    }
  });
  addEventListener('pagehide', () => { stopped = true; clearTimeout(timer); request?.abort(); });
  addEventListener('pageshow', event => { if (event.persisted) { stopped = false; read(); } });
  read();
})();
