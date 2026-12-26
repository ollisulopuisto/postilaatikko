import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'

const composer = await readFile(new URL('../src/lib/components/composer/Composer.svelte', import.meta.url), 'utf8')
const senderPicker = await readFile(new URL('../src/lib/components/composer/SenderPicker.svelte', import.meta.url), 'utf8')
const onMount = composer.slice(composer.indexOf('onMount(async () => {'))

test('the editor is created before the first awaited backend call in onMount', () => {
  const editorAt = onMount.indexOf('ensureEditor()')
  const firstAwait = onMount.indexOf('await ')
  assert.ok(editorAt > -1 && firstAwait > -1)
  assert.ok(editorAt < firstAwait, 'ensureEditor() must run before any await so a stalled call cannot leave the body uneditable')
})

test('a failed identity load is shown to the user, not only logged', () => {
  const failure = onMount.indexOf("console.error('Failed to load identities:'")
  assert.ok(failure > -1)
  assert.match(onMount.slice(failure, failure + 400), /addToast\(\{ type: 'error'/)
})

test('opening picks the sender with the shared selection, and saving and sending retry it', () => {
  assert.ok(onMount.includes('senders.fetch()') && onMount.includes('senders.choose()'), 'open path must use the shared fetch and selection')
  const ready = composer.slice(composer.indexOf('async function mailReady('))
  assert.match(ready.slice(0, ready.indexOf('\n  }\n')), /await senders\.ensure\(/, 'what they choose is tested in composerSenders.test.mjs')
})

test('the docked composer sender shows the address and opens upward, inside the window', () => {
  assert.match(composer, /\{#if isCompact\}\n {8}<div class="max-w-[^\n]*\n {10}<SenderPicker \{senders\} onPick=\{pickIdentityByHand\} compact \/>/)
  const compact = senderPicker.slice(senderPicker.indexOf('{#if compact}\n'))
  const picker = compact.slice(0, compact.indexOf('</Select.Root>'))
  assert.match(picker, /\{identity\.email\}/, 'names repeat across accounts; the address tells them apart')
  assert.match(picker, /<Select\.Content side="top" align="end"/, 'the footer picker must open upward so its list stays on screen')
})
