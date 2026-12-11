import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'
const read = (p) => readFile(new URL(p, import.meta.url), 'utf8')
const catalog = JSON.parse(await read('../../internal/nativemenu/catalog.json'))
const registry = [await read('../src/lib/keyboard/registry.ts'), await read('../../extensions/calendar/frontend/keyboard/registry.ts'), await read('../../extensions/contacts/frontend/keyboard/registry.ts')].join('\n')
const labelOf = new Map([...registry.matchAll(/\{ id: '([^']+)'[^\n]*?label: '([^']+)'/g)].map(m => [m[1], m[2]]))
const get = (d, k) => k.split('.').reduce((o, p) => (o && typeof o === 'object' ? o[p] : undefined), d)

// Owner 2026-12-11: the menu bar speaks the app's language and uses the same
// names as the rest of the UI: a command by its registry label, anything
// else by a locale key. Only the system Window menu is left to macOS.
test('every menu-bar entry has a name in Finnish and English', async () => {
  // Extensions add their own dictionaries next to the app's, as at runtime.
  const merge = (a, b) => { for (const [k, v] of Object.entries(b)) a[k] = v && typeof v === 'object' && a[k] && typeof a[k] === 'object' ? merge(a[k], v) : v; return a }
  const load = async (loc) => [`../src/lib/i18n/locales/${loc}.json`, `../../extensions/calendar/frontend/i18n/locales/${loc}.json`, `../../extensions/contacts/frontend/i18n/locales/${loc}.json`]
    .reduce(async (acc, p) => merge(await acc, JSON.parse(await read(p))), Promise.resolve({}))
  const locales = { fi: await load('fi'), en: await load('en') }
  const missing = []
  const walk = (items, path) => {
    for (const item of items) {
      if (item.label === '-' || (item.label === 'Window' && !item.children)) continue
      const key = item.shortcutId ? labelOf.get(item.shortcutId) : item.labelKey
      for (const [loc, t] of Object.entries(locales)) if (!key || typeof get(t, key) !== 'string') missing.push(`${loc}: ${path}${item.label} (${key ?? 'no key'})`)
      if (item.children) walk(item.children, `${path}${item.label} > `)
    }
  }
  walk(catalog, '')
  assert.deepEqual(missing, [])
})

test('the app sends the translated names to the menu bar on every language change', async () => {
  const src = await read('../src/lib/nativeMenu.ts')
  assert.match(src, /EventsEmit\('native-menu:labels'/)
  assert.match(src, /_\.subscribe\(/)
})
