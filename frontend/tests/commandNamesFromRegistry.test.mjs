import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFile, readdir } from 'node:fs/promises'
import { join } from 'node:path'

// Owner 2026-12-11: a command has one name, its registry label
// (shortcuts.action.*). No other locale key may carry the same Finnish text
// and be used in a component, or the two copies drift apart (as "Vaatii
// minua" / "Käsittele myöhemmin" did). Long detail goes in shortcuts.hint.*.
// The keys below name something else that happens to share the word (a
// folder, a dialog question, a filter-rule option); new entries need a reason.
const NOT_THE_COMMAND = new Set([
  'common.delete', 'common.remove', 'viewer.delete', 'contextMenu.delete', 'security.removeButton', // generic delete buttons
  'common.search', 'attachment.open', 'messageList.markSectionRead', 'filters.actionMarkRead', 'filters.actionMove',
  'dialog.confirmDeletePermanently', 'pendingSend.replyAll',
  'settingsPanes.newMail', 'settingsPanes.markAsRead', // rows in Settings: mail that arrives, and when it counts as read
])
const root = new URL('../src/', import.meta.url).pathname
const flat = (d, p = '') => Object.entries(d).flatMap(([k, v]) => typeof v === 'object' ? flat(v, `${p}${k}.`) : [[p + k, v]])
async function sources(dir, out = []) {
  for (const e of await readdir(dir, { withFileTypes: true })) {
    const p = join(dir, e.name)
    if (e.isDirectory()) { if (!['node_modules', 'locales'].includes(e.name)) await sources(p, out) }
    else if (/\.(svelte|ts)$/.test(e.name)) out.push(await readFile(p, 'utf8'))
  }
  return out
}

test('every command is named by its registry label only', async () => {
  const fi = Object.fromEntries(flat(JSON.parse(await readFile(join(root, 'lib/i18n/locales/fi.json'), 'utf8'))))
  const registry = await readFile(join(root, 'lib/keyboard/registry.ts'), 'utf8')
  const code = (await sources(root)).join('\n')
  const labels = new Set([...registry.matchAll(/label: '(shortcuts\.action\.[A-Za-z0-9_]+)'/g)].map(m => m[1]))
  const clashes = []
  for (const key of labels) {
    const text = fi[key]?.trim().toLowerCase()
    if (!text) continue
    for (const [other, value] of Object.entries(fi)) {
      if (other === key || other.startsWith('shortcuts.') || NOT_THE_COMMAND.has(other)) continue
      if (String(value).trim().toLowerCase() === text && code.includes(`'${other}'`)) clashes.push(`${other} duplicates ${key} ("${fi[key]}")`)
    }
  }
  assert.deepEqual(clashes, [], 'use the registry label instead:\n' + clashes.join('\n'))
})
