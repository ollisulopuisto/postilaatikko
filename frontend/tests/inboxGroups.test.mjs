// Grouping of the folder list by day and by sender, on the module the list uses.
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { loadModule } from './support/loadModule.mjs'

const { groupInboxRows, groupUnreadLabel } = await loadModule('components/list/inboxGroups.ts')
const { inboxCategoryOf } = await loadModule('components/list/inboxCategory.ts')

const from = (email, more = {}) => ({ participants: [{ name: '', email }], unreadCount: 1, latestDate: '2020-03-04T10:00:00Z', ...more })
const group = (rows, more = {}) => groupInboxRows(rows, { mode: 'categories', accountId: 'A', language: 'en', text: key => key, settledRow: row => row, recipientOf: row => `${row.accountId || 'A'}@Example.test`, ...more })

test('the class the headers gave wins over the sender address', () => {
  assert.equal(inboxCategoryOf(from('matti@gmail.com', { inboxCategory: 'news' })), 'news')
  assert.equal(inboxCategoryOf(from('matti@gmail.com', { inboxCategory: 'commercial' })), 'commercial')
  assert.equal(inboxCategoryOf(from('noreply@example.test', { inboxCategory: 'people' })), 'commercial', '"people" is no verdict: the address is still read')
})

for (const [email, category, more] of [
  ['matti@gmail.com', 'people'],
  ['matti@example.test', 'people'],
  ['weekly@example.test', 'news'],
  ['matti@shop.example', 'news'],
  ['matti@alerts.example', 'notifications'],
  ['matti@example.test', 'notifications', { subject: 'Your sign-in code' }],
  ['do_not-reply@example.test', 'commercial'],
  ['matti@my-bank.example', 'commercial'],
]) test(`old mail from ${email}${more ? ` with "${more.subject}"` : ''} is ${category}`, () => assert.equal(inboxCategoryOf(from(email, more)), category))

test('a row without a sender does not break the list', () => {
  assert.equal(inboxCategoryOf({}), 'people')
  assert.equal(inboxCategoryOf({ participants: [] }), 'people')
})

test('cards come in a fixed order; read mail is apart and commercial mail is with notifications', () => {
  const groups = group([from('a@gmail.com', { unreadCount: 0 }), from('weekly@example.test'), from('noreply@example.test'), from('b@alerts.example'), from('c@gmail.com')])
  assert.deepEqual(groups.map(item => [item.category, item.conversations.length]), [['people', 1], ['notifications', 2], ['news', 1], ['read', 1]])
  assert.deepEqual(groups.map(item => item.label), ['inbox.people', 'inbox.notifications', 'inbox.news', 'inbox.read'])
})

test('people are split by the address the mail came to, other cards are not', () => {
  const groups = group([from('a@gmail.com'), from('b@gmail.com', { accountId: 'B' }), from('weekly@example.test'), from('weekly@example.test', { accountId: 'B' })])
  assert.deepEqual(groups.map(item => [item.id, item.recipient]), [['people:a@example.test', 'A@Example.test'], ['people:b@example.test', 'B@Example.test'], ['news', undefined]])
})

test('reading a mail does not move it to another card before the order is settled again', () => {
  const unread = from('a@gmail.com'), read = { ...unread, unreadCount: 0 }
  const [card] = group([read], { settledRow: () => unread })
  assert.equal(card.category, 'people')
  assert.equal(card.conversations[0], read, 'the card shows the row as it is now')
})

test('by day: headings follow the rows, and the day comes from the settled row', () => {
  const now = new Date().toISOString()
  const rows = [from('a@gmail.com', { latestDate: now }), from('b@gmail.com', { latestDate: now, unreadCount: 0 }), from('c@gmail.com')]
  const groups = group(rows, { mode: 'chronological' })
  assert.deepEqual(groups.map(item => [item.label, item.category, item.conversations.length]), [['inbox.today', 'chronological', 2], ['March 2020', 'chronological', 1]])
  assert.equal(group([rows[0]], { mode: 'chronological', settledRow: () => rows[2] })[0].label, 'March 2020')
})

test('a heading counts its unread rows, with + while more rows can load', () => {
  const rows = [from('a@gmail.com'), from('b@gmail.com', { unreadCount: 3 }), from('c@gmail.com', { unreadCount: 0 })]
  assert.equal(groupUnreadLabel({ conversations: rows }, false), '2')
  assert.equal(groupUnreadLabel({ conversations: rows }, true), '2+')
  assert.equal(groupUnreadLabel({ conversations: [rows[2]] }, true), '')
})
