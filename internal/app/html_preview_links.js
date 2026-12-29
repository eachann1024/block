// Keep the hint out of the document's text, layout and pointer hit testing.
(() => {
  if (window !== window.top) return;
  const element = tag => document.createElementNS('http://www.w3.org/1999/xhtml', tag);
  const hint = element('div');
  hint.setAttribute('aria-hidden', 'true');
  hint.style.cssText = 'all:initial;position:fixed;width:max-content;z-index:2147483647;pointer-events:none;user-select:none;direction:ltr';
  const root = hint.attachShadow({mode: 'closed'});
  const box = element('div');
  box.style.cssText = 'display:flex;align-items:center;gap:6px;max-width:calc(100vw - 36px);padding:4px 9px;border-radius:7px;' +
    'color-scheme:light dark;background:Canvas;color:CanvasText;font:12px/16px system-ui,sans-serif;' +
    'border:1px solid color-mix(in srgb,currentColor 14%,transparent);box-shadow:0 2px 8px rgba(0,0,0,.12)';
  const arrow = element('span');
  arrow.textContent = '↗';
  arrow.style.cssText = 'font-size:15px;color:AccentColor';
  const label = element('span');
  const host = element('bdi');
  host.dir = 'ltr';
  // Keep the domain suffix visible when space is tight.
  label.style.cssText = 'direction:rtl;white-space:nowrap;overflow:hidden;text-overflow:ellipsis';
  label.append(host);
  box.append(arrow, label);
  root.append(box);

  let active;
  function hide() {
    if (!active) return;
    hint.remove();
    active = null;
  }
  function show(event) {
    const link = event.target.closest?.('a[href]');
    if (link === active) return;
    hide();
    if (!link || link.hasAttribute('download')) return;
    let url;
    try { url = new URL(link.getAttribute('href'), document.baseURI); } catch { return; }
    if (!/^https?:$/.test(url.protocol) || url.origin === location.origin) return;

    active = link;
    host.textContent = url.host;
    document.documentElement.append(hint);
    const rect = Array.from(link.getClientRects()).find(r => event.clientY >= r.top && event.clientY <= r.bottom)
      || link.getBoundingClientRect();
    const gap = 6;
    const x = Math.max(gap, Math.min(rect.left, innerWidth - hint.offsetWidth - gap));
    let y = rect.bottom + gap;
    if (y + hint.offsetHeight + gap > innerHeight) y = rect.top - hint.offsetHeight - gap;
    hint.style.left = x + 'px';
    hint.style.top = Math.max(gap, y) + 'px';
  }

  document.addEventListener('mouseover', show, true);
  document.addEventListener('focusin', e => {
    if (e.target.matches?.(':focus-visible')) show(e);
  }, true);
  document.addEventListener('mouseout', e => {
    if (active && !active.contains(e.relatedTarget)) hide();
  }, true);
  document.addEventListener('keydown', e => { if (e.key === 'Escape') hide(); }, true);
  for (const name of ['blur', 'pointerdown', 'click', 'focusout', 'scroll', 'resize', 'pagehide']) {
    window.addEventListener(name, hide, true);
  }
})();
