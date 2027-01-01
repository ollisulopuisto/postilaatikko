import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'

const read = path => readFile(new URL(path, import.meta.url), 'utf8')

test('a detached mail window hosts its own Snooze dialog, the embedded one reuses the primary window dialog', async () => {
  const source = await read('../src/MailWindowApp.svelte')
  assert.match(source, /\{#if !embedded\}<SnoozeDialog bind:open=\{snoozeDialog\.open\}/)
  assert.match(source, /onDone=\{\(autoSelectNext\) => list\?\.handleActionComplete\(autoSelectNext\)\}/)
})

test('snoozeSelection owns checked rows and the open mail, with the queue canonical guard', async () => {
  const source = await read('../src/lib/components/list/MessageList.svelte')
  const body = source.slice(source.indexOf('export function snoozeSelection'), source.indexOf('export function toggleMoveToDialog'))
  assert.match(body, /checkedThreadIds\.size > 0/)
  assert.match(body, /if \(selectedQueueReady\) snoozeDialog\.show\(selectedQueueRefs\)/)
  assert.match(body, /_queueCanonical === false\) return true/)
  assert.match(body, /_canonicalConversationId \|\| open\.threadId/)
})

test('snooze uses an account-qualified row key, and the reader acts only when the list does not', async () => {
  const source = await read('../src/lib/components/list/MessageList.svelte')
  const body = source.slice(source.indexOf('export function snoozeSelection'), source.indexOf('export function toggleMoveToDialog'))
  assert.match(body, /const open = openMailRow\(\)/)
  assert.match(source, /focusConversation\(activeList\[0\]\)/)
  const app = await read('../src/App.svelte')
  const command = app.split("registerCommand('mail.snooze',")[1].split('registerCommand(')[0]
  assert.match(command, /actsInViewer\(\)/)
  assert.doesNotMatch(command, /if \(!messageListRef/)
})
