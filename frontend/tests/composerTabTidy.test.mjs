import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'

const tab = await readFile(new URL('../src/lib/components/settings/WritingPane.svelte', import.meta.url), 'utf8')

test('a successful Punakynä check replaces the version line instead of adding a second one', () => {
  assert.match(tab, /\{#if installMessage && installFailed\}/, 'only failures get their own line')
  assert.match(tab, /installMessage && !installFailed \? installMessage : \$_\('proofreader\.appVersion'/)
})

test('the dictionary list scrolls with its dialog, not inside it', () => {
  const list = tab.slice(tab.indexOf('<SettingsSheet bind:open={dictionariesOpen}'), tab.indexOf('{#each dictionaries as'))
  assert.match(list, /languagesHelp/)
  assert.doesNotMatch(list, /max-h-|overflow-y-auto|overflow-auto/, 'a second scroll area inside the scrolling dialog shows two scrollbars')
})
