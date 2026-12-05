import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'

const tab = await readFile(new URL('../src/lib/components/settings/account/AccountFoldersTab.svelte', import.meta.url), 'utf8')

test('the folder list scrolls with the account dialog, not inside it', () => {
  const list = tab.slice(tab.indexOf('aria-busy={busy}') - 200, tab.indexOf('aria-busy={busy}'))
  assert.doesNotMatch(list, /overflow-auto|overflow-y-auto|max-h-/, 'a second scroll area inside the scrolling dialog shows two scrollbars')
})

test('bulk actions stay reachable at the bottom while a long list scrolls', () => {
  const bar = tab.slice(tab.lastIndexOf('<div', tab.indexOf('folderVisibility.selectAll')), tab.indexOf('folderVisibility.selectAll'))
  assert.match(bar, /sticky bottom-0/)
})
