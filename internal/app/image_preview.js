// The WebView owns the transform. Only report changes to the title bar,
// never wait for a round trip to move the image or play an animation.
(() => {
  const img = document.getElementById("img");
  const stage = document.getElementById("stage");

  let fit = true, z = 1, x = 0, y = 0, fitScale = 1;
  let width = 0, height = 0, press = null, frame = 0, gestureScale = 0;
  let command = 0, sequence = 0, lastReport = "";
  const clamp = (v, extent) => Math.min(Math.max(0, extent), Math.max(-Math.max(0, extent), v));
  const bound = n => Math.max(Math.min(.1, fitScale), Math.min(8, n));
  const current = () => fit ? fitScale : z;
  const point = e => ({x: e.clientX - width / 2, y: e.clientY - height / 2});

  const holdMs = 180;
  let clickPoint = null, clicked = false;
  let pending = 0;
  function report() {
    pending = 0;
    const state = {command, z, fit, fitScale, width: img.naturalWidth, height: img.naturalHeight, peek: !!press?.peek};
    const key = JSON.stringify(state);
    if (!command || key === lastReport) return;
    lastReport = key;
    fetch('./__block_view', {method: 'POST', headers: {'Content-Type': 'application/json'},
      body: JSON.stringify({...state, sequence: ++sequence})}).catch(() => { lastReport = ""; });
  }
  function draw() {
    frame = 0;
    if (!img.naturalWidth || !width || !height) return;
    const scale = current();
    const mx = (img.naturalWidth * scale - width) / 2;
    const my = (img.naturalHeight * scale - height) / 2;
    x = clamp(x, mx);
    y = clamp(y, my);
    let dx = x, dy = y, shown = scale;
    if (press?.peek) {
      shown = bound(scale * 2);
      dx = clamp(press.x - (press.x - x) * shown / scale, (img.naturalWidth * shown - width) / 2);
      dy = clamp(press.y - (press.y - y) * shown / scale, (img.naturalHeight * shown - height) / 2);
    }
    img.classList.add("ready");
    img.style.transform = 'translate3d(' + dx + 'px,' + dy + 'px,0) scale(' + shown + ')';
    img.style.cursor = press?.peek || press?.drag ? 'grabbing' : scale > fitScale ? 'zoom-out' : 'zoom-in';
    if (!pending) pending = setTimeout(report, 40);
  }
  function schedule() {
    if (!frame) frame = requestAnimationFrame(draw);
  }
  function measure() {
    width = stage.clientWidth;
    height = stage.clientHeight;
    if (!width || !height || !img.naturalWidth) return;
    fitScale = Math.min(1, Math.max(1, width - 48) / img.naturalWidth, Math.max(1, height - 48) / img.naturalHeight);
    schedule();
  }
  function zoom(next, p) {
    const old = current();
    z = bound(next);
    x = p.x - (p.x - x) * z / old;
    y = p.y - (p.y - y) * z / old;
    fit = false;
    schedule();
  }
  function cancel() {
    if (!press) return;
    clearTimeout(press.timer);
    img.classList.toggle('ease', !!press.peek);
    press = null;
    schedule();
  }
  window.__blockCancelPress = () => {
    gestureScale = 0;
    cancel();
    clearTimeout(pending);
    if (img.naturalWidth) report();
  };
  window.__blockSetZoom = (value, auto, id) => {
    if (id <= command) return;
    const first = !command;
    command = id;
    cancel();
    img.classList.toggle('ease', !first);
    if (auto || value === 1) x = y = 0;
    zoom(value, {x: 0, y: 0});
    fit = auto;
  };
  window.__blockSetTheme = (bg, fg) => {
    document.body.style.background = bg;
    document.body.style.color = fg;
  };
  img.addEventListener('pointerdown', e => {
    clickPoint = null;
    if (e.button !== 0 || press || e.ctrlKey) return;
    img.setPointerCapture(e.pointerId);
    img.classList.remove('ease');
    press = {...point(e), id: e.pointerId, start: e.timeStamp};
    press.timer = setTimeout(() => {
      press.peek = true;
      img.classList.add('ease');
      schedule();
    }, holdMs);
  });
  img.addEventListener('pointermove', e => {
    if (!press || press.id !== e.pointerId) return;
    const p = point(e), dx = p.x - press.x, dy = p.y - press.y;
    if (!press.peek && !press.drag) {
      if (Math.hypot(dx, dy) < 4) return;
      clearTimeout(press.timer);
      press.drag = true;
    }
    img.classList.remove('ease');
    if (press.drag) { x += dx; y += dy; }
    Object.assign(press, p);
    schedule();
  });
  img.addEventListener('pointerup', e => {
    if (press?.id !== e.pointerId) return;
    const p = point(e);
    if (!press.peek && !press.drag && e.timeStamp - press.start < holdMs &&
        Math.hypot(p.x - press.x, p.y - press.y) < 4) clickPoint = p;
    cancel();
  });
  for (const name of ['pointercancel','lostpointercapture']) {
    img.addEventListener(name, e => { if (press?.id === e.pointerId) cancel(); });
  }
  window.addEventListener('blur', window.__blockCancelPress);
  document.addEventListener('visibilitychange', cancel);
  window.addEventListener('keydown', e => { if (e.key === 'Escape') cancel(); });
  img.addEventListener('click', e => {
    const p = clickPoint;
    clickPoint = null;
    clicked = !!p && !(e.detail > 1 && clicked);
    if (!clicked) return;
    img.classList.add('ease');
    if (current() <= fitScale) zoom(fitScale < 1 ? 1 : 2, p);
    else { fit = true; z = 1; x = y = 0; schedule(); }
  });
  stage.addEventListener('wheel', e => {
    e.preventDefault();
    if (press || gestureScale) return;
    // DOM wheel events lack a precise-device flag. Preserve horizontal and
    // fine two-finger movement when there is room to pan.
    if (!e.ctrlKey && !e.metaKey && !e.deltaMode &&
        (e.deltaX || Math.abs(e.deltaY) < 16) &&
        (img.naturalWidth * current() > width || img.naturalHeight * current() > height)) {
      img.classList.remove('ease');
      x -= e.deltaX; y -= e.deltaY; schedule();
    } else {
      const dy = e.deltaY * (e.deltaMode ? 16 : 1);
      img.classList.toggle('ease', !e.ctrlKey);
      zoom(current() * Math.exp(clamp(-dy * (e.ctrlKey ? .01 : .00225), e.ctrlKey ? .5 : Math.log(1.2))), point(e));
    }
  }, {passive: false});
  stage.addEventListener('gesturestart', e => {
    e.preventDefault(); cancel(); gestureScale = current(); img.classList.remove('ease');
  });
  stage.addEventListener('gesturechange', e => {
    e.preventDefault(); if (gestureScale) zoom(gestureScale * e.scale, point(e));
  });
  stage.addEventListener('gestureend', e => { e.preventDefault(); gestureScale = 0; });
  window.addEventListener('resize', measure);
  img.addEventListener('load', measure);
  function failed() {
    img.hidden = true;
    document.getElementById("retry").hidden = false;
  }
  img.addEventListener('error', failed);
  document.getElementById("retry").onclick = () => location.reload();
  if (img.complete && !img.naturalWidth) failed();
  else measure();
})();
