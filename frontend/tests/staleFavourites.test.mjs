// A favourite whose folder no longer exists (e.g. after the helper's database
// was rebuilt) must be visible as such and removable from the rail.
import { test } from 'node:test'
import assert from 'node:assert/strict'
import ts from 'typescript'
import { readFile } from 'node:fs/promises'
const read = path => readFile(new URL(path, import.meta.url), 'utf8')
const { outputText } = ts.transpileModule(await read('../src/lib/sidebar/cards.ts'), { compilerOptions: { module: ts.ModuleKind.ESNext, target: ts.ScriptTarget.ES2022 } })
const { isMissingFolderEntry } = await import(`data:text/javascript;base64,${Buffer.from(outputText).toString('base64')}`)

const fav = { id: 'folder:a:old', kind: 'folder', accountId: 'a', folderId: 'old', name: 'outip' }

test('a folder favourite is missing only once its account catalog is loaded without it', () => {
  assert.equal(isMissingFolderEntry(fav, { a: [{ id: 'new' }] }, ['a']), true)
  assert.equal(isMissingFolderEntry(fav, { a: [{ id: 'old' }] }, ['a']), false)
  assert.equal(isMissingFolderEntry(fav, {}, ['a']), false, 'catalog not loaded yet: not missing')
  assert.equal(isMissingFolderEntry(fav, {}, []), false, 'accounts not loaded yet: not missing')
  assert.equal(isMissingFolderEntry(fav, {}, ['b']), true, 'account gone')
  assert.equal(isMissingFolderEntry({ id: 'inboxes', kind: 'inboxes', name: 'All' }, {}, ['a']), false)
})

test('the rail offers removal and does not open a missing folder', async () => {
  const rail = await read('../src/lib/components/rail/ExtensionRail.svelte')
  const fav = await read('../src/lib/sidebar/favorites.ts')
  assert.match(rail, /ContextMenu/)
  assert.match(rail, /navigation\.removeFavorite/)
  assert.match(rail, /isMissingFolderEntry\(/)
  assert.match(fav, /export function removeFavorite/)
  for (const locale of ['en', 'fi']) {
    const nav = JSON.parse(await read(`../src/lib/i18n/locales/${locale}.json`)).navigation
    for (const key of ['removeFavorite', 'favoriteMissing', 'favoriteMissingConfirm']) assert.ok(nav[key], `${locale} ${key}`)
  }
})
