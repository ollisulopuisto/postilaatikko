// The files of a mail, and how undo brings them back.
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { viteModules } from './fixtures/viteModules.mjs'

const load = await viteModules()
const { ComposerAttachments, storedCopiesOf } = await load('components/composer/composerAttachments.svelte.ts')

const file = (filename, data = 'YQ==') => ({ filename, contentType: 'text/plain', size: 1, data })
const names = attachments => attachments.files.map(f => f.filename)
const settle = () => new Promise(resolve => setImmediate(resolve))

function backend(copies = {}) {
  const calls = []
  return {
    calls,
    putDraftAttachmentBlob: async (...args) => { calls.push(args); return `hash-${args[0]}` },
    getDraftAttachmentBlob: async hash => { if (!copies[hash]) throw new Error('gone'); return copies[hash] },
  }
}

test('each file is stored once, and named by its copy only when that is safe', async () => {
  const api = backend()
  const attachments = new ComposerAttachments(api)
  attachments.add(file('one'), file('two'))
  assert.deepEqual(attachments.snapshot.map(f => [f.name, f.h]), [['one', null], ['two', null]])
  await settle()
  attachments.add(file('three'))
  await settle()
  attachments.remove(0)
  assert.deepEqual(api.calls.map(call => call[0]), ['one', 'two', 'three'])
  assert.deepEqual(attachments.snapshot.map(f => [f.name, f.h]), [['two', 'hash-two'], ['three', 'hash-three']])
})

test('undo has the files of that step, also those whose copy was never stored', async t => {
  t.mock.method(console, 'error', () => {})
  const attachments = new ComposerAttachments({ ...backend(), putDraftAttachmentBlob: async () => { throw new Error('disk full') } })
  attachments.add(file('one'), file('two'))
  const both = attachments.snapshot
  await settle()
  attachments.remove(1)
  assert.equal(await attachments.restore(both), 0)
  assert.deepEqual(names(attachments), ['one', 'two'])
  assert.deepEqual(attachments.files.map(f => f.data), ['YQ==', 'YQ=='])
  assert.equal(await attachments.restore([]), 0)
  assert.deepEqual(names(attachments), [])
})

test('a step from an earlier session is brought back from the stored copies, and says what is missing', async () => {
  const api = backend({ h1: { name: 'one', mime: 'text/plain', size: 3, content: 'b25l' } })
  const attachments = new ComposerAttachments(api)
  const step = [{ h: 'h1', name: 'one', type: 'text/plain' }, { h: 'lost', name: 'two', type: 'text/plain' }, { h: null, name: 'three', type: 'text/plain' }]
  assert.equal(await attachments.restore(step), 2)
  assert.deepEqual(attachments.files.map(({ key, ...rest }) => [typeof key, rest]), [['string', { filename: 'one', contentType: 'text/plain', size: 3, data: 'b25l' }]])
  assert.equal(attachments.snapshot[0].h, 'h1')
  attachments.add(file('four'))
  assert.deepEqual(api.calls.map(call => call[0]), ['four'], 'a stored file is not stored again')
})

test('an empty file is stored for the history like any other', async () => {
  const api = backend()
  const attachments = new ComposerAttachments(api)
  attachments.add(file('empty', ''))
  assert.deepEqual(api.calls.map(call => call[0]), ['empty'])
  await settle()
  assert.ok(attachments.snapshot[0].h)
})

test('every change counts, also a file replaced by one of the same name', () => {
  const attachments = new ComposerAttachments(backend())
  const seen = [attachments.revision]
  attachments.add(file('one', 'YQ==')); seen.push(attachments.revision)
  attachments.remove(0); seen.push(attachments.revision)
  attachments.add(file('one', 'Yg==')); seen.push(attachments.revision)
  assert.equal(new Set(seen).size, 4)
})

test('a history step lists the copies it needs', () => {
  assert.deepEqual(storedCopiesOf(JSON.stringify({ atts: [{ h: 'a' }, { h: null }, { h: 'b' }] })), ['a', 'b'])
  assert.deepEqual(storedCopiesOf('{}'), [])
  assert.deepEqual(storedCopiesOf('not json'), [])
})
