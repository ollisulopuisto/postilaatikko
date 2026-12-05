import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'

const list = await readFile(new URL('../src/lib/components/list/MessageList.svelte', import.meta.url), 'utf8')
const fi = JSON.parse(await readFile(new URL('../src/lib/i18n/locales/fi.json', import.meta.url), 'utf8'))
const en = JSON.parse(await readFile(new URL('../src/lib/i18n/locales/en.json', import.meta.url), 'utf8'))

test('an empty search invites typing instead of reporting no results', () => {
  const empty = list.slice(list.indexOf('{:else if searchResults.length === 0}'), list.indexOf("$_('messageList.noResults'"))
  assert.match(empty, /\{#if !searchQuery\.trim\(\)\}[\s\S]*messageList\.searchPrompt/)
  assert.ok(fi.messageList.searchPrompt && en.messageList.searchPrompt)
})

test('an empty search shows no result count and no save/sort row', () => {
  const status = list.slice(list.indexOf('data-search-status'), list.indexOf('</span>', list.indexOf('data-search-status')))
  assert.match(status, /!searchQuery\.trim\(\) \? ''/)
  assert.match(list, /\{#if allMailSearch && searchQuery\.trim\(\)\}\s*<div class="flex flex-wrap items-center gap-2 text-xs">/)
})
