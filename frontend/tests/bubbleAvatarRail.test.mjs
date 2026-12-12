import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'
const viewer = await readFile(new URL('../src/lib/components/viewer/ConversationViewer.svelte', import.meta.url), 'utf8')
const css = viewer.slice(viewer.lastIndexOf('<style'))

// Owner 2026-12-12 chose option C: while a long message scrolls, the sender's
// avatar and the time travel down the left edge beside it, instead of a
// sender bar pinned across the bubble.
test('the avatar and the time ride the edge of a scrolling message', () => {
  assert.match(viewer, /class="conversation-bubble-avatar[^"]*self-stretch/, 'avatar column spans the message')
  assert.match(viewer, /class="bubble-avatar-rail/, 'avatar sits in a rail')
  assert.match(viewer, /bubble-avatar-time[^>]*>\{formatShortDate\(msg\.date\)\}/, 'the time is shown under the avatar')
  assert.match(css, /\.bubble-avatar-rail\s*\{[^}]*position:\s*sticky[^}]*top:\s*calc\(var\(--thread-head-height/, 'the rail sticks below the thread header')
})

test('the sender bar sticks only when there is no avatar rail', () => {
  assert.match(css, /\.conversation-bubble:not\(\.has-avatar-rail\) \.bubble-heading\s*\{[^}]*position:\s*sticky/)
  assert.doesNotMatch(css, /\.conversation-bubble \.bubble-heading\s*\{[^}]*position:\s*sticky/)
})

test('dates read in the app language, without an English "at"', () => {
  assert.doesNotMatch(viewer, /\} at \$\{/)
})
