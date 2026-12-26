// #448 list header: ⌘D chooses which messages (Kaikki / Lukemattomat / Vaatii
// minua), ⌘⇧D how they are grouped (Päivä / Lähettäjä). Owner 2026-12-04:
// Tärkeys is gone; grouping applies in every folder and view.
import { test } from 'node:test'
import assert from 'node:assert/strict'
import ts from 'typescript'
import { readFile } from 'node:fs/promises'
const read = path => readFile(new URL(path, import.meta.url), 'utf8')
const { outputText } = ts.transpileModule(await read('../src/lib/list/grouping.ts'), { compilerOptions: { module: ts.ModuleKind.ESNext, target: ts.ScriptTarget.ES2022 } })
const { parseGroupingMode, nextGroupingMode, GROUPING_MODES } = await import(`data:text/javascript;base64,${Buffer.from(outputText).toString('base64')}`)

test('two groupings: by day and by sender', () => {
  assert.deepEqual(GROUPING_MODES, ['chronological', 'categories'])
  assert.equal(nextGroupingMode('chronological'), 'categories')
  assert.equal(nextGroupingMode('categories'), 'chronological')
})

test('stored choices survive; the removed priority mode becomes by day', () => {
  assert.equal(parseGroupingMode('categories'), 'categories')
  assert.equal(parseGroupingMode('chronological'), 'chronological')
  assert.equal(parseGroupingMode('priority'), 'chronological')
  assert.equal(parseGroupingMode(null), 'chronological')
  assert.equal(parseGroupingMode('junk'), 'chronological')
})

test('the header: a segmented view bar, a quiet grouping link, no folder-name chevron', async () => {
  const list = await read('../src/lib/components/list/MessageList.svelte')
  const bar = await read('../src/lib/components/list/ListViewBar.svelte')
  assert.match(list, /<ListViewBar /)
  assert.match(bar, /data-list-view-bar/)
  assert.match(bar, /data-list-grouping/)
  assert.doesNotMatch(list + bar, /showInboxDisplayPicker/, 'the Saapuneet chevron dialog is gone')
  const state = await read('../src/lib/components/list/inboxGrouping.svelte.ts')
  const groups = await read('../src/lib/components/list/inboxGroups.ts')
  assert.doesNotMatch(list + bar + state + groups, /mode === 'priority'/i)
  // Grouping is not limited to Saapuneet or to the unfiltered list.
  const line = list.split('\n').find(l => l.includes('const canUseInboxDisplay'))
  assert.doesNotMatch(line, /folderType === 'inbox'/)
  assert.doesNotMatch(line, /filterMode/)
})

test('sender groups show their unread count, with + while more rows can load', async () => {
  const list = await read('../src/lib/components/list/MessageList.svelte')
  assert.match(list, /data-group-unread/)
  // What the label says is tested in inboxGroups.test.mjs.
  assert.match(list, /const groupUnread = groupUnreadLabel\(group, conversations\.length < totalCount\)/)
})
