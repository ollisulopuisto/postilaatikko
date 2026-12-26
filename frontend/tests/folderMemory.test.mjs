// What a folder looks like when the user comes back to it, on the module the list uses.
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { loadModule } from './support/loadModule.mjs'

const visit = (count, more = {}) => ({ scrollTop: 40, selectedThreadId: 't1', focusedRowIdentity: 'row', totalCount: 200, filter: '', conversations: Array.from({ length: count }, (_, i) => ({ threadId: `t${i}` })), ...more })
const load = () => loadModule('components/list/folderMemory.ts')

test('a visit comes back with its place, how much was loaded, and the first fifty rows', async () => {
  const { rememberFolder, recallFolder } = await load()
  assert.equal(recallFolder('A:inbox', ''), undefined)
  rememberFolder('A:inbox', visit(120))
  const back = recallFolder('A:inbox', '')
  assert.deepEqual([back.loadedCount, back.conversations.length, back.scrollTop, back.selectedThreadId, back.totalCount], [120, 50, 40, 't1', 200])
  assert.equal(back.conversations[49].threadId, 't49')
})

test('rows of another filter are not shown as if they were this one', async () => {
  const { rememberFolder, recallFolder } = await load()
  rememberFolder('A:inbox', visit(3, { filter: 'unread' }))
  assert.equal(recallFolder('A:inbox', ''), undefined)
  assert.equal(recallFolder('A:inbox', 'unread').loadedCount, 3)
})

test('eight folders are kept; the one left alone longest goes first', async () => {
  const { rememberFolder, recallFolder } = await load()
  for (let i = 0; i < 8; i++) rememberFolder(`A:${i}`, visit(1))
  recallFolder('A:0', '')
  rememberFolder('A:8', visit(1))
  assert.equal(recallFolder('A:1', ''), undefined)
  for (const i of [0, 2, 3, 4, 5, 6, 7, 8]) assert.ok(recallFolder(`A:${i}`, ''), `folder ${i}`)
})
