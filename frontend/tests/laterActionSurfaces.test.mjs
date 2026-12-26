import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'
import { loadModule } from './support/loadModule.mjs'
const read = p => readFile(new URL(p, import.meta.url), 'utf8')
const base = '../src/lib/components/'
const viewer = await read(base+'viewer/ConversationViewer.svelte')
const row = await read(base+'list/ConversationRow.svelte')
const list = await read(base+'list/MessageList.svelte')
// Extracted component functions call this new shared focus setter. Supply its
// real implementation (including the account-qualified key) to the harness.
const focusTs = (await import('typescript')).default
const keySource = await read(base+'list/focusedRow.ts')
const focusSource = list.slice(list.indexOf('  function focusConversation('), list.indexOf('  // Reader/history restoration'))
const focusSupport = 'let focusedRowIdentity=null; const accountId="unified",folderId="inbox";' +
  focusTs.transpileModule(keySource.replaceAll('export ', '') + focusSource, {compilerOptions: {target: focusTs.ScriptTarget.ES2022}}).outputText

const menu = await read(base+'common/MessageContextMenu.svelte')
const button = await read(base+'common/LaterQueueButton.svelte')
test('reader toolbar, per-message header and row quick actions include one Later action', () => {
  assert.equal((viewer.match(/<LaterQueueButton /g)||[]).length, 3)
  assert.equal((viewer.match(/kind="replyLater"/g)||[]).length, 0)
  assert.equal((row.match(/<LaterQueueButton /g)||[]).length, 1)
  assert.match(viewer, /conversationId=\{msg.threadId \|\| threadId \|\| ''\}/)
  assert.match(viewer, /accountId=\{msg.accountId \|\| accountId \|\| ''\}/)
})
test('snoozed and multi-selected context menus keep both account-qualified queue actions', () => {
  const queueMenu = menu.slice(menu.indexOf('{#if queueTargets.length > 0}'), menu.indexOf('<!-- Move/Delete actions -->'))
  assert.ok(queueMenu.indexOf("toggleLater('readLater')") < queueMenu.indexOf("folderType === 'snoozed'"))
  assert.ok(!queueMenu.includes("toggleLater('replyLater')"))
  assert.match(row, /laterTargets=\{useMultiSelect \? selectedQueueRefs : undefined\}/)
  assert.equal((list.match(/\{selectedQueueRefs\}/g)||[]).length, (list.match(/<ConversationRow\b/g)||[]).length)
  // One row for the folder, the local search and the server search.
  assert.equal((list.match(/<ConversationRow\b/g)||[]).length, 1)
  assert.equal((list.match(/\{@render mailRow\(/g)||[]).length, 3)
  assert.match(menu, /queueTargets.map\(ref => \(\{ \.\.\.ref \}\)\)/)
  assert.match(menu, /setWithUndo\(ref.accountId, ref.conversationId, inQueue\)/)
})
test('HTML-body menus receive the conversation target and include one Later action', async () => {
  const body = await read(base+'viewer/EmailBody.svelte')
  const message = await read(base+'viewer/ConversationMessage.svelte')
  assert.equal((message.match(/\{conversationId\}/g)||[]).length, 2)
  assert.equal((body.match(/<LaterQueueButton /g)||[]).length, 1)
})
test('queue buttons share existing APIs, labels, ready/busy guards, hints and operation-specific Undo', async () => {
  for (const part of ['laterQueue.setWithUndo(accountId, conversationId, target)', 'result.operationId, { after: onComplete }', 'aria-pressed={inQueue}', '!queue.ready', 'withShortcut(label, shortcut)', 'ariaKeyshortcuts(shortcut)']) assert.ok(button.includes(part), part)
  for (const locale of ['en','fi']) {
    const values = JSON.parse(await read('../src/lib/i18n/locales/'+locale+'.json'))
    for (const kind of ['readLater','replyLater']) for (const key of ['remove','added','removed','failed']) assert.ok(values[kind][key], `${locale}.${kind}.${key}`)
    // The add action is named once, by the command registry (owner 2026-12-11).
    assert.ok(values.shortcuts.action.readLater, `${locale}.shortcuts.action.readLater`)
  }
})

const { conversationsKnown, distinctConversations, distinctMailRefs } = await loadModule('components/list/rowMails.ts')
const { selectionActions } = await loadModule('components/list/selectionActions.ts')
const { serverResultRow } = await loadModule('components/list/searchRows.ts')

// The mail server and the store, one answer per call.
const backend = {}
globalThis.window = { go: { app: { App: new Proxy({}, { get: (_, name) => (...args) => backend[name](...args) }) } } }
const { ServerSearch } = await loadModule('components/list/serverSearch.svelte.ts')
const plain = rows => JSON.parse(JSON.stringify(rows))

/** The list's own way to open a server result, with the real search behind it. */
function resultOpener(rows, { checked = [], selected = rows[0].threadId } = {}) {
  const code = focusTs.transpileModule(list.slice(list.indexOf('  async function openServerResult('), list.indexOf('  function isMissingServerSearchResult')), { compilerOptions: { target: focusTs.ScriptTarget.ES2022 } }).outputText
  const server = new ServerSearch(found => found, () => {})
  server.rows = rows
  const opened = [], errors = []
  const list_ = new Function('server', 'onConversationSelect', 'toasts', 'removeSearchResults', 'isMissingServerSearchResult', 'console', `
    let checkedThreadIds = new Set(${JSON.stringify(checked)}), searchQuery = 'query', searchSource = 'server', selectedThreadId = ${JSON.stringify(selected)};
    ${focusSupport}
    ${code}
    return { open: openServerResult, select: id => selectedThreadId = id, selected: () => selectedThreadId, checks: () => [...checkedThreadIds] };`)(
    server, (...args) => opened.push(args), { error: text => errors.push(text) }, () => assert.fail('nothing to remove'), () => false, { error: () => errors.push('logged') })
  return { ...list_, server, opened, errors, rows: () => plain(server.rows), open: index => list_.open(server.rows[index], server.rows[index].folderId, server.rows[index].accountId) }
}

test('unresolved IMAP result queue actions are disabled and excluded from bulk targets', () => {
  assert.equal(serverResultRow({accountId:'A',folderId:'inbox',uid:42,isLocal:true,messageId:'msg-A'})._queueCanonical, false)
  assert.match(list, /queueActionsEnabled=\{row\._queueCanonical !== false\}/)
  assert.match(list, /backendConversationId=\{row\._queueCanonical === undefined \? undefined : row\._canonicalConversationId \|\| ''\}/)
  assert.deepEqual(distinctConversations([{accountId:'A',threadId:'t',_queueCanonical:false}],null),[])
  assert.match(row, /conversationId=\{queueActionsEnabled \? backendConversationId : ''\}/)
  assert.match(menu, /if \(!laterActionsEnabled \|\| laterBusy/)
})

test('one failed selected conversation does not skip later targets or lose successful Undo receipts', async () => {
  const ts = (await import('typescript')).default
  const start = menu.indexOf('  async function toggleLater(')
  const end = menu.indexOf('  async function handleUnsnooze()', start)
  const source = menu.slice(start, end) + '\nexport { toggleLater }'
  const { outputText } = ts.transpileModule(source, { compilerOptions: { module: ts.ModuleKind.ESNext, target: ts.ScriptTarget.ES2022 } })
  const calls = [], notices = []
  const queue = { load: async () => {}, has: () => false, setWithUndo: async (account, conversation) => {
    calls.push([account,conversation]); if (conversation === 'B') throw new Error('offline')
    return {changed:true,operationId:'op-'+conversation}
  } }
  const factory = new Function('queueTargets','laterActionsEnabled','laterBusy','readLaterQueue','replyLaterQueue','toasts','$_','undoable','onActionComplete', outputText.replace(/export \{ toggleLater \};?/, '')+'; return toggleLater;')
  const handler = factory(['A','B','C'].map(conversationId=>({accountId:'one',conversationId})),true,false,queue,{}, {error:(...args)=>notices.push(args)},x=>x,(...args)=>notices.push(args),()=>{})
  await handler('readLater')
  assert.deepEqual(calls.map(c=>c[1]), ['A','B','C'])
  assert.equal(notices.filter(n=>n[0]==='readLater.added').length,2)
  assert.equal(notices.filter(n=>n[0]==='readLater.failed').length,1)
  assert.deepEqual(notices.filter(n=>n[0]==='readLater.added').map(n=>n[1]), ['op-A','op-C'])
})

test('queue readiness never removes ordinary checked message refs and disables mixed selections', async () => {
  const ordinary = list.slice(list.indexOf('  const selectedMessageRefs'), list.indexOf('  const selectedQueueReady'))
  assert.doesNotMatch(ordinary, /_queueCanonical|conversationsKnown/)
  assert.deepEqual(distinctMailRefs([{accountId:'A',threadId:'t',messageIds:['m'],_queueCanonical:false}],null),[{accountId:'A',messageId:'m'}])
  assert.match(list, /if \(!selectedQueueReady \|\| laterQueueMutationInFlight/)
  assert.equal((list.match(/queueReady: selectedQueueReady/g)||[]).length, 1)
  const later = queueReady => selectionActions({hasUnread:true,hasUnstarred:true,allReadLater:false,queueReady,queueCount:2,folderType:'inbox',allMailSearch:false},key=>key).filter(item=>item.disabled).map(item=>item.id)
  assert.deepEqual([later(true), later(false)], [[], ['mail.readLater','mail.snooze']])
  assert.equal((list.match(/\{selectedQueueReady\}/g)||[]).length,1)
  assert.match(row,/laterActionsEnabled=\{useMultiSelect \? selectedQueueReady : queueActionsEnabled\}/)
  const bar = await read(base+'kit/ActionBar.svelte')
  assert.equal((bar.match(/disabled=\{disabled \|\| action.disabled\}/g)||[]).length,2)
})

test('a local server result is resolved by its message, without bypassing identity or race checks', async () => {
  const start = () => resultOpener([{accountId:'A',folderId:'inbox',threadId:'row',subject:'aihe',messageIds:['m'],_isLocal:true,_queueCanonical:false,_uid:1}])
  // A message without a conversation of its own stands for itself.
  backend.GetMessage = async id => ({ id, accountId: 'A' })
  let state = start(); await state.open(0)
  assert.deepEqual(state.opened, [['m', 'inbox', 'A', 'aihe']])
  assert.deepEqual([state.rows()[0]._canonicalConversationId, state.rows()[0]._queueCanonical], ['m', true])
  for (const [why, answer] of [['another account', { id: 'm', accountId: 'B' }], ['no id', { accountId: 'A', threadId: 't' }], ['gone', null]]) {
    backend.GetMessage = async () => answer
    state = start(); await state.open(0)
    assert.deepEqual([state.opened, state.rows()[0]._queueCanonical], [[], false], why)
  }
  // A newer opening, and a result that was replaced meanwhile.
  for (const meanwhile of [state => state.server.forgetOpening(), state => { state.server.rows = plain(state.server.rows) }]) {
    let answer; backend.GetMessage = () => new Promise(resolve => { answer = resolve })
    state = start(); const opening = state.open(0)
    meanwhile(state); answer({ id: 'm', accountId: 'A', threadId: 't' }); await opening
    assert.deepEqual([state.opened, state.rows()[0]._queueCanonical], [[], false])
  }
})

test('queue readiness and targets use the active source rather than hidden unresolved cache rows', async () => {
  const ts = (await import('typescript')).default
  const source = list.slice(list.indexOf('  const selectedQueueRows'), list.indexOf('  const selectedAllReadLater'))
  const { outputText } = ts.transpileModule(source, { compilerOptions: { target: ts.ScriptTarget.ES2022 } })
  const queue = new Function('conversationsKnown','distinctConversations','isSearchMode','found','conversations','checkedThreadIds','accountId','$derived',outputText+'; return {selectedQueueReady,selectedQueueRefs};')
  const select = (search, fromServer, server, local, ...state) => queue(conversationsKnown, distinctConversations, search, { rows: fromServer ? server : local }, ...state)
  assert.match(list, /const found = \$derived\(searchSource === 'server' \? server : local\)/)
  const valid = {accountId:'one',threadId:'msg-no-thread',messageIds:['msg-no-thread']}
  const unresolved = {...valid,_queueCanonical:false}
  const checked=new Set(['msg-no-thread'])
  const local=select(true,false,[unresolved],[valid],[],checked,'one',x=>x)
  assert.equal(local.selectedQueueReady,true)
  assert.deepEqual(local.selectedQueueRefs,[{accountId:'one',conversationId:'msg-no-thread'}])
  const server=select(true,true,[unresolved],[valid],[],checked,'one',x=>x)
  assert.equal(server.selectedQueueReady,false)
  assert.deepEqual(server.selectedQueueRefs,[])
  const folder=select(false,true,[unresolved],[],[valid],checked,'one',x=>x)
  assert.equal(folder.selectedQueueReady,true)
  assert.deepEqual(folder.selectedQueueRefs,local.selectedQueueRefs)
  const mixed=select(true,true,[unresolved,{...valid,threadId:'resolved',_queueCanonical:true}],[],[],new Set(['msg-no-thread','resolved']),'one',x=>x)
  assert.equal(mixed.selectedQueueReady,false)
})

test('fetching a result with a shared mailbox UID updates only its account-qualified row', async () => {
  const a={accountId:'A',folderId:'inbox-A',threadId:'uid-A',_uid:42,_isLocal:false,_queueCanonical:false}
  const b={accountId:'B',folderId:'inbox-B',threadId:'uid-B',_uid:42,_isLocal:false,_queueCanonical:false}
  const c={...b,folderId:'archive-B',threadId:'uid-C'}
  const asked=[]
  backend.FetchServerMessage=async(...args)=>{asked.push(args);return {id:'message-B',threadId:'thread-B',accountId:'B'}}
  const state=resultOpener([a,b,c],{selected:'uid-B'})
  await state.open(1)
  assert.deepEqual(asked,[['B','inbox-B',42]])
  assert.deepEqual(state.rows()[0],a)
  assert.deepEqual(state.rows()[2],c)
  assert.deepEqual(state.rows()[1],{...b,_canonicalConversationId:'thread-B',messageIds:['message-B'],snippet:'',_isLocal:true,_queueCanonical:true})
  assert.deepEqual(state.opened,[['thread-B','inbox-B','B',undefined]])
  backend.FetchServerMessage=async()=>({id:'message-A',threadId:'thread-A',accountId:'A'})
  const wrong=resultOpener([a,b],{selected:'uid-B'})
  await wrong.open(1)
  assert.deepEqual(wrong.opened,[],'must not open mismatched account')
  assert.deepEqual(wrong.rows(),[a,b])
})

test('late local and fetched server opens cannot replace a newer click or keyboard selection', async () => {
  for(const mode of ['local','remote']) for(const outcome of ['success','failure']) {
    const a={threadId:'rowA',accountId:'A',folderId:'inbox',_uid:42,messageIds:['messageA'],_isLocal:mode==='local',_queueCanonical:false}
    let complete,fail
    backend.GetMessage=backend.FetchServerMessage=()=>new Promise((resolve,reject)=>{complete=resolve;fail=reject})
    const state=resultOpener([a])
    const request=state.open(0)
    // The shared selection state is changed by mouse, j/k, first/last and notifications.
    state.select('rowB')
    if(outcome==='success') complete({id:'messageA',threadId:'threadA',accountId:'A'})
    else fail(new Error('stale lookup failed'))
    await request
    assert.deepEqual([state.opened,state.errors],[[],[]],`${mode}/${outcome}`)
    assert.equal(state.selected(),'rowB')
    assert.deepEqual(state.rows(),[a])
    assert.equal(state.server.error,null)
  }
  const keyboard=list.slice(list.indexOf('  export function openSelected()'),list.indexOf('  // Select a specific thread by ID'))
  assert.match(keyboard,/openConversation\(activeList\[index\] as any\)/)
})

test('keyboard opening preserves checked rows and resolves server rows through shared reader path', async () => {
  const ts=(await import('typescript')).default
  const shared=list.slice(list.indexOf('  function openConversation('),list.indexOf('  async function openServerResult('))
  const keyboard=list.slice(list.indexOf('  export function openSelected()'),list.indexOf('  // Select a specific thread by ID')).replace('export function','function')
  const code=ts.transpileModule(shared+keyboard,{compilerOptions:{target:ts.ScriptTarget.ES2022}}).outputText
  const factory=new Function('activeList','onConversationSelect','openServerResult','server',`
    const pinInboxGroupForConversation=id=>{}; let selectedThreadId='A', checkedThreadIds=new Set(['A','B']);
    const isUnifiedView=false,isVirtualFolderView=false,isSearchMode=true,filesShown=false,folderId='inbox',accountId='one',searchSource='server';
    const getSelectedIndex=()=>0;
    ${code}
    return {open:openSelected,checks:()=>[...checkedThreadIds]};`)
  for(const kind of ['ordinary','local','remote']) {
    const calls=[]; let superseded=0
    const row={threadId:'A',accountId:'one',folderId:'inbox',_uid:42,...(kind==='local'?{_isLocal:true,_queueCanonical:false}:kind==='remote'?{_isLocal:false}:{})}
    const state=factory([row],(...args)=>calls.push(['reader',...args]),result=>calls.push([result._isLocal?'local':'remote']),{forgetOpening:()=>{superseded+=1}})
    state.open()
    assert.deepEqual(state.checks(),['A','B'])
    assert.equal(superseded,1)
    assert.equal(calls.length,1)
    assert.equal(calls[0][0],kind==='ordinary'?'reader':kind)
  }
})

test('canonical server resolution carries checked IDs forward and opening does not release frozen order', async () => {
  backend.GetMessage=backend.FetchServerMessage=async()=>({accountId:'one',id:'message',threadId:'canonical'})
  for(const kind of ['local','remote']) {
    const row={threadId:'provisional',accountId:'one',folderId:'inbox',_uid:42,messageIds:['message'],_isLocal:kind==='local'}
    const state=resultOpener([row],{checked:['provisional','other']}); await state.open(0)
    assert.deepEqual(state.checks(),['provisional','other'])
    assert.equal(state.rows()[0]._canonicalConversationId,'canonical')
    assert.equal(state.rows()[0].threadId,'provisional')
  }
  const shared=list.slice(list.indexOf('  function openConversation'),list.indexOf('  async function openServerResult('))
  assert.doesNotMatch(shared,/releaseFrozenOrder\(/)
  assert.doesNotMatch(shared,/checkedThreadIds = new Set/)
})

test('same-UID server rows keep independent checked keys through canonical resolution', async () => {
  backend.FetchServerMessage=async account=>({accountId:account,id:'msg-'+account,threadId:'thread-'+account})
  const rows=[['A','inbox'],['B','inbox'],['A','archive']].map(([accountId,folderId])=>serverResultRow({accountId,folderId,uid:42,isLocal:false}))
  assert.equal(new Set(rows.map(r=>r.threadId)).size,3)
  const state=resultOpener(rows,{checked:rows.map(r=>r.threadId)})
  await state.open(0)
  assert.deepEqual(state.checks(),rows.map(r=>r.threadId))
  assert.deepEqual(state.rows().filter(r=>state.checks().includes(r.threadId)).map(r=>r.accountId),['A','B','A'])
  assert.deepEqual(state.rows().map(r=>r._queueCanonical),[true,false,false])
})

test('same canonical RFC thread in two accounts never checks or queues the unselected account', async () => {
  const derived=list.slice(list.indexOf('  const selectedQueueRows'),list.indexOf('  const selectedAllReadLater'))
  const queueCode=focusTs.transpileModule(derived,{compilerOptions:{target:focusTs.ScriptTarget.ES2022}}).outputText
  const targets=new Function('conversationsKnown','distinctConversations','found','checkedThreadIds',`const isSearchMode=true,conversations=[],accountId='unified',$derived=x=>x;${queueCode};return selectedQueueRefs`)
  backend.FetchServerMessage=async account=>({accountId:account,id:'msg-'+account,threadId:'root@example.org'})
  backend.GetMessage=async()=>({accountId:'A',id:'msg-A',threadId:'root@example.org'})
  for(const kind of ['local','remote']) {
    const a=serverResultRow({accountId:'A',folderId:'inbox-A',uid:42,isLocal:kind==='local',messageId:kind==='local'?'msg-A':undefined})
    const b={...serverResultRow({accountId:'B',folderId:'inbox-B',uid:42,isLocal:true,messageId:'msg-B'}),_canonicalConversationId:'root@example.org',_queueCanonical:true}
    const state=resultOpener([a,b],{checked:[a.threadId]}); await state.open(0)
    assert.deepEqual(state.rows().map(r=>r._canonicalConversationId),['root@example.org','root@example.org'])
    assert.deepEqual(state.checks(),[a.threadId])
    assert.deepEqual(targets(conversationsKnown,distinctConversations,{rows:state.rows()},new Set(state.checks())),[{accountId:'A',conversationId:'root@example.org'}])
  }
  assert.match(row,/conversationId=\{useMultiSelect \? undefined : backendConversationId\}/)
  assert.match(row,/OpenReaderWindow\(accountId, folderId, backendConversationId/)
})

test('reader restoration preserves selected same-thread UID and matches both account and folder', async () => {
  const ts=(await import('typescript')).default
  const source=list.slice(list.indexOf('  function serverRowForReaderSelection'),list.indexOf('  $effect(() => {\n    const selection = readerSelection'))
  const code=ts.transpileModule(source,{compilerOptions:{target:ts.ScriptTarget.ES2022}}).outputText
  const resolve=new Function(code+';return serverRowForReaderSelection;')()
  const first={threadId:'uid-41',_canonicalConversationId:'T',accountId:'A',folderId:'inbox'}
  const second={...first,threadId:'uid-42'}
  const folder={...first,threadId:'uid-43',folderId:'archive'}
  const account={...first,threadId:'uid-44',accountId:'B'}
  const rows=[first,second,folder,account]
  assert.equal(resolve(rows,{threadId:'T',accountId:'A',folderId:'inbox'},'uid-42'),second)
  assert.equal(resolve(rows,{threadId:'T',accountId:'A',folderId:'inbox'},'uid-43'),first)
  assert.equal(resolve(rows,{threadId:'T',accountId:'B',folderId:'inbox'},'uid-42'),account)
  assert.equal(resolve(rows,{threadId:'T',accountId:'A',folderId:'archive'},'uid-42'),folder)
  assert.equal(resolve(rows,{threadId:'T',accountId:'C',folderId:'inbox'},null),undefined)
  assert.match(list,/serverRowForReaderSelection\(server\.rows, selection, untrack\(\(\) => selectedThreadId\)\)/)
})
