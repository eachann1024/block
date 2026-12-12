import { StateEffect, StateField } from '@codemirror/state'
import { Decoration, EditorView, WidgetType } from '@codemirror/view'
import { syntaxTree, ensureSyntaxTree } from '@codemirror/language'
import { codeKey } from './previews.js'
import { mountBlock, changeBlock, editSource, dom, button } from './widgets.js'

const replace = (widget, block = false) => Decoration.replace({ widget, block })
const hide = Decoration.replace({})
const mark = (className) => Decoration.mark({ class: className })
const aliases = { 'mind-map': 'mindmap', mmd: 'mermaid', latex: 'math', tex: 'math', katex: 'math' }

// Positions are resolved against the current editor, including after other
// people insert text earlier in the note. Edits never use saved line numbers.
class BlockWidget extends WidgetType {
  constructor(store, data, source, inline, readOnly) {
    super()
    this.store = store
    this.data = data
    this.source = source
    this.inline = inline
    this.version =
      data.fenced && Object.hasOwn(store.catalog.languages ?? {}, data.lang)
        ? store.catalog.languages[data.lang]
        : undefined
    if (data.lang === 'mindmap' && store.catalog.layouts) {
      this.version = store.catalog.layouts[codeKey(data)]
    }
    this.readOnly = readOnly
    this.generation = store.generation
  }
  eq(other) {
    return (
      other.source === this.source &&
      other.readOnly === this.readOnly &&
      this.inline === other.inline &&
      other.version === this.version &&
      other.generation === this.generation &&
      other.data.lang === this.data.lang
    )
  }
  toDOM(view) {
    const box = dom(this.inline ? 'span' : 'div', this.inline ? 'inline-block-preview' : 'block-preview')
    box.contentEditable = 'false'
    const data = this.data
    const ctx = {
      view,
      box,
      store: this.store,
      source: this.source,
      version: this.version,
      ...data,
      readOnly: view.state.readOnly,
    }
    if (!data.fenced && data.lang === 'task') {
      const checked = /\[[xX]\]/.test(this.source)
      const toggle = button(
        checked ? '标为未完成' : '标为完成',
        () => changeBlock(ctx, this.source.replace(/\[[xX ]\]/, checked ? '[ ]' : '[x]')),
        'check-button',
      )
      toggle.setAttribute('role', 'checkbox')
      toggle.setAttribute('aria-checked', String(checked))
      toggle.disabled = ctx.readOnly
      box.append(toggle)
    } else if (!data.fenced && data.lang === 'bullet') box.append(dom('span', 'bullet', '•'))
    else {
      box.dataset.block = data.lang
      const fallback = () => {
        box.replaceChildren(dom('pre', 'source-preview', data.code ?? this.source))
        if (!ctx.readOnly) box.append(button('编辑源码', () => editSource(ctx), 'source-edit'))
      }
      mountBlock(ctx).catch(fallback)
    }
    return box
  }
}

export const inlineMath = {
  defineNodes: ['InlineMath'],
  parseInline: [
    {
      name: 'InlineMath',
      parse(cx, next, pos) {
        if (
          next !== 36 ||
          cx.char(pos - 1) === 36 ||
          cx.char(pos + 1) === 36 ||
          /\s/.test(cx.slice(pos + 1, pos + 2))
        )
          return -1
        for (let end = pos + 1; end < cx.end && end - pos < 4096; end++) {
          if (cx.char(end) === 10) break
          if (cx.char(end) === 92) {
            end++
            continue
          }
          if (cx.char(end) !== 36) continue
          if (end === pos + 1 || /\s/.test(cx.slice(end - 1, end)) || /[\d$]/.test(cx.slice(end + 1, end + 2)))
            break
          return cx.addElement(cx.elt('InlineMath', pos, end + 1))
        }
        return -1
      },
    },
  ],
}

function assetSource(raw) {
  const tag = /^\s*(?:<p\s+align=["'](?:left|center|right)["']>\s*)?<(img|video)\s+([^>]+)>/i.exec(raw)
  if (!tag) return null
  const attr = (name) => {
    const match = tag[2].match(new RegExp(`(?:^|\\s)${name}\\s*=\\s*(?:"([^"]*)"|'([^']*)'|([^\\s>]+))`, 'i'))
    return (match?.[1] || match?.[2] || match?.[3] || '')
      .replaceAll('&amp;', '&')
      .replaceAll('&quot;', '"')
      .replaceAll('&#39;', "'")
  }
  const src = attr('src')
  return src ? { lang: 'asset', src, alt: attr('alt'), width: parseInt(attr('width')) } : null
}

function build(state, store) {
  const doc = state.doc,
    ranges = []
  const tree = ensureSyntaxTree(state, doc.length, 35) ?? syntaxTree(state)
  const code = (a, b) => doc.sliceString(a, b)
  const style = (from, cls) => ranges.push(Decoration.line({ class: cls }).range(doc.lineAt(from).from))
  const conceal = (from, to) => {
    if (from < to) ranges.push(hide.range(from, to))
  }
  const widget = (from, to, data, inline = false) => {
    if (to > from)
      ranges.push(
        replace(new BlockWidget(store, data, code(from, to), inline, state.readOnly), !inline).range(from, to),
      )
  }
  const decorations = store.catalog.decorations ?? []
  function decorate(start, end) {
    const raw = code(start, end)
    let callout = raw.match(/^>\s*\[!(NOTE|TIP|IMPORTANT|WARNING|CAUTION)\]/i)?.[1]?.toLowerCase()
    if (callout) {
      const pos = raw.indexOf('[')
      conceal(start + pos, start + raw.indexOf(']') + 1)
    }
    const target = callout ? 'callout' : raw.startsWith('>') ? 'quote' : 'paragraph'
    for (const d of decorations) {
      if (d.kind !== target) continue
      const comment = raw.match(/(?<!\\)<!--\s*([^\s]+?)(?:\s+.*?)?\s*-->/)
      const legacy = raw.match(/\[([^\s\]]+)\]/)
      let kind
      if (comment && (comment[1] === d.signature || comment[1].startsWith(d.signature + ':'))) {
        kind = comment[1].slice(d.signature.length + 1)
        conceal(start + comment.index, start + comment.index + comment[0].length)
      } else if (d.legacy && legacy?.[1].startsWith(d.legacy + ':')) {
        kind = legacy[1].slice(d.legacy.length + 1)
        conceal(start + legacy.index, start + legacy.index + legacy[0].length)
      } else continue
      callout = d.byKind?.[kind] || d.callout || 'warning'
      const text = raw.replace(/(^>\s*|<!--.*?-->|\[![A-Z]+\])/gim, '').trim()
      if (!text && d.placeholder) {
        ranges.push(
          Decoration.line({ attributes: { 'data-placeholder': d.placeholder } }).range(doc.lineAt(start).from),
        )
      }
      break
    }
    if (!callout && raw[0] !== '>') return
    for (let n = doc.lineAt(start).number; n <= doc.lineAt(end).number; n++) {
      const line = doc.line(n)
      style(line.from, callout ? `callout callout-${callout}` : 'quote')
      if (callout && /^>\s*(?:<!--.*-->|\[![A-Z]+\])\s*$/i.test(line.text)) style(line.from, 'callout-head')
    }
  }
  tree.iterate({
    enter(ref) {
      const { name, from, to } = ref
      const raw = () => code(from, to)
      const line = () => doc.lineAt(from)
      if (name === 'InlineMath') {
        widget(
          from,
          to,
          { lang: 'math', code: raw().slice(1, -1), prefix: '$', suffix: '$', inlineMath: true },
          true,
        )
        return false
      }
      if (name === 'FencedCode') {
        const first = line(),
          last = doc.lineAt(to)
        const start = first.text.match(/^( {0,3})(`{3,}|~{3,})\s*([^\s`]*)/)
        if (!start || first.number === last.number || !last.text.trim().startsWith(start[2])) return false
        let lang = start[3].toLowerCase()
        lang = Object.hasOwn(aliases, lang) ? aliases[lang] : lang
        const body = code(first.to + 1, Math.max(first.to + 1, last.from - 1))
        widget(first.from, last.to, {
          fenced: true,
          lang: lang || 'plaintext',
          code: body,
          indent: start[1],
          prefix: first.text + '\n',
          suffix: '\n' + last.text,
        })
        return false
      }
      if (name === 'CodeBlock') return false
      if (name === 'HorizontalRule') {
        style(from, 'rule')
        conceal(from, to)
        return false
      }
      if (name === 'Table') {
        widget(from, to, { lang: 'table', code: raw() })
        return false
      }
      if (name === 'Blockquote') {
        decorate(from, to)
        return
      }
      if (name === 'Paragraph' || name === 'HTMLBlock' || name === 'CommentBlock') {
        const source = raw()
        if (/^\$\$[\s\S]+\$\$$/.test(source)) {
          widget(from, to, { lang: 'math', code: source.slice(2, -2), prefix: '$$', suffix: '$$' })
          return false
        }
        const asset = assetSource(source)
        if (asset && /^(?:<p [^>]*>\s*)?<(?:img|video)\s+[^>]*>(?:<\/video>)?\s*(?:<\/p>)?$/i.test(source)) {
          widget(from, to, asset)
          return false
        }
        if (
          decorations.length &&
          ref.node.parent?.name !== 'Blockquote' &&
          (source.includes('<!--') || source.startsWith('['))
        )
          decorate(from, to)
      }
      if (name.startsWith('ATXHeading')) style(from, 'heading h' + name.at(-1))
      if (name === 'HeaderMark' || name === 'QuoteMark') {
        conceal(from, to + (code(to, to + 1) === ' ' ? 1 : 0))
        return
      }
      if (name === 'ListMark') {
        const task = ref.node.nextSibling?.getChild('TaskMarker')
        if (task) {
          widget(from, task.to, { lang: 'task' }, true)
          if (/\[[xX]\]/.test(code(task.from, task.to))) style(from, 'done-line')
        } else if (/^[-*+]$/.test(raw())) widget(from, to, { lang: 'bullet' }, true)
        return
      }
      if (name === 'Image' || name === 'Link') {
        const url = ref.node.getChild('URL')
        if (!url) return false
        const src = code(url.from, url.to)
          .replace(/^<|>$/g, '')
          .replace(/\\([()])/g, '$1')
        const alt = raw().match(/^!?\[([^\]]*)\]/)?.[1] || ''
        if (name === 'Image' || /^(?:\.\/)?assets\//i.test(src)) {
          const single = line().text.trim() === raw()
          widget(from, to, { lang: 'asset', alt, src, download: name === 'Link' }, !single)
        } else if (/^https?:\/\//i.test(src) && alt) {
          conceal(from, from + 1)
          conceal(from + 1 + alt.length, to)
          ranges.push(
            Decoration.mark({
              tagName: 'a',
              class: 'web-link',
              attributes: { href: src, target: '_blank', rel: 'noreferrer noopener' },
            }).range(from + 1, from + 1 + alt.length),
          )
        }
        return false
      }
      if (
        name === 'StrongEmphasis' ||
        name === 'Emphasis' ||
        name === 'Strikethrough' ||
        name === 'InlineCode'
      ) {
        const cls = {
          StrongEmphasis: 'strong',
          Emphasis: 'emphasis',
          Strikethrough: 'strike',
          InlineCode: 'mono',
        }[name]
        ranges.push(mark(cls).range(from, to))
      }
      if (['EmphasisMark', 'StrikethroughMark', 'CodeMark'].includes(name)) conceal(from, to)
    },
  })
  return {
    all: Decoration.set(ranges, true),
    atomic: Decoration.set(
      ranges.filter((r) => r.value === hide || r.value.spec.widget),
      true,
    ),
  }
}

export function richBlocks(store, history) {
  const refresh = (store.refresh = StateEffect.define())
  store.history = history
  const field = StateField.define({
    create: (state) => build(state, store),
    update(value, tr) {
      if (
        tr.docChanged ||
        tr.startState.readOnly !== tr.state.readOnly ||
        tr.effects.some((e) => e.is(refresh)) ||
        syntaxTree(tr.startState) !== syntaxTree(tr.state)
      )
        return build(tr.state, store)
      return value
    },
    provide: (f) => [
      EditorView.decorations.from(f, (value) => value.all),
      EditorView.atomicRanges.of((view) => view.state.field(f).atomic),
    ],
  })
  return [
    field,
    EditorView.updateListener.of((update) => {
      const editing = store.editing
      if (editing && update.docChanged) {
        editing.from = update.changes.mapPos(editing.from, 1)
        editing.to = update.changes.mapPos(editing.to, -1)
      }
    }),
  ]
}
