import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'
const load = async (loc) => JSON.parse(await readFile(new URL(`../src/lib/i18n/locales/${loc}.json`, import.meta.url), 'utf8'))
const src = (p) => readFile(new URL(`../src/lib/${p}`, import.meta.url), 'utf8')

// Owner 2026-12-11: the Later list has one name everywhere ("Myöhemmin").
// The command registry's label is the source; tabs, views and menus repeat
// it, and the unread-or-Later filter names both parts.
for (const loc of ['fi', 'en']) {
  test(`${loc}: every Later label uses the same name`, async () => {
    const t = await load(loc)
    const name = t.readLater.title
    for (const value of [t.replyLater.title, t.messageList.filterNeedsMe, t.messageList.filterReplyLater]) {
      assert.equal(value, name)
    }
    assert.ok(t.shortcuts.action.filterReadLater.endsWith(name), 'registry filter label ends with the Later name')
    assert.ok(t.shortcuts.hint.triageCycle.endsWith(name), 'triage cycle hint ends with the Later name')
    assert.ok(t.triage.needsMe.includes(name) && t.triage.needsMe.includes(t.messageList.filterUnread), 'unread-or-Later filter names both parts')
    assert.equal(t.readLater.add, t.shortcuts.action.readLater, 'the L action has one label')
  })
}

test('menus label the L action with the command registry label', async () => {
  assert.doesNotMatch(await src('components/list/MessageList.svelte'), /'readLater\.add'/)
  for (const file of ['components/common/MessageContextMenu.svelte', 'components/list/selectionActions.ts']) {
    const s = await src(file)
    assert.doesNotMatch(s, /'readLater\.add'/, `${file} uses its own Later label`)
    assert.match(s, /shortcuts\.action\.readLater/, `${file} uses the registry label`)
  }
})
