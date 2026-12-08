import { test } from 'node:test'
import assert from 'node:assert/strict'
import ts from 'typescript'
import { readFile } from 'node:fs/promises'
const source = await readFile(new URL('../src/lib/sidebar/cards.ts', import.meta.url), 'utf8')
const { outputText } = ts.transpileModule(source, { compilerOptions: { module: ts.ModuleKind.ESNext, target: ts.ScriptTarget.ES2022 } })
const { normalizeCards, addQuickEntry, matchVirtualFolders } = await import(`data:text/javascript;base64,${Buffer.from(outputText).toString('base64')}`)
const panel = await readFile(new URL('../src/lib/components/sidebar/Sidebar.svelte', import.meta.url), 'utf8')

test('a new virtual folder is put on the rail once, and never past the ten-slot limit', () => {
  const state = { ...normalizeCards('', []), quick: ['a'] }
  assert.deepEqual(addQuickEntry(state, 'virtual:x').quick, ['a', 'virtual:x'])
  assert.deepEqual(addQuickEntry(addQuickEntry(state, 'virtual:x'), 'virtual:x').quick, ['a', 'virtual:x'])
  const full = { ...state, quick: Array.from({ length: 10 }, (_, i) => `q${i}`) }
  assert.equal(addQuickEntry(full, 'virtual:x'), full)
})

test('the folder search filters virtual folders by name, case-insensitively', () => {
  const folders = [{ id: '1', name: 'Peliteoria lukemattomat' }, { id: '2', name: 'Laskut' }]
  assert.deepEqual(matchVirtualFolders(folders, '').map(f => f.id), ['1', '2'])
  assert.deepEqual(matchVirtualFolders(folders, ' PELI ').map(f => f.id), ['1'])
})

test('the all-folders panel lists virtual folders (the only place the wide layout shows them)', () => {
  const start = panel.indexOf('sidebar-all-folders-panel')
  assert.ok(start > 0)
  assert.match(panel.slice(start), /data-virtual-folder-row/)
})
