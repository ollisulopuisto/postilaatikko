// The steps of undo in the composer, when the answers come late.
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { loadSource } from './fixtures/loadSource.mjs'

const { DraftHistoryController } = await loadSource('components/composer/draftHistory.ts')
const settle = () => new Promise(resolve => setTimeout(resolve, 5))

function composer() {
  const nodes = [], waiting = []
  let current = '', late = false
  const see = { text: '', asked: 0, waiting, answer: () => waiting.splice(0).forEach(done => done()) }
  see.holdTree = on => { late = on }
  see.history = new DraftHistoryController('key', {
    commitBlobs: async (_key, parentId, label, payload) => {
      const nodeId = `n${nodes.length + 1}`
      nodes.push({ nodeId, parentId, preferredChildId: '', label, payload, createdAt: '' })
      return current = nodeId
    },
    tree: async () => {
      see.asked++
      const answer = { nodes: nodes.map(node => ({ ...node })), currentNodeId: current }
      if (late) await new Promise(done => waiting.push(done))
      return answer
    },
    state: async id => nodes.find(node => node.nodeId === id).payload,
    checkout: async (_key, id) => { current = id },
  }, () => see.text, payload => { see.text = payload }, err => { throw err })
  see.type = text => { see.text = text; see.history.commit('typing') }
  return see
}

test('undo and redo walk the steps', async () => {
  const c = composer()
  for (const text of ['a', 'ab', 'abc']) c.type(text)
  await settle()
  await c.history.undo(); assert.equal(c.text, 'ab')
  await c.history.undo(); assert.equal(c.text, 'a')
  assert.equal(await c.history.undo(), false)
  await c.history.redo(); assert.equal(c.text, 'ab')
})

test('undo right after an edit takes back that edit only', async () => {
  const c = composer()
  c.type('a'); await settle()
  await c.history.tree()
  c.type('ab'); c.type('abc')
  assert.equal(await c.history.undo(), true)
  assert.equal(c.text, 'ab')
})

test('an answer from before the last step is not taken for the present', async () => {
  const c = composer()
  c.type('a'); await settle()
  c.holdTree(true)
  const early = c.history.tree(), again = c.history.tree()
  c.type('ab'); await settle()
  c.holdTree(false); c.answer()
  assert.deepEqual([(await early).nodes.length, (await again).nodes.length], [2, 2])
  assert.equal(c.asked, 2, 'those who wait share one question')
  assert.equal(await c.history.undo(), true)
  assert.equal(c.text, 'a')
})
