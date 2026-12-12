import { base, encode, unbase } from './crypto.js'
import { codeKey, assetKey } from './previews.js'
import katex from 'katex'

export function dom(tag, cls = '', text) {
  const el = document.createElement(tag)
  if (cls) el.className = cls
  if (text != null) el.textContent = text
  return el
}
const icons = {
  放大查看: 'M4 10V4h6m4 0h6v6M4 14v6h6m4 0h6v-6',
  关闭: 'm6 6 12 12M18 6 6 18',
  编辑源码: 'm14 6 4 4m-2-6 4 4L8 20H4v-4Z',
  查看源码: 'm8 7-5 5 5 5m8-10 5 5-5 5M14 4l-4 16',
  放大: 'M5 12h14M12 5v14',
  缩小: 'M5 12h14',
  上移: 'm5 15 7-7 7 7',
  下移: 'm5 9 7 7 7-7',
  添加子主题: 'M5 12h14M12 5v14',
  缩进: 'M4 5h16M4 19h16M12 10h8m-8 4h8M4 9l3 3-3 3',
  减少缩进: 'M4 5h16M4 19h16M12 10h8m-8 4h8M7 9l-3 3 3 3',
}
export function button(label, click, cls = 'action') {
  const el = dom('button', cls)
  el.type = 'button'
  el.setAttribute('aria-label', label)
  el.title = label
  if (Object.hasOwn(icons, label)) {
    const svg = document.createElementNS('http://www.w3.org/2000/svg', 'svg'),
      path = document.createElementNS(svg.namespaceURI, 'path')
    svg.setAttribute('viewBox', '0 0 24 24')
    svg.setAttribute('aria-hidden', 'true')
    path.setAttribute('d', icons[label])
    svg.append(path)
    el.append(svg)
  } else if (cls !== 'check-button') el.textContent = label
  el.onpointerdown = (e) => e.preventDefault()
  el.onclick = (e) => {
    e.stopPropagation()
    click()
  }
  return el
}
function locate(ctx) {
  if (ctx.store.editing?.ctx === ctx) return ctx.store.editing
  if (!ctx.box.isConnected) return null
  const from = ctx.view.posAtDOM(ctx.box)
  return { ctx, from, to: from + ctx.source.length }
}

// Only patch the changed characters, keeping peers' relative cursor positions.
// Dialog ranges follow intervening edits outside the block, never overwrite a
// conflicting edit to the same block, even if it moved or was deleted.
export function changeBlock(ctx, next) {
  const { view, source, store } = ctx
  const range = locate(ctx)
  if (
    view.state.readOnly ||
    !range ||
    range.to > view.state.doc.length ||
    range.to < range.from ||
    view.state.sliceDoc(range.from, range.to) !== source
  ) {
    const warning = store.editing?.warning
    if (warning) {
      warning.hidden = false
      warning.textContent = '这部分已被修改，请保留你的内容并重新打开。'
    }
    return false
  }
  if (next !== source) {
    let a = 0,
      b = 0
    while (a < source.length && source[a] === next[a]) a++
    while (b < source.length - a && b < next.length - a && source.at(-1 - b) === next.at(-1 - b)) b++
    if (a && /[\uD800-\uDBFF]/.test(source[a - 1])) a--
    if (b && /[\uDC00-\uDFFF]/.test(source[source.length - b])) b--
    store.history.stopCapturing()
    view.dispatch({
      changes: { from: range.from + a, to: range.to - b, insert: next.slice(a, next.length - b) },
      userEvent: 'input',
    })
    store.history.stopCapturing()
  }
  store.editing?.dialog.close()
  return true
}
function updateCode(ctx, code) {
  let { prefix = '', suffix = '' } = ctx
  // Keep pasted fence markers inside the block, as in the native writer.
  const fence = ctx.fenced && prefix.match(/^\s*(`{3,}|~{3,})/)?.[1]
  if (fence && code.includes(fence)) {
    let width = fence.length
    for (const line of code.split('\n')) {
      const run = line.trim().match(/^(`+|~+)$/)?.[1]
      if (run?.startsWith(fence)) width = Math.max(width, run.length + 1)
    }
    const marker = fence[0].repeat(width)
    prefix = prefix.replace(fence, marker)
    suffix = suffix.replace(fence, marker)
  }
  return changeBlock(ctx, prefix + code + suffix)
}
function panel(ctx, title, large = false) {
  const range = locate(ctx)
  if (!range) return null
  ctx.store.editing?.dialog.close()
  const dialog = dom('dialog', large ? 'sheet full' : 'sheet'),
    head = dom('div', 'sheet-head'),
    body = dom('div', 'sheet-body'),
    warning = dom('p', 'warning')
  dialog.setAttribute('aria-label', title)
  warning.hidden = true
  const close = button('关闭', () => dialog.close())
  head.append(dom('h2', 'flex-1 min-w-0 truncate font-semibold', title), close)
  dialog.append(head, warning, body)
  document.body.append(dialog)
  ctx.store.editing = { ...range, dialog, warning }
  dialog.addEventListener('close', () => {
    if (ctx.store.editing?.dialog === dialog) ctx.store.editing = null
    dialog.remove()
  })
  dialog.onclick = (e) => {
    if (e.target === dialog) dialog.close()
  }
  dialog.showModal()
  return { dialog, head, close, body, warning }
}
function inputPanel(ctx, title, value, save, multiline = false, extra) {
  const sheet = panel(ctx, title)
  if (!sheet) return
  const { body, head, close } = sheet
  const input = dom(multiline ? 'textarea' : 'input', multiline ? 'edit-source' : 'edit-value')
  input.setAttribute('aria-label', title)
  input.value = value
  input.readOnly = ctx.view.state.readOnly
  body.append(input)
  if (!input.readOnly) {
    const commit = () => save(input.value, sheet)
    head.insertBefore(button('完成', commit, 'done-button'), close)
    input.onkeydown = (e) => {
      if (!e.isComposing && e.key === 'Enter' && (!multiline || e.ctrlKey || e.metaKey)) {
        e.preventDefault()
        commit()
      }
    }
    extra?.(body, sheet, input)
    input.focus()
    if (!multiline) input.select()
  }
}
export function editSource(ctx) {
  const full = !ctx.fenced && (ctx.lang === 'asset' || ctx.lang === 'table')
  inputPanel(
    ctx,
    ctx.readOnly ? '查看源码' : '编辑源码',
    full ? ctx.source : ctx.code,
    (text) => (full ? changeBlock(ctx, text) : updateCode(ctx, text)),
    true,
  )
}
function sourceButton(ctx) {
  return button(ctx.readOnly ? '查看源码' : '编辑源码', () => editSource(ctx), 'source-edit')
}
function showSource(ctx) {
  const pre = dom(ctx.box.tagName === 'SPAN' ? 'span' : 'pre', 'source-preview', ctx.code ?? ctx.source)
  if (!ctx.fenced && ctx.lang === 'asset') pre.textContent = ctx.alt || '未能加载附件'
  ctx.box.replaceChildren(pre, sourceButton(ctx))
}

function csvRows(text) {
  const rows = []
  for (const line of text.split('\n')) {
    const cells = []
    let value = '',
      quoted = false
    for (let i = 0; i < line.length; i++) {
      const c = line[i]
      if (c === '"') {
        if (quoted && line[i + 1] === '"') {
          value += '"'
          i++
        } else quoted = !quoted
      } else if (c === ',' && !quoted) {
        cells.push(value)
        value = ''
      } else value += c
    }
    if (quoted) return null
    rows.push([...cells, value])
  }
  return rows
}
function table(ctx) {
  const csv = ctx.lang === 'csv',
    lines = ctx.code.split('\n')
  const rows = csv
    ? csvRows(ctx.code)
    : lines.map((s) =>
        s
          .trim()
          .replace(/^\|/, '')
          .replace(/(?<!\\)\|$/, '')
          .split(/(?<!\\)\|/)
          .map((v) => v.trim().replaceAll('\\|', '|')),
      )
  if (!rows || rows.length > 500 || rows.some((r) => r.length > 80)) return showSource(ctx)
  const wrap = dom('div', 'table-scroll'),
    table = dom('table', 'note-table')
  rows.forEach((row, r) => {
    if (!csv && r === 1) return
    const tr = dom('tr')
    row.forEach((value, c) => {
      const cell = dom(r ? 'td' : 'th')
      if (!csv) {
        const align = rows[1]?.[c] || ''
        if (align.endsWith(':')) cell.style.textAlign = align.startsWith(':') ? 'center' : 'right'
      }
      if (ctx.readOnly) cell.textContent = value
      else {
        const btn = button(
          value || '编辑空单元格',
          () =>
            inputPanel(ctx, '编辑单元格', value, (newValue) => {
              const values = row.slice()
              values[c] = newValue
              lines[r] = csv
                ? values.map((s) => (/[",]/.test(s) ? '"' + s.replaceAll('"', '""') + '"' : s)).join(',')
                : '| ' + values.map((s) => s.replaceAll('|', '\\|')).join(' | ') + ' |'
              updateCode(ctx, lines.join('\n'))
            }),
          'table-value',
        )
        btn.textContent = value || '\u00a0'
        cell.append(btn)
      }
      tr.append(cell)
    })
    table.append(tr)
  })
  wrap.append(table)
  ctx.box.replaceChildren(wrap, sourceButton(ctx))
}
function renderMath(ctx) {
  const math = ctx.inlineMath
    ? button(ctx.readOnly ? '查看公式' : '编辑公式', () => editSource(ctx), 'inline-formula')
    : dom('div', 'formula')
  if (ctx.code.length > 8192) return showSource(ctx)
  try {
    katex.render(ctx.code, math, {
      displayMode: !ctx.inlineMath,
      output: 'mathml',
      trust: false,
      throwOnError: true,
      maxExpand: 500,
      maxSize: 32,
      strict: 'ignore',
    })
  } catch {
    return showSource(ctx)
  }
  if (ctx.inlineMath) ctx.box.replaceChildren(math)
  else ctx.box.replaceChildren(math, sourceButton(ctx))
}
function task(ctx, line, label, container) {
  const lines = ctx.code.split('\n'),
    s = lines[line - 1] || '',
    match = s.match(/\[([ xX])\]/)
  if (!match) return
  const checked = match[1] !== ' '
  const toggle = button(
    (checked ? '标为未完成 ' : '标为完成 ') + label,
    () => {
      lines[line - 1] = s.replace(/\[[ xX]\]/, checked ? '[ ]' : '[x]')
      updateCode(ctx, lines.join('\n'))
    },
    'check-button',
  )
  toggle.setAttribute('role', 'checkbox')
  toggle.setAttribute('aria-checked', String(checked))
  toggle.disabled = ctx.readOnly
  container.append(toggle)
}
function pluginRows(ctx, rows) {
  const lines = ctx.code.split('\n')
  for (const r of rows) {
    const row = dom('div', 'plugin-row')
    if (r.task) task(ctx, r.line, r.label, row)
    const text = r.value || (r.line ? lines[r.line - 1] : '')
    const duplicatesLabel = !r.task && r.line && r.label === text
    if (!duplicatesLabel) row.append(dom('span', 'flex-1 min-w-0 wrap-anywhere', r.label))
    if (!r.task) {
      if (r.line && !ctx.readOnly) {
        const edit = button(
          text || '填写',
          () =>
            inputPanel(ctx, r.label || '编辑内容', lines[r.line - 1], (value) => {
              lines[r.line - 1] = value
              updateCode(ctx, lines.join('\n'))
            }),
          'row-value',
        )
        edit.textContent = text || '填写'
        row.append(edit)
      } else if (text) row.append(dom('span', 'text-muted wrap-anywhere min-w-0', text))
    }
    ctx.box.append(row)
  }
}
function download(data, name) {
  const link = dom('a')
  const url = URL.createObjectURL(new Blob([unbase(data)], { type: 'application/octet-stream' }))
  link.download = name.replace(/[/\\]/g, '_')
  link.href = url
  link.click()
  setTimeout(() => URL.revokeObjectURL(url), 30000)
}
export async function mountBlock(ctx) {
  const { box, lang, store, version } = ctx
  const asset = !ctx.fenced && lang === 'asset'
  if ((lang === 'table' && !ctx.fenced) || lang === 'csv') return table(ctx)
  if (lang === 'math') return renderMath(ctx)
  if (!asset && !version && !['mermaid', 'mindmap'].includes(lang)) return showSource(ctx)
  const name = lang === 'mindmap' ? '思维导图' : lang === 'mermaid' ? '流程图' : ctx.alt || '内容'
  box.append(dom('span', 'loading-preview', `正在加载${name}…`))
  const key = asset ? assetKey(ctx.src) : codeKey(ctx)
  const v = await store.load(key, version)
  if (!box.isConnected) return
  if (!v || (!v.image && !v.svg && !v.rows && !v.file)) return showSource(ctx)
  box.replaceChildren()
  if (v.file) {
    box.append(button('下载 ' + (ctx.alt || v.title), () => download(v.file, v.title), 'file-link'))
    return
  }
  if (v.title && v.rows) box.append(dom('h3', 'font-semibold mb-1', v.title))
  if (v.image || v.svg) {
    const url = v.svg ? 'data:image/svg+xml;base64,' + base(encode(v.svg)) : `data:${v.mime};base64,${v.image}`
    if (!/^data:image\/(?:svg\+xml|gif|png|jpeg|webp|bmp);base64,/.test(url)) return showSource(ctx)
    const title = v.title || name
    const content = picture(ctx, url, title, v.nodes)
    if (ctx.width >= 10 && ctx.width <= 100) content.style.width = ctx.width + '%'
    box.append(content)
    const tools = dom('div', 'figure-tools')
    if (v.nodes?.length) tools.append(button('大纲', () => outline(ctx, v.nodes)))
    tools.append(button('放大查看', () => zoom(ctx, url, title, v.nodes)))
    if (!asset) tools.append(sourceButton(ctx))
    if (!ctx.download && !ctx.box.classList.contains('inline-block-preview')) box.append(tools)
  }
  if (v.rows) {
    pluginRows(ctx, v.rows)
    if (!v.image && !v.svg) box.append(sourceButton(ctx))
  }
  ctx.view.requestMeasure()
}

function picture(ctx, url, title, nodes, full = false) {
  const frame = dom('div', 'block-image'),
    image = dom('img')
  image.alt = title
  image.draggable = false
  image.onload = () => ctx.view.requestMeasure()
  image.onerror = () => {
    if (!full && image.isConnected) showSource(ctx)
  }
  image.src = url
  frame.append(image)
  if (!full) {
    frame.onclick = () => zoom(ctx, url, title, nodes)
    frame.classList.add('cursor-zoom-in')
  }
  if (nodes?.length && !ctx.readOnly) {
    for (const node of nodes) {
      const hit = dom('div', 'map-hit'),
        [x, y, w, h] = node.rect
      Object.assign(hit.style, {
        left: x * 100 + '%',
        top: y * 100 + '%',
        width: w * 100 + '%',
        height: h * 100 + '%',
      })
      const edit = button('编辑 ' + node.label, () => editTopic(ctx, nodes, node), 'node-edit')
      edit.textContent = ''
      if (node.task != null) task(ctx, node.line, node.label, hit)
      hit.append(edit)
      frame.append(hit)
      bindMove(ctx, edit, frame, nodes, node)
    }
  }
  return frame
}
function zoom(ctx, url, title, nodes) {
  const p = panel(ctx, title, true)
  if (!p) return
  const frame = picture(ctx, url, title, nodes, true),
    scroll = dom('div', 'zoom-scroll')
  scroll.append(frame)
  p.body.append(scroll)
  let scale = 1,
    pinch
  const resize = (next, x = scroll.clientWidth / 2, y = scroll.clientHeight / 2) => {
    next = Math.min(6, Math.max(1, next))
    const ratio = next / scale
    const left = (scroll.scrollLeft + x) * ratio - x,
      top = (scroll.scrollTop + y) * ratio - y
    frame.style.width = next * 100 + '%'
    scale = next
    scroll.scrollLeft = left
    scroll.scrollTop = top
  }
  for (const [label, ratio] of [
    ['缩小', 1 / 1.4],
    ['放大', 1.4],
  ])
    p.head.insertBefore(
      button(label, () => resize(scale * ratio)),
      p.close,
    )
  const span = (t) => Math.hypot(t[0].clientX - t[1].clientX, t[0].clientY - t[1].clientY)
  scroll.addEventListener('touchstart', (e) => {
    if (e.touches.length === 2) {
      pinch = { distance: span(e.touches), scale }
      frame.dataset.pinching = 'true'
      frame.querySelector('.moving')?.dispatchEvent(new PointerEvent('pointercancel'))
    }
  })
  scroll.addEventListener(
    'touchmove',
    (e) => {
      if (!pinch || e.touches.length !== 2) return
      e.preventDefault()
      const [a, b] = e.touches,
        r = scroll.getBoundingClientRect()
      const width = span(e.touches)
      if (pinch.distance > 0)
        resize(
          (pinch.scale * width) / pinch.distance,
          (a.clientX + b.clientX) / 2 - r.left,
          (a.clientY + b.clientY) / 2 - r.top,
        )
    },
    { passive: false },
  )
  const endPinch = (e) => {
    pinch = null
    if (!e.touches.length) delete frame.dataset.pinching
  }
  scroll.addEventListener('touchend', endPinch)
  scroll.addEventListener('touchcancel', endPinch)
}
function outline(ctx, nodes) {
  const p = panel(ctx, '大纲')
  if (!p) return
  for (const n of nodes) {
    const row = dom('div', 'plugin-row')
    row.style.paddingLeft = Math.min(n.depth, 8) * 16 + 'px'
    if (n.task != null) task(ctx, n.line, n.label, row)
    if (ctx.readOnly) row.append(dom('span', 'wrap-anywhere', n.label))
    else {
      const edit = button('编辑 ' + n.label, () => editTopic(ctx, nodes, n), 'outline-text')
      edit.textContent = n.label
      row.append(edit)
    }
    p.body.append(row)
  }
}
// Preserve the source's headings, links, task marks, blank lines and pinned
// centers. A node operation changes only its own line or contiguous subtree.
const marker = /^(\s*)(?:#{1,6}|[-+*]|\d+[.)])\s+/
function parts(line) {
  const start = line.match(marker)?.[0] || line.match(/^\s*/)[0]
  const value = line.slice(start.length),
    check = value.match(/^\[[ xX]\]\s*/)?.[0] || ''
  const suffix = value.match(/\s*<!-- @pos .*?-->\s*$/)?.[0] || ''
  const label = value.slice(check.length, value.length - suffix.length)
  const link = label.match(/^\[(.*)\](\(.*\))$/)
  return { start, check, label: link ? link[1].replaceAll('\\]', ']') : label, end: suffix, href: link?.[2] }
}
function after(nodes, node, length) {
  const next = nodes.slice(nodes.indexOf(node) + 1).find((n) => n.depth <= node.depth)
  return next ? next.line - 1 : length
}
function moveTopic(ctx, nodes, node, target, position) {
  if (!target || !node.depth || node === target) return
  const lines = ctx.code.split('\n'),
    start = node.line - 1,
    end = after(nodes, node, lines.length)
  if (target.line - 1 >= start && target.line - 1 < end) return
  const depth = target.depth + (position === 'child' ? 1 : 0)
  if (depth < 1) return
  const dest = position === 'before' ? target.line - 1 : after(nodes, target, lines.length)
  const section = lines.slice(start, end)
  for (const item of nodes) {
    if (item.line <= start || item.line > end) continue
    const i = item.line - 1 - start,
      line = section[i],
      indent = ctx.indent || ''
    const d = depth + item.depth - node.depth
    section[i] =
      indent + '  '.repeat(d - 1) + '- ' + line.slice(line.match(marker)?.[0].length || 0).trimStart()
  }
  lines.splice(start, end - start)
  lines.splice(dest > start ? dest - section.length : dest, 0, ...section)
  updateCode(ctx, lines.join('\n'))
}
function bindMove(ctx, el, frame, nodes, node) {
  if (!node.depth) return
  let drag,
    ignore = false
  el.onpointerdown = (e) => {
    e.preventDefault()
    ignore = false
    if (!e.isPrimary || e.button !== 0) return
    drag = { x: e.clientX, y: e.clientY }
    el.setPointerCapture(e.pointerId)
  }
  el.onpointermove = (e) => {
    if (frame.dataset.pinching) {
      drag = null
      ignore = true
      return
    }
    if (!drag || !e.isPrimary || Math.hypot(e.clientX - drag.x, e.clientY - drag.y) < 7) return
    ignore = true
    el.style.transform = `translate(${e.clientX - drag.x}px,${e.clientY - drag.y}px)`
    el.classList.add('moving')
    const rect = frame.getBoundingClientRect(),
      x = (e.clientX - rect.left) / rect.width,
      y = (e.clientY - rect.top) / rect.height
    const hits = frame.querySelectorAll('.map-hit')
    drag.target = nodes.find((n) => {
      const [a, b, w, h] = n.rect
      return x >= a && y >= b && x <= a + w && y <= b + h && n !== node
    })
    hits.forEach((hit, i) => hit.classList.toggle('drop-target', nodes[i] === drag.target))
  }
  el.addEventListener(
    'click',
    (e) => {
      if (ignore) {
        e.stopImmediatePropagation()
        ignore = false
      }
    },
    { capture: true },
  )
  el.onpointerup = el.onpointercancel = (e) => {
    const target = drag?.target
    drag = null
    el.style.transform = ''
    el.classList.remove('moving')
    frame.querySelector('.drop-target')?.classList.remove('drop-target')
    if (e.type === 'pointerup' && target) moveTopic(ctx, nodes, node, target, 'child')
  }
}
function editTopic(ctx, nodes, node) {
  const lines = ctx.code.split('\n'),
    pos = node.line - 1,
    old = parts(lines[pos])
  inputPanel(
    ctx,
    '编辑主题',
    old.label,
    (value, p) => {
      value = value.trim()
      if (!value) {
        p.warning.hidden = false
        p.warning.textContent = '请输入主题名称。'
        return
      }
      const label = old.href ? '[' + value.replaceAll(']', '\\]') + ']' + old.href : value
      lines[pos] = old.start + old.check + label + old.end
      updateCode(ctx, lines.join('\n'))
    },
    false,
    (body) => {
      const tools = dom('div', 'flex flex-wrap items-center gap-1 mt-3')
      const add = (label, fn) => tools.append(button(label, fn))
      const end = after(nodes, node, lines.length),
        i = nodes.indexOf(node)
      const parent = nodes
        .slice(0, i)
        .reverse()
        .find((n) => n.depth < node.depth)
      const prev = nodes
        .slice(0, i)
        .reverse()
        .find((n) => n.depth <= node.depth)
      const next = nodes.find((n) => n.line - 1 === end)
      add('添加子主题', () => {
        lines.splice(end, 0, (ctx.indent || '') + '  '.repeat(node.depth) + '- 新主题')
        updateCode(ctx, lines.join('\n'))
      })
      if (node.depth && prev?.depth === node.depth) {
        add('上移', () => moveTopic(ctx, nodes, node, prev, 'before'))
        add('缩进', () => moveTopic(ctx, nodes, node, prev, 'child'))
      }
      if (node.depth && next?.depth === node.depth)
        add('下移', () => moveTopic(ctx, nodes, node, next, 'after'))
      if (parent?.depth) add('减少缩进', () => moveTopic(ctx, nodes, node, parent, 'after'))
      add(old.check ? '取消待办' : '设为待办', () => {
        lines[pos] =
          old.start + (old.check ? '' : '[ ] ') + lines[pos].slice(old.start.length + old.check.length)
        updateCode(ctx, lines.join('\n'))
      })
      if (node.depth) {
        const remove = button(
          '删除',
          () => {
            if (remove.textContent === '删除') {
              remove.textContent = end - pos > 1 ? '确认删除此分支' : '确认删除'
              return
            }
            lines.splice(pos, end - pos)
            updateCode(ctx, lines.join('\n'))
          },
          'action text-red-600',
        )
        tools.append(remove)
      }
      body.append(tools)
    },
  )
}
