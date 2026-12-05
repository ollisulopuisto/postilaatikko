import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'

const tab = await readFile(new URL('../src/lib/components/settings/ComposerTab.svelte', import.meta.url), 'utf8')

test('a successful Punakynä check replaces the version line instead of adding a second one', () => {
  assert.match(tab, /\{#if installMessage && installFailed\}/, 'only failures get their own line')
  assert.match(tab, /installMessage && !installFailed \? installMessage : \$_\('proofreader\.appVersion'/)
})

test('the dictionary list scrolls with the settings dialog, not inside it', () => {
  const list = tab.slice(tab.indexOf("$_('spellcheck.languages')"), tab.indexOf('{#each dictLanguages'))
  assert.doesNotMatch(list, /max-h-|overflow-y-auto|overflow-auto/, 'a second scroll area inside the scrolling dialog shows two scrollbars')
})
