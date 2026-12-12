// The page bars are siblings of the canvas. Send vertical motion straight to
// the document without moving its pointer, changing focus or tapping a tool.
export function bindBarScroll(bar, canvas, scroll) {
  bar.addEventListener(
    'wheel',
    (e) => {
      if (e.ctrlKey || e.metaKey || e.shiftKey || !e.deltaY || Math.abs(e.deltaX) > Math.abs(e.deltaY)) return
      e.preventDefault()
      // Match MyGo's conversion of lines, pages and mouse wheel notches.
      const unit = e.deltaMode === 1 ? 16 : e.deltaMode === 2 ? canvas.clientHeight : 1
      const precise = !e.deltaMode && !(e.wheelDeltaY && e.wheelDeltaY % 120 === 0)
      scroll(e.deltaY * unit, precise)
    },
    { passive: false },
  )
  let last, vertical
  bar.addEventListener(
    'touchstart',
    (e) => {
      last = e.touches.length === 1 ? e.touches[0] : null
      vertical = false
    },
    { passive: true },
  )
  bar.addEventListener(
    'touchmove',
    (e) => {
      if (!last || e.touches.length !== 1) return
      const current = e.touches[0]
      const dx = last.clientX - current.clientX,
        dy = last.clientY - current.clientY
      if (!vertical) {
        if (Math.hypot(dx, dy) < 7) return
        if (Math.abs(dx) > Math.abs(dy)) {
          last = null // let the browser pan a narrow toolbar sideways
          return
        }
        vertical = true
      }
      e.preventDefault()
      last = current
      scroll(dy, true)
    },
    { passive: false },
  )
}

// MyGo handles taps, long-press drags, wheel scrolling and zoom. Defer the
// initial press until we know whether the finger is scrolling, so a swipe
// doesn't move the caret, open the keyboard or accidentally check a task.
export function bindTouch(canvas) {
  const touches = new Map()
  let start, hold, scrolling, distance, nativeDrag, horizontal
  function press() {
    clearTimeout(hold)
    if (!canvas.hasPointerCapture(start.pointerId)) {
      scrolling = true
      return
    }
    nativeDrag = true
    canvas.dispatchEvent(new PointerEvent('pointerdown', start))
  }
  function separation() {
    const [a, b] = touches.values()
    return Math.hypot(a.clientX - b.clientX, a.clientY - b.clientY)
  }
  function wheel(clientX, clientY, deltaX, deltaY, ctrlKey = false) {
    canvas.dispatchEvent(
      new WheelEvent('wheel', { clientX, clientY, deltaX, deltaY, ctrlKey, cancelable: true }),
    )
  }
  function touch(e) {
    if (e.pointerType !== 'touch' || !e.isTrusted) return
    const id = e.pointerId
    if (e.type === 'pointerdown') {
      e.preventDefault()
      canvas.setPointerCapture(id)
      touches.set(id, e)
      if (touches.size === 1) {
        start = e
        scrolling = nativeDrag = false
        horizontal = undefined
        hold = setTimeout(press, 300)
      } else {
        clearTimeout(hold)
        if (nativeDrag) canvas.dispatchEvent(new PointerEvent('pointercancel', start))
        nativeDrag = false
        scrolling = true
        distance = separation()
      }
      e.stopImmediatePropagation()
      return
    }
    const last = touches.get(id)
    if (!last) return
    if (e.type !== 'pointermove') {
      touches.delete(id)
      clearTimeout(hold)
      if (scrolling) e.stopImmediatePropagation()
      else if (!nativeDrag) {
        if (e.type === 'pointerup') press()
        else e.stopImmediatePropagation()
      }
      return
    }
    if (nativeDrag) return
    e.stopImmediatePropagation()
    if (!scrolling && Math.hypot(e.clientX - start.clientX, e.clientY - start.clientY) < 7) return
    clearTimeout(hold)
    scrolling = true
    touches.set(id, e)
    if (touches.size > 1) {
      const [a, b] = touches.values()
      const next = separation()
      if (next && distance)
        wheel(
          (a.clientX + b.clientX) / 2,
          (a.clientY + b.clientY) / 2,
          0,
          -100 * Math.log(next / distance),
          true,
        )
      distance = next
    } else {
      const dx = last.clientX - e.clientX,
        dy = last.clientY - e.clientY
      horizontal ??= Math.abs(dx) > Math.abs(dy)
      wheel(start.clientX, start.clientY, horizontal ? dx : 0, horizontal ? 0 : dy)
    }
  }
  for (const type of ['pointerdown', 'pointermove', 'pointerup', 'pointercancel']) {
    canvas.addEventListener(type, touch, { capture: true, passive: false })
  }
}
