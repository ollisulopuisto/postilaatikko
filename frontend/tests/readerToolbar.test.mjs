// Owner 2026-12-23: the reading pane shows at most nine commands; the rest go
// into the ⋯ menu. A new button has to replace an old one.
import { test } from 'node:test'
import assert from 'node:assert/strict'
import ts from 'typescript'
import { readFile } from 'node:fs/promises'
const read = path => readFile(new URL(`../src/${path}`, import.meta.url), 'utf8')
const { outputText } = ts.transpileModule(await read('lib/components/viewer/readerToolbar.ts'), { compilerOptions: { module: ts.ModuleKind.ESNext, target: ts.ScriptTarget.ES2022 } })
const { TOOLBAR_LIMIT, toolbarOverflow } = await import(`data:text/javascript;base64,${Buffer.from(outputText).toString('base64')}`)
const viewer = await read('lib/components/viewer/ConversationViewer.svelte')
const list = name => { const start = viewer.indexOf(`const ${name} = $derived`); return [...new Set([...viewer.slice(start, viewer.indexOf('\n  ])', start)).matchAll(/id: '(\w+)'/g)].map(m => m[1]))] }

test('no more than nine commands are always visible', () => {
  assert.equal(TOOLBAR_LIMIT, 9)
  // The bin has "Move to inbox" in Done's place, never both.
  const buttons = list('toolbarGroups').filter(id => id !== 'inbox')
  assert.deepEqual(buttons, ['done', 'delete', 'reply', 'replyAll', 'forward', 'star', 'read'])
  assert.ok(buttons.length + 2 <= TOOLBAR_LIMIT, 'with Later and Snooze')
})

test('Done is archive and mark as read, with its key, in the reader and on a row', async () => {
  assert.match(viewer, /id: 'done'[^\n]*shortcut: 'mail\.archiveAndMarkRead'[^\n]*run: archiveAndMarkRead/)
  const row = await read('lib/components/list/ConversationRow.svelte')
  assert.match(row.slice(row.indexOf('async function handleDoneClick')), /^[^]*?await archiveAndMarkReadWithUndo\(messageIds, folderId\)/)
  assert.doesNotMatch(viewer + row, /RemoveFromInboxWithUndo/)
})

test('what has no button is in the menu, once', () => {
  assert.deepEqual(list('toolbarMore'), ['archive', 'spam', 'conversation', 'traditional', 'expand', 'collapse', 'focus', 'print'])
})

test('a narrow pane moves buttons into the menu in order, only as many as it must', () => {
  const groups = [['done', 'archive', 'delete'], ['reply', 'replyAll', 'forward'], ['read']].map(ids => ids.map(id => ({ id })))
  const order = ['read', 'forward', 'replyAll', 'delete', 'archive']
  const at = width => [...toolbarOverflow(groups, order, width, 2)]
  assert.deepEqual(at(0), [], 'not measured yet')
  assert.deepEqual(at(900), [])
  assert.deepEqual(at(400), ['read'])
  assert.deepEqual(at(360), ['read', 'forward'])
  assert.deepEqual(at(100), order, 'Done and Reply always stay')
})
