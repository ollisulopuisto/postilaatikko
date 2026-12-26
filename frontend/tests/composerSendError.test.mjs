import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'

const read = p => readFile(new URL(p, import.meta.url), 'utf8')
const composer = await read('../src/lib/components/composer/Composer.svelte')

// Remote-mode send and save failures must name the cause in the toast. A
// generic "Lähettäminen epäonnistui." hides helper rejections and helper
// connection errors, leaving users and developers with nothing actionable.

test('send failure toast carries the underlying error text', () => {
  const catchStart = composer.indexOf("console.error('Failed to send message:'")
  assert.ok(catchStart > 0, 'handleSend catch not found')
  const region = composer.slice(catchStart, catchStart + 600)
  assert.match(region, /message: sendErrorMessage\(err \?\? '', \$_\) \|\| \$_\('composer\.failedToSend'\)/)
  assert.doesNotMatch(region, /includes\('Send Later'\)/)
})

test('saveDraft keeps the real error for the send path and clears it on success', () => {
  const saveStart = composer.indexOf("console.error('Failed to save draft:'")
  assert.ok(saveStart > 0, 'saveDraft catch not found')
  const region = composer.slice(saveStart, saveStart + 300)
  assert.match(region, /lastSaveError = err/)
  const savedIdx = composer.indexOf("saveStatus = 'saved'", composer.indexOf('async function saveDraft'))
  assert.ok(composer.slice(Math.max(0, savedIdx - 200), savedIdx).includes('lastSaveError = null'))
})

test('a failed draft save throws the captured cause, not a generic key', () => {
  const throws = composer.match(/throw lastSaveError instanceof Error \? lastSaveError : new Error\(String\(lastSaveError \?\? ''\) \|\| \$_\('(composer\.failedToSaveDraft|sendLater\.saveDraftFirst)'\)\)/g) || []
  assert.equal(throws.length, 2, 'both the send and send-later branches must throw the captured error')
})

test('saveDraft refuses to submit without a selected sender identity', () => {
  const saveFn = composer.slice(composer.indexOf('async function saveDraft'), composer.indexOf('async function saveLatestDraftForClose'))
  const refusal = saveFn.search(/if \(!senders\.selected\) \{\s+lastSaveError = new Error\(\$_\('composer\.selectSenderIdentity'\)\)\s+saveStatus = 'error'\s+return 'failed'/)
  assert.ok(refusal > -1 && refusal < saveFn.indexOf('api.saveDraft('), 'refused before anything is saved')
})
