import { test } from 'node:test'
import assert from 'node:assert/strict'
import ts from 'typescript'
import { readFile } from 'node:fs/promises'
const source = await readFile(new URL('../src/lib/sidebar/cards.ts', import.meta.url), 'utf8')
const { outputText } = ts.transpileModule(source, { compilerOptions: { module: ts.ModuleKind.ESNext, target: ts.ScriptTarget.ES2022 } })
const { normalizeCards, moveEntry, moveCard, moveQuickEntry, quickEntries, shortcutIndex, isCurrentEntry, entryPlace, putBackEntry } = await import(`data:text/javascript;base64,${Buffer.from(outputText).toString('base64')}`)
const entries = [{ id: 'inboxes', kind: 'inboxes', name: 'All Inboxes' }, { id: 'sent', kind: 'system', name: 'Sent', folderType: 'sent' }, { id: 'folder:a:f', kind: 'folder', accountId: 'a', folderId: 'f', name: 'Work', path: 'Work' }]
test('migration groups inboxes, system folders and pins with apps off', () => {
  const state = normalizeCards('', entries)
  assert.equal(state.showApps, false)
  assert.ok(state.cards.find(c => c.id === 'virtual').entries.includes('inboxes'))
  assert.ok(state.cards.find(c => c.id === 'pinned').entries.includes('folder:a:f'))
})
test('moving an entry between cards is immutable and unique', () => {
  const state = normalizeCards('', entries)
  const changed = moveEntry(state, 'sent', 'pinned', 0)
  assert.equal(changed.cards.find(c => c.id === 'pinned').entries[0], 'sent')
  assert.equal(changed.cards.flatMap(c => c.entries).filter(id => id === 'sent').length, 1)
  assert.ok(state.cards.find(c => c.id === 'primary').entries.includes('sent'))
})
test('saved custom groups retain order, hidden and collapsed state while adding new entries', () => {
  const state = normalizeCards(JSON.stringify({ cards: [{id:'custom', name:'Personal', hidden:true, collapsed:true, entries:['sent','sent','missing']}], quick:['sent','sent','missing'] }), entries)
  assert.deepEqual(state.cards[0], {id:'custom',name:'Personal',hidden:true,collapsed:true,entries:['sent']})
  assert.deepEqual(quickEntries(state, entries).map(e => e.id), ['sent'])
  assert.equal(moveCard(state, 'custom', 1).cards[1].id, 'custom')
})
test('number shortcuts use key position and ignore Shift/Alt', () => {
  assert.equal(shortcutIndex({code:'Digit1',key:'1',metaKey:true,ctrlKey:false,shiftKey:false,altKey:false}, true),0)
  assert.equal(shortcutIndex({code:'Digit9',key:'9',metaKey:true,ctrlKey:false,shiftKey:false,altKey:false}, true),8)
  // ⌘0 toggles the folder tree (#448); it is not a favourite.
  assert.equal(shortcutIndex({code:'Digit0',key:'0',metaKey:false,ctrlKey:true,shiftKey:false,altKey:false}, false),-1)
  assert.equal(shortcutIndex({code:'Digit1',key:'1',metaKey:true,shiftKey:true}, true),-1)
})
test('missing quick list seeds primary destinations and pins', () => {
  const state = normalizeCards('', entries)
  assert.deepEqual(state.quick, ['inboxes', 'sent', 'folder:a:f'])
})
test('an explicitly saved empty quick list stays empty', () => {
  const state = normalizeCards(JSON.stringify({ quick: [] }), entries)
  assert.deepEqual(state.quick, [])
})
test('reordering quick favorites updates the same order used by number shortcuts', () => {
  const state = normalizeCards(JSON.stringify({ quick: ['inboxes', 'sent', 'folder:a:f'] }), entries)
  const changed = moveQuickEntry(state, 'folder:a:f', 'inboxes', false)
  assert.deepEqual(quickEntries(changed, entries).map(entry => entry.id), ['folder:a:f', 'inboxes', 'sent'])
  assert.deepEqual(quickEntries(state, entries).map(entry => entry.id), ['inboxes', 'sent', 'folder:a:f'])
})
test('defaults include a favorites card for starred folders', () => {
  const state = normalizeCards('', entries)
  assert.ok(state.cards.some(c => c.id === 'favorites'), 'favorites card exists in defaults')
  const favorites = state.cards.find(c => c.id === 'favorites')
  assert.equal(favorites?.hidden, false)
  assert.equal(favorites?.collapsed, false)
  assert.deepEqual(favorites?.entries, [])
})
test('reset restores default cards including favorites', () => {
  const all = [
    { id: 'inboxes', kind: 'inboxes', name: 'All Inboxes' },
    { id: 'starred', kind: 'system', name: 'Starred', folderType: 'starred' },
    { id: 'drafts', kind: 'system', name: 'Drafts', folderType: 'drafts' },
  ]
  // reset() calls normalizeCards with empty raw, so all defaults come back visible
  const reset = normalizeCards('', all)
  assert.ok(reset.cards.some(c => c.id === 'favorites'), 'favorites card present after reset')
  assert.ok(!reset.cards.find(c => c.id === 'primary')?.hidden, 'primary visible after reset')
  assert.ok(!reset.cards.find(c => c.id === 'secondary')?.hidden, 'secondary visible after reset')
})
test('default groupings place system folders in primary and secondary cards', () => {
  const all = [
    { id: 'inboxes', kind: 'inboxes', name: 'All Inboxes' },
    { id: 'starred', kind: 'system', name: 'Starred', folderType: 'starred' },
    { id: 'drafts', kind: 'system', name: 'Drafts', folderType: 'drafts' },
    { id: 'sent', kind: 'system', name: 'Sent', folderType: 'sent' },
    { id: 'trash', kind: 'system', name: 'Trash', folderType: 'trash' },
    { id: 'archive', kind: 'system', name: 'Archived', folderType: 'archive' },
    { id: 'spam', kind: 'system', name: 'Blocked', folderType: 'spam' },
    { id: 'snoozed', kind: 'system', name: 'Snoozed', folderType: 'snoozed' },
  ]
  const state = normalizeCards('', all)
  const primary = state.cards.find(c => c.id === 'primary')
  const secondary = state.cards.find(c => c.id === 'secondary')
  const virtual = state.cards.find(c => c.id === 'virtual')
  assert.deepEqual(primary?.entries, ['starred', 'drafts', 'sent', 'trash'])
  assert.deepEqual(secondary?.entries, ['archive', 'spam', 'snoozed'])
  assert.deepEqual(virtual?.entries, ['inboxes'])
})


test('new profiles expose All folders without overriding saved favorite order',()=>{
  const entries=[{id:'triage',kind:'system',folderType:'triage',name:'All folders'},{id:'inboxes',kind:'inboxes',name:'Inbox'}]
  assert.deepEqual(normalizeCards('',entries).quick,['triage','inboxes'])
  assert.deepEqual(normalizeCards(JSON.stringify({quick:['inboxes']}),entries).quick,['inboxes'])
})
test('the rail highlights the favorite that is the current view (owner 2026-12-17)', () => {
  const at = (accountId, folderId) => ({ accountId, folderId })
  const virtual = { id: 'virtual:v1', kind: 'virtual', name: 'Peliteoria', folderId: 'v1' }
  assert.equal(isCurrentEntry(virtual, at('virtual', 'v1')), true)
  assert.equal(isCurrentEntry(virtual, at('virtual', 'v2')), false)
  assert.equal(isCurrentEntry(entries[2], at('a', 'f')), true)
  assert.equal(isCurrentEntry(entries[2], at('b', 'f')), false)
  assert.equal(isCurrentEntry(entries[0], at('unified', 'inbox')), true)
  assert.equal(isCurrentEntry(entries[1], at('unified', 'sent')), true)
  assert.equal(isCurrentEntry(entries[1], at('unified', 'inbox')), false)
  assert.equal(isCurrentEntry(entries[1], at(null, null)), false)
})

test('an entry that is deleted and brought back keeps its star, badge and place', () => {
  const virtual = id => ({ id: `virtual:${id}`, kind: 'virtual', folderId: id, name: id })
  const all = [...entries, virtual('a'), virtual('b'), virtual('c')]
  const before = normalizeCards(JSON.stringify({ quick: ['inboxes', 'virtual:b', 'sent'], badges: { 'virtual:b': { text: 'LA' } } }), all)
  const place = entryPlace(before, 'virtual:b')
  // Any other change while it is gone saves the layout without it.
  const without = normalizeCards(JSON.stringify(before), all.filter(e => e.id !== 'virtual:b'))
  const saved = JSON.stringify({ ...without, quick: [...without.quick, 'virtual:c'] })
  const back = putBackEntry(normalizeCards(saved, all), 'virtual:b', place)
  assert.deepEqual(back.quick, ['inboxes', 'virtual:b', 'sent', 'virtual:c'])
  assert.deepEqual(back.badges, { 'virtual:b': { text: 'LA' } })
  assert.deepEqual(back.cards.find(c => c.id === 'virtual').entries, before.cards.find(c => c.id === 'virtual').entries)
  // Nothing was lost: nothing changes. Not a favourite: it does not become one.
  assert.equal(putBackEntry(before, 'virtual:b', place), before)
  assert.deepEqual(putBackEntry(before, 'virtual:a', entryPlace(before, 'virtual:a')).quick, before.quick)
  // A rail filled up meanwhile keeps what the user put there.
  const full = { ...before, quick: Array.from({ length: 10 }, (_, i) => `x${i}`) }
  assert.deepEqual(putBackEntry(full, 'virtual:b', place).quick, full.quick)
})
