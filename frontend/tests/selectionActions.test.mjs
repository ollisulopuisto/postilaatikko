// Which buttons the ticked mails get, on the module the list uses.
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'
import { loadModule } from './support/loadModule.mjs'

const { selectionActions } = await loadModule('components/list/selectionActions.ts')
const locale = async name => JSON.parse(await readFile(new URL(`../src/lib/i18n/locales/${name}.json`, import.meta.url), 'utf8'))
const mails = more => ({ hasUnread: true, hasUnstarred: true, allReadLater: false, queueReady: true, queueCount: 1, folderType: 'inbox', allMailSearch: false, ...more })
const actions = more => selectionActions(mails(more), key => key)
const ids = more => actions(more).map(item => item.id)
const one = (id, more) => actions(more).find(item => item.id === id)

test('an ordinary folder: read, later and snooze are in sight; delete is last', () => {
  assert.deepEqual(ids(), ['mail.markRead', 'mail.readLater', 'mail.snooze', 'mail.star', 'mail.moveTo', 'mail.archiveAndMarkRead', 'mail.spam', 'mail.trash'])
})

test('a button says what it will do to the mails as they are', () => {
  assert.equal(ids({ hasUnread: false })[0], 'mail.markUnread')
  assert.equal(one('mail.star').label, 'viewer.star')
  assert.equal(one('mail.star', { hasUnstarred: false }).label, 'viewer.removeStar')
  assert.equal(one('mail.readLater', { allReadLater: true }).label, 'readLater.remove')
})

test('Later and Snooze wait until every conversation is known', () => {
  assert.equal(one('mail.readLater', { queueReady: false }).disabled, true)
  assert.equal(one('mail.snooze', { queueReady: false }).disabled, true)
  assert.equal(one('mail.snooze', { queueCount: 0 }).disabled, true)
  assert.equal(one('mail.snooze', { folderType: 'snoozed' }).disabled, true)
  assert.deepEqual(actions().filter(item => item.disabled), [])
})

test('Trash can put mail back, and its delete says that it is for good', () => {
  assert.deepEqual(ids({ folderType: 'trash' }), ['mail.moveToInbox', 'mail.markRead', 'mail.readLater', 'mail.snooze', 'mail.star', 'mail.moveTo', 'mail.trash'])
  const remove = one('mail.trash', { folderType: 'trash' })
  assert.deepEqual([remove.label, remove.shortcut], ['shortcuts.action.deletePermanently', 'mail.deletePermanently'])
})

test('results of an all-mail search opened from Trash or Spam are not treated as being there', () => {
  const remove = one('mail.trash', { folderType: 'trash', allMailSearch: true })
  assert.deepEqual([remove.label, remove.shortcut], ['viewer.delete', 'mail.trash'])
  assert.equal(ids({ folderType: 'trash', allMailSearch: true })[0], 'mail.markRead')
  assert.equal(one('mail.spam', { folderType: 'spam' }).label, 'contextMenu.markAsNotSpam')
  assert.equal(one('mail.spam', { folderType: 'spam', allMailSearch: true }).label, 'shortcuts.action.spam')
})

test('every name exists in English and Finnish', async () => {
  for (const name of ['en', 'fi']) {
    const texts = await locale(name)
    const names = [mails(), mails({ hasUnread: false, hasUnstarred: false, allReadLater: true, folderType: 'trash' }), mails({ folderType: 'spam' })]
      .flatMap(item => selectionActions(item, key => key)).map(item => item.label)
    for (const key of names) assert.equal(typeof key.split('.').reduce((at, part) => at?.[part], texts), 'string', `${name}: ${key}`)
  }
})
