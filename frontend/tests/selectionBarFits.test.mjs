// 2026-12-07: with five conversations selected, the bar under the list showed
// a sliver instead of "5 valittu": the count was the only part allowed to
// shrink, and the labelled buttons pushed it (and the close button) out.
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'
const bar = await readFile(new URL('../src/lib/components/kit/ActionBar.svelte', import.meta.url), 'utf8')

test('the selected count never shrinks or truncates', () => {
  const count = bar.match(/<span class="([^"]*)">\s*\{\$_\('messageList\.selectedCount'/)
  assert.ok(count, 'count span found')
  assert.match(count[1], /shrink-0/)
  assert.doesNotMatch(count[1], /truncate|min-w-0/)
})

test('action buttons are icons with the name on hover, in every bar', () => {
  assert.doesNotMatch(bar, /hidden sm:inline/)
  assert.match(bar, /<span class="sr-only">\{action\.label\}<\/span>/)
  assert.match(bar, /title=\{action\.shortcut \? withShortcut/)
})
