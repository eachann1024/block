import { sha256 } from '@noble/hashes/sha2.js'
import { baseURL, encode } from './crypto.js'

export function codeKey({ lang, code, indent }) {
  if (indent) {
    const padding = new RegExp(`^ {0,${indent.length}}`, 'gm')
    code = code.replace(padding, '')
  }
  return baseURL(sha256(encode(`code\x00${lang}\x00${code}`)))
}
export function assetKey(src) {
  let name = src.trim()
  try {
    name = decodeURIComponent(name)
  } catch {}
  return baseURL(sha256(encode(`asset\x00${name}`)))
}

// The editor requests only visible block digests. Rendered bytes are scoped to
// this tab, never added to Y.Text, browser storage or the relay's document log.
export class PreviewStore {
  constructor(send) {
    this.send = send
  }
  catalog = {}
  generation = 0
  online = false
  next = 0
  waiting = new Map()
  queue = []
  cache = new Map()
  size = 0
  resume() {
    this.online = true
    this.generation++
    this.refreshCatalog()
    this.changed?.()
    this.poll = setInterval(() => this.refreshCatalog(), 20000)
  }
  async refreshCatalog() {
    const catalog = await this.load('catalog')
    if (this.online && catalog?.languages && JSON.stringify(this.catalog) !== JSON.stringify(catalog)) {
      this.catalog = catalog
      this.changed?.()
    }
  }
  pause(ended) {
    this.online = false
    clearInterval(this.poll)
    for (const entry of [...this.queue, ...this.waiting.values()]) {
      clearTimeout(entry.timer)
      this.cache.delete(entry.id)
      entry.resolve(null)
    }
    this.waiting.clear()
    this.queue.length = 0
    if (ended) {
      this.cache.clear()
      this.size = 0
    }
  }
  load(key, version = '') {
    const id = key + version
    const found = this.cache.get(id)
    if (found) return found.promise
    if (!this.online) return Promise.resolve(null)
    const entry = { id, key }
    entry.promise = new Promise((resolve) => {
      entry.resolve = resolve
    })
    this.cache.set(id, entry)
    this.queue.push(entry)
    queueMicrotask(() => this.pump())
    return entry.promise
  }
  pump() {
    while (this.online && this.waiting.size < 4 && this.queue.length) {
      const entry = this.queue.shift(),
        seq = ++this.next
      this.waiting.set(seq, entry)
      entry.timer = setTimeout(() => this.accept(seq, null), 12000)
      this.send(seq, entry.key)
    }
  }
  accept(seq, payload) {
    const entry = this.waiting.get(seq)
    if (!entry) return
    this.waiting.delete(seq)
    clearTimeout(entry.timer)
    // A peer's document change can arrive just before the host applies it.
    // Reuse the in-flight promise for one retry before falling back to source.
    if (this.online && entry.key !== 'catalog' && !entry.retried && (!payload || payload.byteLength === 2)) {
      entry.retried = true
      this.waiting.set(seq, entry)
      entry.timer = setTimeout(() => {
        this.waiting.delete(seq)
        this.queue.push(entry)
        this.pump()
      }, 350)
      return
    }
    let view
    try {
      if (payload) view = JSON.parse(new TextDecoder().decode(payload))
    } catch {}
    if (!view || !Object.keys(view).length || entry.key === 'catalog') this.cache.delete(entry.id)
    else {
      entry.size = payload.byteLength
      this.size += entry.size
      for (const [id, old] of this.cache) {
        if (this.cache.size <= 128 && this.size <= 24 * 1024 * 1024) break
        if (old.size) {
          this.size -= old.size
          this.cache.delete(id)
        }
      }
    }
    entry.resolve(view)
    this.pump()
  }
}
