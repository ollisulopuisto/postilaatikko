import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'

const composer = await readFile(new URL('../src/lib/components/composer/Composer.svelte', import.meta.url), 'utf8')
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

test('open and retry pick the sender through one shared selection (reply identity honored on retry)', () => {
  const fn = composer.indexOf('async function loadAndSelectIdentity(')
  assert.ok(fn > -1, 'shared loadAndSelectIdentity must exist')
  const body = composer.slice(fn, composer.indexOf('\n  }\n', fn))
  assert.match(body, /fetchIdentities\(\)/)
  assert.match(body, /selectLoadedIdentity\(\)/)
  const fetchAt = composer.indexOf('async function fetchIdentities(')
  const fetchBody = composer.slice(fetchAt, composer.indexOf('\n  }\n', fetchAt))
  assert.match(fetchBody, /replyForwardIdentity/)
  assert.match(fetchBody, /noOutgoingServer/)
  const selectAt = composer.indexOf('function selectLoadedIdentity(')
  const selectBody = composer.slice(selectAt, composer.indexOf('\n  }\n', selectAt))
  assert.match(selectBody, /selectIdentityForReply\(\)/)
  assert.match(selectBody, /replyForwardIdentity/)
  const retryAt = composer.indexOf('async function retryIdentitiesIfMissing(')
  const retry = composer.slice(retryAt, composer.indexOf('\n  }\n', retryAt))
  assert.match(retry, /loadAndSelectIdentity\(\)/)
  assert.doesNotMatch(retry, /identities\[0\]/, 'retry must not re-pick a sender on its own')
  assert.ok(onMount.includes('fetchIdentities()') && onMount.includes('selectLoadedIdentity()'), 'open path must use the shared fetch and selection')
})

test('the docked composer sender shows the address and opens upward, inside the window', () => {
  const compact = composer.slice(composer.indexOf('{#if isCompact}\n        <div class="max-w-'))
  const picker = compact.slice(0, compact.indexOf('</Select.Root>'))
  assert.match(picker, /\{identity\.email\}/, 'names repeat across accounts; the address tells them apart')
  assert.match(picker, /<Select\.Content side="top" align="end"/, 'the footer picker must open upward so its list stays on screen')
})
