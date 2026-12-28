import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'

const conversationRow = await readFile(new URL('../src/lib/components/list/ConversationRow.svelte', import.meta.url), 'utf8')

test('ConversationRow selection checkbox has accessible role, state, and focus styling', () => {
  const match = conversationRow.match(/<button[\s\S]*?onclick=\{handleCheckboxClick\}[\s\S]*?>/)
  assert.ok(match, 'Selection checkbox button exists in ConversationRow')
  const tag = match[0]
  assert.match(tag, /role="checkbox"/, 'checkbox button has role="checkbox"')
  assert.match(tag, /aria-checked=\{checked\}/, 'checkbox button reflects checked state with aria-checked')
  assert.match(tag, /aria-label=/, 'checkbox button has an accessible aria-label')
  assert.match(tag, /focus-visible:outline-none/, 'checkbox button clears default focus outline')
  assert.match(tag, /focus-visible:ring-2/, 'checkbox button has focus-visible:ring-2')
  assert.match(tag, /focus-visible:ring-ring/, 'checkbox button has focus-visible:ring-ring')
})

test('ConversationRow quick actions container reveals on keyboard focus', () => {
  // Quick actions show on the active row (arrows make a row active) and when
  // their own buttons receive focus. Not on a merely focused row: a clicked
  // row keeps DOM focus, and two rows with icons hid which row keys act on
  // (owner 2026-12-13).
  assert.match(conversationRow, /\{selected \? 'opacity-100 pointer-events-auto' : 'opacity-0 pointer-events-none focus-within:opacity-100 focus-within:pointer-events-auto'\}/)
  assert.doesNotMatch(conversationRow, /group-focus-within:opacity-100/, 'a focused row alone does not reveal them')
})

test('ConversationRow quick action buttons have high-contrast focus rings', () => {
  // Check the .quick-row-action CSS rule or button classes for focus ring
  const hasFocusRing = conversationRow.includes('focus-visible:ring-2') && conversationRow.includes('focus-visible:ring-ring')
  const styleMatch = conversationRow.match(/\.quick-row-action:focus-visible\s*\{[\s\S]*?\}/)
  assert.ok(
    hasFocusRing || styleMatch,
    'quick-row-action buttons have high-contrast focus rings for keyboard navigation'
  )
  if (styleMatch) {
    assert.match(styleMatch[0], /outline:\s*none/, 'focus-visible clears default outline')
    assert.match(styleMatch[0], /box-shadow|ring/, 'focus-visible defines a focus ring indicator')
  }
})

test('ConversationRow has no key handler of its own that a control inside it could trigger', () => {
  // Devin review: keydown from the checkbox or a quick action must not open the
  // mail. The row's button has the keys now (rowsWithoutSeeing.browser.test.mjs).
  const row = conversationRow.match(/<div\n {4}data-conversation-row[\s\S]*?\n {2}>/)
  assert.ok(row, 'the row exists')
  assert.doesNotMatch(row[0], /onkeydown|tabindex/, 'the row itself takes no keys')
  assert.match(row[0], /role="listitem"/)
})

test('ConversationRow focused checkbox is visible', () => {
  // Devin review: the hidden checkbox must show while it has the keyboard.
  assert.match(conversationRow, /checkboxHidden: '[^']*has-\[:focus-visible\]:opacity-100/, 'the box shows when it has the keyboard')
})

test('ConversationRow checkbox label describes bulk selection', () => {
  // Devin review: the label must not promise opening the conversation.
  const match = conversationRow.match(/<button[\s\S]*?onclick=\{handleCheckboxClick\}[\s\S]*?>/)
  assert.ok(match, 'Selection checkbox button exists in ConversationRow')
  assert.match(match[0], /messageList\.checkConversation/, 'checkbox label names bulk selection')
  assert.doesNotMatch(match[0], /viewer\.selectConversation/, 'checkbox label no longer promises reading')
})
