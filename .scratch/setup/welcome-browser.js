window.addEventListener('load', async () => {
  const assert = (ok, message) => { if (!ok) throw Error(message); };
  const $ = id => document.getElementById(id);
  const visible = el => {
    const style = getComputedStyle(el), rect = el.getBoundingClientRect();
    return style.display !== 'none' && style.visibility === 'visible' && Number(style.opacity) > 0
      && rect.width > 0 && rect.height > 0 && rect.top >= 0 && rect.bottom <= innerHeight;
  };
  const delay = ms => new Promise(resolve => setTimeout(resolve, ms));
  try {
    for (let i = 0; i < 100 && $('phoneCard').hidden; i++) await delay(10);
    await delay(400); // Let the Welcome entrance animation settle.
    const sheet = $('phoneSheet');
    assert(!visible(sheet), 'Closed sheet is hidden');
    sheet.hidden = true; // A leftover hidden state must not defeat opening.
    for (const close of ['button', 'Escape']) {
      $('phoneCard').focus(); $('phoneCard').click();
      assert(visible(sheet), 'Phone sheet must have visible computed display/visibility and onscreen bounds');
      assert(document.activeElement === $('phoneClose'), 'Focus moves into the phone sheet');
      const button = $('phoneClose'), r = button.getBoundingClientRect();
      assert(button.contains(document.elementFromPoint(r.x + r.width / 2, r.y + r.height / 2)), 'Sheet must paint above the card and backdrop');
      assert(new URL($('phoneAddress').textContent).hostname === '192.168.1.20' && $('codeLabel').textContent.includes('012345'), 'Addresses/code stay usable');
      if (mode !== 'qr-failure') assert($('setupQR').querySelector('svg'), 'Real encoder renders the QR');
      if (close === 'button') button.click();
      else if (sheet.classList.contains('modal-fallback')) document.dispatchEvent(new KeyboardEvent('keydown', { key:'Escape', bubbles:true, cancelable:true }));
      else sheet.dispatchEvent(new Event('cancel', { cancelable:true })); // Native Esc emits cancel.
      assert(!visible(sheet), 'Close/Esc hides the sheet');
      assert(document.activeElement === $('phoneCard'), 'Close/Esc returns focus to the trigger');
    }
    const input = $('acceptedPrivacy'), box = document.querySelector('.privacy-check-box');
    const rect = input.getBoundingClientRect(), paint = box.getBoundingClientRect();
    assert(rect.width >= 44 && rect.height >= 44, 'Consent native hit area must be at least 44x44');
    assert(document.elementFromPoint(paint.x + paint.width / 2, paint.y + paint.height / 2) === input, 'Painted checkbox must hit the real input');
    assert(getComputedStyle(box).pointerEvents === 'none' && getComputedStyle(box.querySelector('svg')).pointerEvents === 'none', 'Check decorations cannot intercept clicks');
    input.click(); assert(input.checked, 'Box activation toggles consent');
    document.querySelector('.privacy-choice > span:last-child').click(); assert(!input.checked, 'Text activation toggles the same input');
    input.focus(); assert(document.activeElement === input, 'Native checkbox remains keyboard focusable');
    // Enter in the timezone search moves to the list; it must never submit setup.
    let sent = 0, reply = { status: 403, body: { error: 'no', reason: 'code' } };
    const real = window.fetch;
    window.fetch = (url, options) => { if (options?.method !== 'POST') return url === '/api/setup/status' && reply.done ? Promise.resolve(new Response('{"state":"done"}')) : real(url, options); sent++; return Promise.resolve(new Response(JSON.stringify(reply.body), { status: reply.status })); };
    const enter = new KeyboardEvent('keydown', { key: 'Enter', bubbles: true, cancelable: true });
    $('zoneSearch').dispatchEvent(enter); assert(enter.defaultPrevented && !sent, 'Enter in the timezone search does not submit');
    // An old link: the answers stay, and the code field appears.
    input.checked = true; input.dispatchEvent(new Event('change', { bubbles: true })); $('next').click(); await delay(500);
    $('username').value = 'jener'; $('password').value = $('passwordConfirm').value = 'long enough'; $('username').dispatchEvent(new Event('input', { bubbles: true }));
    $('next').click(); await delay(500);
    assert(sent === 1 && !$('codeField').hidden && visible($('setupCode')) && document.activeElement === $('setupCode') && $('setupCode').value === '', 'A refused code asks for the new one');
    assert($('username').value === 'jener' && $('password').value === 'long enough', 'Answers are kept');
    $('setupCode').value = '654321'; $('setupCode').dispatchEvent(new Event('input', { bubbles: true })); reply = { status: 202, body: {}, done: true };
    $('next').click(); await delay(500); $('next').click();
    for (let i = 0; i < 400 && $('doneAddress').hasAttribute('href'); i++) await delay(10);
    assert(sent === 2 && ['dashboardLink', 'filesLink', 'storeLink'].every(id => $(id).getAttribute('href').startsWith('/login')) && !$('doneAddress').hasAttribute('href') && $('doneAddress').textContent.includes('192.168.1.20'), "The box's own screen stays on its own address");
    parent.postMessage({ok:true}, '*');
  } catch (error) { parent.postMessage({error:error.message}, '*'); }
});
