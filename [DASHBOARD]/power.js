// Restart and shut down from Settings > Power.
window.JenerPower = {
  bind(buttons, recovery, message) {
    const words = {
      restart: { title: 'Restart your box?', body: 'Open apps stop and start again. This usually takes two or three minutes.', yes: 'Restart' },
      shutdown: { title: 'Shut down your box?', body: '', yes: 'Shut down' },
    };
    const notify = text => { message.textContent = text; };
    let pending = false, green = false, online = false, action = '';
    const dialog = document.createElement('dialog');
    dialog.className = 'rollback-dialog';
    dialog.setAttribute('aria-labelledby', 'powerTitle');
    dialog.setAttribute('aria-describedby', 'powerBody');
    dialog.innerHTML = '<form method="dialog"><h2 id="powerTitle" class="panel-title"></h2><p id="powerBody" class="lede"></p><div class="row"><button class="pill" value="cancel" autofocus>Cancel</button><button class="pill pill-accent" value="yes" id="powerYes"></button></div></form>';
    document.body.append(dialog);
    const part = id => dialog.querySelector('#' + id);
    const refresh = () => Object.values(buttons).forEach(b => { b.disabled = pending || !online; });
    const startAgain = () => green ? 'To start it again, unplug the power and plug it back in.' : 'To start it again, press its power button.';

    // A plain page needs no sign-in, so it also answers right after a restart.
    async function answers() {
      const stop = new AbortController();
      const timer = setTimeout(() => stop.abort(), 4000);
      try { return (await fetch('/login.html', { cache: 'no-store', signal: stop.signal })).ok; }
      catch { return false; } finally { clearTimeout(timer); }
    }
    const pause = ms => new Promise(done => setTimeout(done, ms));
    const again = text => { pending = false; refresh(); notify(text); };
    async function follow(kind) {
      const started = Date.now();
      let missed = 0, late = false;
      for (;;) {
        await pause(2000);
        const waited = Date.now() - started;
        if (await answers()) {
          // One missed answer can be the network; two in a row is the box.
          if (missed > 1) { location.reload(); return; }
          missed = 0;
          if (waited > 120000) { again(kind === 'shutdown' ? "Your box didn't shut down. Please try again." : "Your box didn't restart. Please try again."); return; }
          continue;
        }
        missed++;
        if (missed === 2) {
          if (kind === 'shutdown') { again('Shutting down. Wait 30 seconds before you unplug the power. ' + startAgain()); return; }
          notify('Restarting. This page comes back by itself.');
        }
        if (waited > 300000 && !late) {
          late = true;
          notify("Your box isn't back yet. Check its power and network cable. This page keeps trying.");
        }
      }
    }
    Object.entries(buttons).forEach(([kind, button]) => button.addEventListener('click', () => {
      if (button.disabled || dialog.open || pending) return;
      action = kind;
      part('powerTitle').textContent = words[kind].title;
      part('powerBody').textContent = kind === 'shutdown' ? 'Your apps stop until you start it again. ' + startAgain() : words[kind].body;
      part('powerYes').textContent = words[kind].yes;
      dialog.returnValue = '';
      JenerUI.open(dialog);
    }));
    dialog.addEventListener('close', async () => {
      if (dialog.returnValue !== 'yes' || pending) return;
      const kind = action;
      pending = true; refresh();
      notify(kind === 'shutdown' ? 'Shutting down…' : 'Restarting…');
      message.focus(); // the button that had the focus is now off
      const stop = new AbortController();
      const timer = setTimeout(() => stop.abort(), 20000);
      try {
        const res = await JenerSession.fetch('/api/power/' + kind, { method: 'POST', signal: stop.signal, headers: { 'X-JenerOS': '1' } });
        if (!res.ok) { const data = await res.json().catch(() => ({})); throw new Error(data.error || 'Please try again.'); }
      } catch (err) {
        pending = false; refresh();
        notify(stop.signal.aborted ? "Your box didn't answer. Check whether it is still on, then try again." : err.message || "Couldn't reach your box. Please try again.");
        return;
      } finally { clearTimeout(timer); }
      follow(kind);
    });
    return {
      render(info) { online = true; green = info.board === 'green'; recovery.hidden = green; refresh(); },
      offline() { online = false; refresh(); },
      get pending() { return pending; },
    };
  },
};
