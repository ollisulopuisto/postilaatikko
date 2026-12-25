import { test } from 'node:test'
import assert from 'node:assert/strict'
import { reminderPresets, pendingReminder, reminderProblem, daysWaited } from '../src/lib/composer/replyReminder.ts'

test('reminders are offered at nine in the morning, across a month change', () => {
  const got = reminderPresets(new Date(2026, 11, 30, 22, 15)).map(p => [p.id, p.at.getTime()])
  assert.deepEqual(got, [['tomorrow', new Date(2026, 11, 31, 9).getTime()], ['threeDays', new Date(2027, 0, 2, 9).getTime()], ['week', new Date(2027, 0, 6, 9).getTime()]])
})

test('a draft reopened after its reminder time has none', () => {
  const now = new Date('2026-12-25T10:00:00Z')
  assert.equal(pendingReminder('2026-12-28T09:00:00Z', now), '2026-12-28T09:00:00Z')
  assert.equal(pendingReminder('2026-12-24T09:00:00Z', now), '')
  assert.equal(pendingReminder(undefined, now), '')
  assert.equal(pendingReminder('rubbish', now), '')
})

test('a reminder must follow the sending, and does not fit a repeating mail', () => {
  const sendAt = new Date('2026-12-28T10:00:00Z')
  assert.equal(reminderProblem('', sendAt, true), '')
  assert.equal(reminderProblem('2026-12-28T09:00:00Z', sendAt, false), 'tooEarly')
  assert.equal(reminderProblem('2026-12-29T09:00:00Z', sendAt, false), '')
  assert.equal(reminderProblem('2026-12-29T09:00:00Z', sendAt, true), 'noRepeat')
})

test('waited days are whole days', () => {
  assert.equal(daysWaited('2026-12-22T09:00:00Z', new Date('2026-12-25T09:01:00Z')), 3)
  assert.equal(daysWaited('2026-12-22T09:00:00Z', new Date('2026-12-22T20:00:00Z')), 0)
})
