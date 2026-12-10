import { test } from 'node:test'
import assert from 'node:assert/strict'
import ts from 'typescript'
import { readFile } from 'node:fs/promises'
const source = await readFile(new URL('../src/lib/sidebar/cards.ts', import.meta.url), 'utf8')
const { outputText } = ts.transpileModule(source, { compilerOptions: { module: ts.ModuleKind.ESNext, target: ts.ScriptTarget.ES2022 } })
const { normalizeCards, setQuickBadge, badgeText, BADGE_COLORS } = await import(`data:text/javascript;base64,${Buffer.from(outputText).toString('base64')}`)
const rail = await readFile(new URL('../src/lib/components/rail/ExtensionRail.svelte', import.meta.url), 'utf8')
const entries = [{ id: 'folder:a', kind: 'folder', name: 'Gmail ilman github' }]

test('a custom badge is saved, survives a reload, and is cleared by an empty value', () => {
  const state = normalizeCards('', entries)
  const next = setQuickBadge(state, 'folder:a', { text: 'gh', color: BADGE_COLORS[2] })
  assert.deepEqual(next.badges['folder:a'], { text: 'GH', color: BADGE_COLORS[2] })
  assert.deepEqual(normalizeCards(JSON.stringify(next), entries).badges['folder:a'], { text: 'GH', color: BADGE_COLORS[2] })
  assert.equal(setQuickBadge(next, 'folder:a', {}).badges['folder:a'], undefined)
})

test('badge text keeps two characters, an emoji counts as one, colours come from the palette', () => {
  assert.equal(badgeText('abc'), 'AB')
  assert.equal(badgeText(' 📬x '), '📬X')
  assert.equal(badgeText('👨‍👩‍👧'), '👨‍👩‍👧')
  const saved = JSON.stringify({ badges: { 'folder:a': { text: 'xyz', color: 'url(evil)' }, 'folder:gone': { text: 'Q' } } })
  const badges = normalizeCards(saved, entries).badges
  assert.deepEqual(badges['folder:a'], { text: 'XY' })
  assert.equal(badges['folder:gone'], undefined)
})

test('the rail uses the custom badge and offers an edit item in its context menu', () => {
  assert.match(rail, /nav\.state\.badges/)
  assert.match(rail, /navigation\.editBadge/)
})
