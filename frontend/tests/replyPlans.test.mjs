import { test } from 'node:test'
import assert from 'node:assert/strict'
import { build } from 'esbuild'
import { fileURLToPath } from 'node:url'

const { outputFiles } = await build({ entryPoints: [fileURLToPath(new URL('../src/lib/components/viewer/replyPlans.ts', import.meta.url))], bundle: true, write: false, format: 'esm' })
const { keptReplyPlan, loadReplyPlan, warmReplyPlans } = await import(`data:text/javascript;base64,${Buffer.from(outputFiles[0].text).toString('base64')}`)
const split = content => ({ result: { status: 'extracted', blocks: [{ id: 'b0', kind: 'authored', format: 'text', content }] } })

test('a plan is kept for the exact text it was made from', async () => {
  let asked = 0
  const ask = () => { asked++; return Promise.resolve(split('hei')) }
  const [a, b] = await Promise.all([loadReplyPlan('a', 'm1', '', 'eka', ask), loadReplyPlan('a', 'm1', '', 'eka', ask)])
  assert.equal(a, b); assert.equal(asked, 1)
  assert.equal(keptReplyPlan('a', 'm1', '', 'eka'), a)
  assert.equal(keptReplyPlan('a', 'm1', '', 'toka'), null, 'changed text')
  assert.equal(keptReplyPlan('b', 'm1', '', 'eka'), null, 'another account')
  await loadReplyPlan('a', 'm1', '', 'toka', ask)
  assert.equal(asked, 2)
})

test('a failure or a missing split is asked about again', async () => {
  await assert.rejects(loadReplyPlan('a', 'm2', '', 'x', () => Promise.reject(new Error('offline'))))
  await loadReplyPlan('a', 'm2', '', 'x', () => Promise.resolve({ result: { status: 'unavailable' } }))
  assert.equal(keptReplyPlan('a', 'm2', '', 'x'), null)
  assert.equal((await loadReplyPlan('a', 'm2', '', 'x', () => Promise.resolve(split('nyt')))).mode, 'blocks')
})

test('the oldest plans make room', async () => {
  for (let i = 0; i < 70; i++) await loadReplyPlan('a', `n${i}`, '', 'x', () => Promise.resolve(split('hei')))
  assert.equal(keptReplyPlan('a', 'n0', '', 'x'), null)
  assert.ok(keptReplyPlan('a', 'n69', '', 'x'))
})

test('warming asks only for what the thread opens with', () => {
  const asked = []
  const message = (id, isRead, extra = {}) => ({ id, accountId: 'a', isRead, bodyText: 'x', ...extra })
  warmReplyPlans([message('w1', true), message('w2', false), message('w3', false, { hasPGP: true }), message('w4', false, { bodyText: '' }), message('w5', true, { cachedBodySourceId: 'copy' })], (_, id) => { asked.push(id); return Promise.resolve(split('x')) })
  warmReplyPlans(null, () => assert.fail('nothing to ask'))
  assert.deepEqual(asked, ['copy'])
})
