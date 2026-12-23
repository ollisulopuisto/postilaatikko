import { test } from 'node:test'
import assert from 'node:assert/strict'
import { fileTile, mergeAttachments } from '../src/lib/components/list/personAttachments.ts'
import { personRows } from '../src/lib/components/list/personRows.ts'

const file = (messageId, filename, date, id = '') => ({ id, accountId: 'a', messageId, filename, size: 1, date })

test('provider names join the downloaded ones without repeating them', () => {
  const merged = mergeAttachments([file('m1', 'offer.pdf', '2026-12-01T00:00:00Z', 'x1')], [
    file('m1', 'offer.pdf', '2026-12-01T00:00:00Z'), file('m3', 'new.pdf', '2026-12-09T00:00:00.5Z'), file('m2', 'old.pdf', '2026-11-01T00:00:00Z'), file('m2', 'old.pdf', '2026-11-01T00:00:00Z')])
  assert.deepEqual(merged.map(item => [item.messageId, item.id]), [['m3', ''], ['m1', 'x1'], ['m2', '']])
})

test('the file type is a short label', () => {
  assert.deepEqual(['a.pdf', 'b.tar.gz', 'noext', '.gitignore', 'x.HTML'].map(fileTile), ['PDF', 'GZ', '', '', 'HTML'])
})

test('a person leads each row, and mail you sent last says so', () => {
  const mirja = { name: 'Mirja', email: 'Mirja@example.test' }, petri = { name: 'Petri', email: 'petri@example.test' }, me = { name: 'Me', email: 'me@example.test' }
  const rows = personRows([{ participants: [petri, mirja], sentLast: false }, { participants: [me], sentLast: true }, { participants: [me], sentLast: false }],
    { email: 'mirja@example.test', name: '' }, name => `You → ${name}`)
  assert.deepEqual(rows.map(row => row.participants.map(item => item.name)), [['Mirja', 'Petri'], ['mirja@example.test', 'Me'], ['mirja@example.test', 'Me']])
  assert.deepEqual(rows.map(row => row.peopleLabel), [undefined, 'You → mirja@example.test', undefined])
})
