import * as Y from 'yjs'
import { EditorState, Compartment } from '@codemirror/state'
import { EditorView, keymap, placeholder } from '@codemirror/view'
import { defaultKeymap } from '@codemirror/commands'
import { markdown, markdownLanguage } from '@codemirror/lang-markdown'
import { inlineMath, richBlocks } from './rich.js'
import { HighlightStyle, syntaxHighlighting } from '@codemirror/language'
import { tags } from '@lezer/highlight'
import { yCollab, yUndoManagerKeymap } from 'y-codemirror.next'
import { base, unbase } from './crypto.js'

// Bridge Block's encrypted per-peer cursors to the awareness API used by CodeMirror.
export function presence(doc, changed) {
  const peers = new Map()
  const listeners = new Set()
  const local = {}
  const notify = (updated, removed) => {
    for (const listener of listeners) listener({ added: [], updated, removed })
  }
  return {
    doc,
    on(_, fn) {
      listeners.add(fn)
    },
    off(_, fn) {
      listeners.delete(fn)
    },
    getLocalState: () => local,
    getStates: () => peers,
    setLocalStateField(field, value) {
      local[field] = value
      changed()
    },
    cursor() {
      if (!local.cursor) return {}
      return {
        caretRelPos: base(Y.encodeRelativePosition(local.cursor.head)),
        selRelPos: base(Y.encodeRelativePosition(local.cursor.anchor)),
      }
    },
    receive({ peerId, name, colorHex, caretRelPos, selRelPos }) {
      const color = /^#[a-f0-9]{6}$/i.test(colorHex) ? colorHex : '#547dd0'
      const cursor = caretRelPos
        ? {
            head: Y.decodeRelativePosition(unbase(caretRelPos)),
            anchor: Y.decodeRelativePosition(unbase(selRelPos || caretRelPos)),
          }
        : null
      const joined = !peers.has(peerId)
      peers.set(peerId, { cursor, user: { name: String(name || '访客').slice(0, 32), color } })
      notify([peerId], [])
      return joined
    },
    remove(id) {
      const removed = id ? [id] : [...peers.keys()]
      for (const key of removed) peers.delete(key)
      notify([], removed)
    },
  }
}

const highlight = HighlightStyle.define([
  { tag: tags.heading1, fontSize: '1.45em', fontWeight: '700' },
  { tag: tags.heading2, fontSize: '1.25em', fontWeight: '650' },
  { tag: [tags.heading, tags.strong], fontWeight: '650' },
  { tag: tags.emphasis, fontStyle: 'italic' },
  { tag: [tags.link, tags.url], color: 'var(--color-link)' },
  { tag: tags.processingInstruction, color: 'var(--color-muted)' },
  { tag: tags.monospace, fontFamily: 'ui-monospace, monospace', fontSize: '0.9em' },
])

export function editor(text, awareness, previews) {
  const access = new Compartment()
  const history = new Y.UndoManager(text, { trackedOrigins: new Set() })
  const dock = document.querySelector('#dock')
  const tools = document.querySelector('#tools')
  const undo = tools.querySelector('[data-action=undo]')
  const redo = tools.querySelector('[data-action=redo]')
  const updateButtons = () => {
    undo.disabled = !history.canUndo()
    redo.disabled = !history.canRedo()
  }
  history.on('stack-item-added', updateButtons)
  history.on('stack-item-popped', updateButtons)
  updateButtons()
  const view = new EditorView({
    parent: document.querySelector('#editor'),
    doc: text.toString(),
    extensions: [
      EditorView.lineWrapping,
      EditorView.contentAttributes.of({ 'aria-label': '笔记正文', spellcheck: 'false' }),
      EditorView.scrollMargins.of(() => ({ top: 80, bottom: 100 })),
      markdown({ base: markdownLanguage, extensions: [inlineMath], completeHTMLTags: false }),
      richBlocks(previews, history),
      syntaxHighlighting(highlight),
      placeholder('开始写作…'),
      access.of([EditorState.readOnly.of(true), EditorView.editable.of(false)]),
      keymap.of([{ key: 'Mod-b', run: () => format('bold') }, ...defaultKeymap]),
      yCollab(text, awareness, { undoManager: history }),
    ],
  })
  previews.changed = () => view.dispatch({ effects: previews.refresh.of(null) })
  function format(action) {
    const { state } = view
    if (state.readOnly) return false
    const { from, to } = state.selection.main
    const { doc } = state
    history.stopCapturing()
    if (action === 'undo' || action === 'redo') {
      history[action]()
    } else if (action === 'bold') {
      const wrapped =
        from >= 2 && doc.sliceString(from - 2, from) === '**' && doc.sliceString(to, to + 2) === '**'
      const mark = wrapped ? '' : '**'
      const delta = wrapped ? -2 : 2
      view.dispatch({
        changes: {
          from: wrapped ? from - 2 : from,
          to: wrapped ? to + 2 : to,
          insert: mark + doc.sliceString(from, to) + mark,
        },
        selection: { anchor: from + delta, head: to + delta },
        scrollIntoView: true,
      })
    } else {
      const prefix = { heading: '## ', list: '- ', task: '- [ ] ' }[action]
      if (!prefix) return false
      const changes = []
      const last = doc.lineAt(Math.max(from, to - 1)).number
      for (let i = doc.lineAt(from).number; i <= last; i++) {
        const line = doc.line(i)
        const current = line.text.match(/^(?:#{1,6} |[-*] (?:\[[ xX]\] )?)/)?.[0] ?? ''
        changes.push({
          from: line.from,
          to: line.from + current.length,
          insert: current === prefix ? '' : prefix,
        })
      }
      const changeSet = state.changes(changes)
      view.dispatch({
        changes: changeSet,
        selection: { anchor: changeSet.mapPos(from, 1), head: changeSet.mapPos(to, 1) },
        scrollIntoView: true,
      })
    }
    history.stopCapturing()
    view.focus()
    return true
  }
  for (const icon of tools.querySelectorAll('svg')) icon.setAttribute('viewBox', '0 0 24 24')
  tools.addEventListener('pointerdown', (event) => event.preventDefault())
  tools.addEventListener('click', (event) => {
    const button = event.target.closest('button')
    if (button) format(button.dataset.action)
  })
  // Safari overlays the visual viewport with its keyboard instead of resizing the page.
  const viewport = window.visualViewport
  function reposition() {
    if (!viewport) return
    const inset = Math.max(0, window.innerHeight - viewport.height - viewport.offsetTop)
    dock.style.setProperty('--keyboard', `${inset}px`)
  }
  viewport?.addEventListener('resize', reposition)
  viewport?.addEventListener('scroll', reposition)
  reposition()
  return (editable) => {
    dock.hidden = !editable
    view.dispatch({
      effects: access.reconfigure(
        editable
          ? keymap.of(yUndoManagerKeymap)
          : [EditorState.readOnly.of(true), EditorView.editable.of(false)],
      ),
    })
  }
}
