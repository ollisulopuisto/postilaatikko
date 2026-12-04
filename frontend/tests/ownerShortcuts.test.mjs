// The keys the owner chose (#448, 2026-12-04). This is the ONE place that pins
// key names; other tests read the registry. Change a key here only when the
// owner asks for it.
import test from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import ts from 'typescript'

const registry = readFileSync(new URL('../src/lib/keyboard/registry.ts', import.meta.url), 'utf8')
const entry = (id) => registry.split('\n').find((line) => line.includes(`id: '${id}'`) && line.includes('combos'))

test('owner-chosen keys: ⌘D cycles triage, ⌘§ folders, ⌘⇧D detaches the composer', () => {
  assert.match(entry('app.folders'), /combos: \['Mod\+§'\]/)
  assert.match(entry('list.triageCycle'), /combos: \['Mod\+d'\]/)
  assert.match(entry('composer.detach'), /combos: \['Mod\+Shift\+d'\]/)
})

test('triage cycle goes Kaikki → Lukemattomat → Vaatii minua (Later queue) → Kaikki', async () => {
  const source = readFileSync(new URL('../src/lib/list/triageCycle.ts', import.meta.url), 'utf8')
  const { outputText } = ts.transpileModule(source, { compilerOptions: { module: ts.ModuleKind.ESNext, target: ts.ScriptTarget.ES2022 } })
  const { nextTriageView } = await import(`data:text/javascript;base64,${Buffer.from(outputText).toString('base64')}`)
  // Owner 2026-12-04: Vaatii minua IS the Later queue (read later + reply
  // later); the old unread-or-later "Odottaa minua" view is gone.
  assert.equal(nextTriageView('all'), 'unread')
  assert.equal(nextTriageView('unread'), 'readLater')
  assert.equal(nextTriageView('readLater'), 'all')
  // From a view outside the cycle, ⌘D starts over at Kaikki.
  assert.equal(nextTriageView('needsMe'), 'all')
})

test('the native menu labels are generated from the registry', async () => {
  const { execFileSync } = await import('node:child_process')
  // Exit 0 only when internal/nativemenu/catalog.json matches the registry.
  execFileSync(process.execPath, [new URL('../scripts/sync-native-menu-keys.mjs', import.meta.url).pathname, '--check'], { stdio: 'pipe' })
})

test('the view menu offers Vaatii minua once, as the Later queue', () => {
  const list = readFileSync(new URL('../src/lib/components/list/MessageList.svelte', import.meta.url), 'utf8')
  const options = list.slice(list.indexOf('const filterOptions = $derived(['), list.indexOf('])', list.indexOf('const filterOptions = $derived([')))
  assert.doesNotMatch(options, /value: 'needsMe'/)
  assert.match(options, /value: 'readLater', label: \$_\('messageList\.filterNeedsMe'\)/)
  const fi = JSON.parse(readFileSync(new URL('../src/lib/i18n/locales/fi.json', import.meta.url), 'utf8'))
  assert.equal(fi.messageList.filterNeedsMe, 'Vaatii minua')
})

test('Kaikki kansiot opens on Kaikki; ⌘D steps to Lukemattomat and Vaatii minua', () => {
  // Owner 2026-12-04: the all-folders view is the all-messages scope, not a
  // preset "unread or queued" view.
  const app = readFileSync(new URL('../src/App.svelte', import.meta.url), 'utf8')
  assert.doesNotMatch(app, /triage'\) triageStatus = 'needsMe'/)
})
