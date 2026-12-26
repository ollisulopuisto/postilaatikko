// The app is Postilaatikko. Upstream names (Aerion, Eterno) may stay in code
// comments and internal identifiers, but never in text the user sees: Svelte
// markup outside <script>/<style> and HTML comments, and every locale string.
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync, readdirSync, statSync } from 'node:fs'
import { join } from 'node:path'
import { parse } from 'svelte/compiler'

const UPSTREAM = /\b(aerion|eterno)\b/i
const src = new URL('../src/', import.meta.url).pathname
// The calendar and the contacts are extensions, with texts of their own.
const extensions = new URL('../../extensions/', import.meta.url).pathname

function files(dir, ext) {
  return readdirSync(dir).flatMap(name => {
    const path = join(dir, name)
    return statSync(path).isDirectory() ? files(path, ext) : path.endsWith(ext) ? [path] : []
  })
}

// Text nodes of the parsed markup: what the user reads. Script, style and
// comments are separate AST nodes, so they never reach this walk.
function visibleText(node, out = []) {
  if (!node || typeof node !== 'object') return out
  if (Array.isArray(node)) { for (const n of node) visibleText(n, out); return out }
  if (node.type === 'Text') out.push(node.data)
  for (const [key, value] of Object.entries(node)) if (key !== 'type') visibleText(value, out)
  return out
}

test('no upstream name in Svelte markup', () => {
  const hits = [...files(src, '.svelte'), ...files(extensions, '.svelte')].flatMap(path => {
    const { fragment } = parse(readFileSync(path, 'utf8'), { modern: true })
    return visibleText(fragment).filter(text => UPSTREAM.test(text)).map(text => `${path}: ${text.trim()}`)
  })
  assert.deepEqual(hits, [])
})

test('no upstream name in locale strings', () => {
  const hits = []
  const walk = (value, key, file) => {
    if (typeof value === 'string') { if (UPSTREAM.test(value)) hits.push(`${file} ${key}: ${value}`) }
    else if (value && typeof value === 'object') for (const [k, v] of Object.entries(value)) walk(v, key ? `${key}.${k}` : k, file)
  }
  const locales = [src, extensions].flatMap(folder => files(folder, '.json')).filter(path => path.includes('/i18n/locales/'))
  assert.ok(locales.length > 30, `only ${locales.length} files read`)
  for (const path of locales) walk(JSON.parse(readFileSync(path, 'utf8')), '', path)
  assert.deepEqual(hits, [])
})
