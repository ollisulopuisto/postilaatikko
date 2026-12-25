// Which mails and conversations the rows of the list stand for.
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { loadModule } from './support/loadModule.mjs'

const { mailIds, mailRefs, distinctMailIds, distinctMailRefs, conversationsKnown, distinctConversations, unreadAmong } = await loadModule('components/list/rowMails.ts')

test('a row names its mails by id, or by the messages it carries', () => {
  assert.deepEqual(mailIds({ messageIds: ['a', 'b'] }), ['a', 'b'])
  assert.deepEqual(mailIds({ messages: [{ id: 'c' }] }), ['c'])
  assert.deepEqual(mailIds({ threadId: 't' }), [])
})

test('a mail is always named with its account, and without one there is no target', () => {
  assert.deepEqual(mailRefs({ accountId: 'A', messageIds: ['a'] }, 'B'), [{ accountId: 'A', messageId: 'a' }])
  assert.deepEqual(mailRefs({ messageIds: ['a'] }, 'B'), [{ accountId: 'B', messageId: 'a' }])
  assert.deepEqual(mailRefs({ messageIds: ['a'] }, null), [])
})

test('a mail listed twice is one target; the same id in two accounts is two', () => {
  const rows = [{ accountId: 'A', messageIds: ['1', '2'] }, { accountId: 'A', messageIds: ['2'] }, { accountId: 'B', messageIds: ['2'] }]
  assert.deepEqual(distinctMailIds(rows), ['1', '2'])
  assert.deepEqual(distinctMailRefs(rows, null), [{ accountId: 'A', messageId: '1' }, { accountId: 'A', messageId: '2' }, { accountId: 'B', messageId: '2' }])
})

test('Later and Snooze get whole conversations of real accounts only', () => {
  const known = { accountId: 'A', threadId: 'row', _canonicalConversationId: 'c1', _queueCanonical: true }
  const unknown = { accountId: 'A', threadId: 'server-x', _queueCanonical: false }
  assert.equal(conversationsKnown([known, { threadId: 'plain' }]), true)
  assert.equal(conversationsKnown([known, unknown]), false)
  assert.deepEqual(distinctConversations([known, { ...known, threadId: 'again' }, unknown, { threadId: 'plain' }], 'B'), [{ accountId: 'A', conversationId: 'c1' }, { accountId: 'B', conversationId: 'plain' }])
  assert.deepEqual(distinctConversations([{ threadId: 'x' }], 'unified'), [])
  assert.deepEqual(distinctConversations([{ threadId: 'x' }], 'virtual'), [])
  assert.deepEqual(distinctConversations([{ threadId: 'x' }], null), [])
})

test('unread mails are known from the rows, unless a row is partly read or a mail is not in them', () => {
  const rows = [{ messageIds: ['a', 'b'], unreadCount: 2 }, { messageIds: ['c'], unreadCount: 0 }, { messageIds: ['d', 'e'], unreadCount: 1 }]
  assert.deepEqual(unreadAmong(rows, ['a', 'b', 'c']), ['a', 'b'])
  assert.deepEqual(unreadAmong(rows, ['c']), [])
  assert.equal(unreadAmong(rows, ['d', 'e']), undefined)
  assert.equal(unreadAmong(rows, ['a']), undefined, 'half of a conversation')
  assert.equal(unreadAmong(rows, ['elsewhere']), undefined)
})
