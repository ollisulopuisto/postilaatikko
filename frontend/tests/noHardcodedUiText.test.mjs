import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFile, readdir } from 'node:fs/promises'
import { join, relative } from 'node:path'

// Owner 2026-12-11: no visible UI text is written into components. It comes
// from the locale files (and command names from the command registry), so
// the UI stays in one language and one vocabulary. Product, protocol and
// theme names are not translated and are allowed here.
const ALLOWED = new Set([
  'Google', 'Microsoft', 'PGP', 'S/MIME', 'Aerion', 'Client ID', 'Client Secret', 'OAuth', 'IMAP', 'SMTP', 'CardDAV', 'Gmail',
  'Promise', // TypeScript generics in <script> blocks, not text
])
const root = new URL('../src/', import.meta.url).pathname
async function* svelteFiles(dir) {
  for (const entry of await readdir(dir, { withFileTypes: true })) {
    const p = join(dir, entry.name)
    if (entry.isDirectory()) { if (entry.name !== 'node_modules') yield* svelteFiles(p) }
    else if (entry.name.endsWith('.svelte')) yield p
  }
}
const attr = /\b(label|title|aria-label|placeholder|alt)="([^"{}]*[A-Za-zÄÖÅäöå][^"{}]*)"/g
const textNode = />\s*([A-ZÄÖ][A-Za-zÄÖÅäöå ,.!?'’…-]{2,})\s*</g
const toast = /\bmessage:\s*'([A-ZÄÖ][^']*\s[^']*)'/g

test('components contain no hard-coded visible text', async () => {
  const found = []
  for await (const file of svelteFiles(root)) {
    const lines = (await readFile(file, 'utf8')).split('\n')
    lines.forEach((line, i) => {
      const t = line.trim()
      if (t.startsWith('//') || t.startsWith('<!--') || t.startsWith('*')) return
      for (const re of [attr, textNode, toast]) {
        for (const m of line.matchAll(re)) {
          const value = (m[2] ?? m[1]).trim()
          if (!value || ALLOWED.has(value) || value.startsWith('mdi:') || /^[a-z0-9@._:/-]+$/i.test(value) && !value.includes(' ') && value === value.toLowerCase()) continue
          if (/^[\w.+-]+@[\w.-]+(, ?@?[\w.-]+)*$/.test(value)) continue // example addresses
          found.push(`${relative(root, file)}:${i + 1}: ${value}`)
        }
      }
    })
  }
  assert.deepEqual(found, [], 'move these into the locale files:\n' + found.join('\n'))
})
