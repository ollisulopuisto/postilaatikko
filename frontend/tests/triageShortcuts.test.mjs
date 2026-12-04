// ⌘D cycles triage views and ⌘§ toggles the folder tree (#448, owner 2026-12-04).
import test from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import ts from 'typescript'

const registry = readFileSync(new URL('../src/lib/keyboard/registry.ts', import.meta.url), 'utf8')
const entry = (id) => registry.split('\n').find((line) => line.includes(`id: '${id}'`) && line.includes('combos'))

test('⌘§ toggles the folder tree and ⌘D cycles triage', () => {
  assert.match(entry('app.folders'), /combos: \['Mod\+§'\]/)
  assert.match(entry('list.triageCycle'), /combos: \['Mod\+d'\]/)
})

test('triage cycle goes Kaikki → Lukemattomat → Vaatii minua → Kaikki', async () => {
  const source = readFileSync(new URL('../src/lib/list/triageCycle.ts', import.meta.url), 'utf8')
  const { outputText } = ts.transpileModule(source, { compilerOptions: { module: ts.ModuleKind.ESNext, target: ts.ScriptTarget.ES2022 } })
  const { nextTriageView } = await import(`data:text/javascript;base64,${Buffer.from(outputText).toString('base64')}`)
  assert.equal(nextTriageView('all'), 'unread')
  assert.equal(nextTriageView('unread'), 'needsMe')
  assert.equal(nextTriageView('needsMe'), 'all')
  // From a view outside the cycle (Later), ⌘D starts over at Kaikki.
  assert.equal(nextTriageView('readLater'), 'all')
})
