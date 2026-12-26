// What the app says is in the user's language: a text written straight into the
// code is English for everybody. Undo said "Undoing..." in Finnish for months.
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readdir, readFile } from 'node:fs/promises'
import { fileURLToPath } from 'node:url'
import { join, relative } from 'node:path'
import { parse } from 'svelte/compiler'

const root = fileURLToPath(new URL('../..', import.meta.url))
async function sources(folder) {
  const found = []
  for (const entry of await readdir(folder, { withFileTypes: true })) {
    const path = join(folder, entry.name)
    if (entry.isDirectory()) { if (!['node_modules', 'locales', 'wailsjs', 'dist'].includes(entry.name)) found.push(...await sources(path)) }
    else if (/\.(svelte|ts)$/.test(entry.name) && !/\.test\.ts$/.test(entry.name)) found.push(path)
  }
  return found
}

// Words left when the values of a template are taken out.
const words = text => /[A-Za-z]{3,}/.test(text.replace(/\$\{(?:[^{}]|\{[^{}]*\})*\}/g, ''))
const SPOKEN = [
  /\btoasts\.(?:success|error|info|warning)\(\s*(['"`])((?:(?!\1).)*)\1/gs, // toasts.error('…')
  /\bmessage:\s*(['"`])([A-Z](?:(?!\1).)*)\1/gs,                             // addToast({ message: '…' })
  /\bconfirm\(\s*(['"`])((?:(?!\1).)*)\1/gs,
]

// The text between tags. Attributes and styles are not read, nor what is to be
// typed as it is, such as a command.
function markupText(node, out = []) {
  if (Array.isArray(node)) { for (const item of node) markupText(item, out); return out }
  if (!node || typeof node !== 'object' || ['Attribute', 'StyleDirective'].includes(node.type) || ['code', 'pre'].includes(node.name)) return out
  if (node.type === 'Text') out.push(node.data)
  for (const [key, value] of Object.entries(node)) if (key !== 'type') markupText(value, out)
  return out
}

// What Google and Microsoft call them on their own pages, in every language.
const NAMES = new Set(['Client ID', 'Client Secret'])

export function untranslated(code, isSvelte = true) {
  const found = []
  for (const pattern of SPOKEN) for (const [, , text] of code.matchAll(pattern)) if (words(text)) found.push(text.trim())
  // Two words or more: one word can be a name, such as "PGP" or "Gmail".
  if (isSvelte) for (const text of markupText(parse(code, { modern: true }).fragment)) if (/[A-Za-z]{2,},? +[a-zA-Z]{2,}/.test(text) && !NAMES.has(text.trim())) found.push(text.trim())
  return found
}

test('the check finds what it is for, and leaves translated texts alone', () => {
  assert.deepEqual(untranslated("toasts.error('Not saved')", false), ['Not saved'])
  assert.deepEqual(untranslated('toasts.success(`${label} is now on`)', false), ['${label} is now on'])
  assert.deepEqual(untranslated('<script></script><p class="a {b ? \'c\' : \'\'}">No results for "{q}"</p>'), ['No results for "'])
  assert.deepEqual(untranslated('<p title="Not seen here">\n  Two words\n</p>'), ['Two words'])
  assert.deepEqual(untranslated("toasts.error($_('a.b')); toasts.error(`${a}: ${b}`); const x = { message: String(e) }; <p>{$_('a.b')}</p>", false), [])
  assert.deepEqual(untranslated("<p>{$_('a.b')} · PGP</p>"), [])
})

test('no message, question or paragraph is written straight into the code', async () => {
  const files = (await Promise.all(['frontend/src', 'extensions'].map(folder => sources(join(root, folder))))).flat()
  assert.ok(files.length > 200, `only ${files.length} files read`)
  const found = []
  for (const file of files) for (const text of untranslated(await readFile(file, 'utf8'), file.endsWith('.svelte'))) found.push(`${relative(root, file)}: ${text.replace(/\s+/g, ' ')}`)
  assert.deepEqual(found, [])
})
