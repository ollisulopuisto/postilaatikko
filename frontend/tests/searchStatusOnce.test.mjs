import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'

const list = await readFile(new URL('../src/lib/components/list/MessageList.svelte', import.meta.url), 'utf8')
const fi = JSON.parse(await readFile(new URL('../src/lib/i18n/locales/fi.json', import.meta.url), 'utf8'))
const en = JSON.parse(await readFile(new URL('../src/lib/i18n/locales/en.json', import.meta.url), 'utf8'))

test('the search field shows either "searching" or the count, never "0 results · searching"', () => {
  const at = list.indexOf('data-search-status')
  assert.ok(at > -1)
  const status = list.slice(at, list.indexOf('</span>', at))
  assert.doesNotMatch(status, /\$\{\$_\('searchUI\.searching'\)\}/, 'searching must replace the count, not trail it')
  assert.match(status, /isSearching \|\| isServerSearching \? \$_\('searchUI\.searching'\)/)
})

test('the switch-to-local link does not repeat that a server search is running', () => {
  assert.doesNotMatch(fi.searchUI.searchLocalInstead, /palvelimelta/)
  assert.doesNotMatch(en.searchUI.searchLocalInstead, /server/i)
})

test('the status sits under the field so the query keeps its width in a narrow list', () => {
  assert.ok(list.indexOf('data-search-status') > list.indexOf("aria-label={$_('searchUI.closeSearch')}"))
  assert.match(list, /type="search"[^>]*class="min-w-\[7rem\] flex-1/)
})
