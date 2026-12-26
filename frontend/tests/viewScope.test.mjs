// Which folder changes make the open list read itself again.
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { loadModule } from './support/loadModule.mjs'

const { viewHoldsFolder, viewDependsOnLater } = await loadModule('components/list/viewScope.ts')
const accounts = { A: { archiveFolderPath: 'My Archive', sentFolderPath: '' }, B: {} }
const folders = {
  inboxA: { accountId: 'A', type: 'inbox', path: 'INBOX' },
  keptA: { accountId: 'A', type: 'folder', path: 'My Archive' },
  archiveB: { accountId: 'B', type: 'archive', path: 'Archive' },
  otherB: { accountId: 'B', type: 'folder', path: 'My Archive' },
}
const virtual = { some: { folderMode: 'include', folderIds: ['inboxA'] }, allBut: { folderMode: 'exclude', folderIds: ['inboxA'] } }
const known = { account: id => accounts[id], folder: id => folders[id], virtualFolder: id => virtual[id] }
const real = { accountId: 'A', folderId: 'inboxA', isUnified: false, isVirtual: false, filterMode: '' }
const shared = folderId => ({ ...real, accountId: 'unified', folderId, isUnified: true })
const viewed = folderId => ({ ...real, accountId: 'virtual', folderId, isVirtual: true })
const holds = (view, accountId, folderId) => viewHoldsFolder(view, { accountId, folderId }, known)

test('a real folder is concerned by itself only', () => {
  assert.equal(holds(real, 'A', 'inboxA'), true)
  assert.equal(holds(real, 'A', 'keptA'), false)
  assert.equal(holds(real, 'B', 'inboxA'), false)
  assert.equal(holds({ ...real, accountId: null, folderId: null }, 'A', 'inboxA'), false)
})

test('a shared folder holds that folder of every account, also one the user chose for it', () => {
  assert.equal(holds(shared('inbox'), 'A', 'inboxA'), true)
  assert.equal(holds(shared('inbox'), 'B', 'archiveB'), false)
  assert.equal(holds(shared('archive'), 'B', 'archiveB'), true)
  assert.equal(holds(shared('archive'), 'A', 'keptA'), true)
  assert.equal(holds(shared('archive'), 'B', 'otherB'), false, "another account's choice of path")
  assert.equal(holds(shared('archive'), 'A', 'archiveB'), false, 'account and folder must agree')
  assert.equal(holds(shared('archive'), 'A', 'unknown'), false)
  assert.equal(holds(shared('inbox'), 'gone', 'inboxA'), false)
})

test('All folders is concerned by every folder of a known account', () => {
  assert.equal(holds(shared('triage'), 'A', 'unknown'), true)
  assert.equal(holds(shared('triage@A:quiet'), 'B', 'otherB'), true)
  assert.equal(holds(shared('triage'), 'gone', 'inboxA'), false)
})

test('a virtual folder is concerned by the folders it reads', () => {
  assert.equal(holds(viewed('some'), 'A', 'inboxA'), true)
  assert.equal(holds(viewed('some'), 'A', 'keptA'), false)
  assert.equal(holds(viewed('allBut'), 'A', 'inboxA'), false)
  assert.equal(holds(viewed('allBut'), 'A', 'keptA'), true)
  assert.equal(holds(viewed('deleted'), 'A', 'inboxA'), false)
})

test('Later matters to its own filters and its own shared folders', () => {
  for (const filterMode of ['needsMe', 'readLater', 'replyLater']) assert.equal(viewDependsOnLater({ ...real, filterMode }), true)
  for (const filterMode of ['', 'unread', 'starred']) assert.equal(viewDependsOnLater({ ...real, filterMode }), false)
  assert.equal(viewDependsOnLater(shared('readLater')), true)
  assert.equal(viewDependsOnLater(shared('inbox')), false)
  assert.equal(viewDependsOnLater({ ...real, folderId: 'readLater' }), false)
})
