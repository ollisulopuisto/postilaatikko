import { test } from 'node:test'
import assert from 'node:assert/strict'
import ts from 'typescript'
import { readFile } from 'node:fs/promises'
const source = await readFile(new URL('../src/lib/components/list/focusedRow.ts', import.meta.url), 'utf8')
const js = ts.transpileModule(source, { compilerOptions: { target: ts.ScriptTarget.ES2022, module: ts.ModuleKind.ESNext } }).outputText
const { focusedRowKey, findFocusedRow } = await import(`data:text/javascript;base64,${Buffer.from(js).toString('base64')}`)
const rows = [
  { accountId: 'A', folderId: 'inbox-A', threadId: 'shared' },
  { accountId: 'B', folderId: 'inbox-B', threadId: 'shared' },
]

test('auto-selecting the first unified row works without any reader selection', () => {
  const key = focusedRowKey(rows[0], 'unified', 'inbox')
  assert.equal(findFocusedRow(rows, key, 'shared', 'unified', 'inbox'), rows[0])
})
test('list-only keyboard focus on the second duplicate keeps its account and folder', () => {
  const key = focusedRowKey(rows[1], 'unified', 'inbox')
  assert.equal(findFocusedRow(rows, key, 'shared', 'unified', 'inbox'), rows[1])
  // Reordering the rows does not switch the target back to the first account.
  assert.equal(findFocusedRow([...rows].reverse(), key, 'shared', 'unified', 'inbox'), rows[1])
})
test('stale identity and ambiguous thread-only selection never snooze another account', () => {
  const key = focusedRowKey(rows[1])
  assert.equal(findFocusedRow([rows[0]], key, 'shared'), undefined)
  assert.equal(findFocusedRow(rows, null, 'shared'), undefined)
})
test('same-account rows in different folders retain mailbox-qualified identity', () => {
  const copies = [rows[0], { ...rows[0], folderId: 'archive-A' }]
  assert.equal(findFocusedRow(copies, focusedRowKey(copies[1]), 'shared'), copies[1])
})
test('folder-local rows may use the account and folder supplied by the list', () => {
  const local = [{ threadId: 'local-thread' }]
  const key = focusedRowKey(local[0], 'A', 'inbox-A')
  assert.equal(findFocusedRow(local, key, 'local-thread', 'A', 'inbox-A'), local[0])
})

const listSource = await readFile(new URL('../src/lib/components/list/MessageList.svelte', import.meta.url), 'utf8')
const setter = listSource.slice(listSource.indexOf('  function focusConversation('), listSource.indexOf('  // Reader/history restoration'))
const snooze = listSource.slice(listSource.indexOf('  export function snoozeSelection'), listSource.indexOf('  /** Puts the ticked'))
const openRow = listSource.match(/ {2}const openMailRow = .*\n/)[0]
const harnessCode = ts.transpileModule(source.replaceAll('export ', '') + setter + openRow + snooze.replace('export ', ''), { compilerOptions: { target: ts.ScriptTarget.ES2022 } }).outputText
const makeList = new Function('conversations', `
  const accountId='unified',folderId='inbox',checkedThreadIds=new Set(),selectedQueueReady=true,selectedQueueRefs=[];
  const isSearchMode=false,serverSearchMode=false,serverSearchResults=[],searchResults=[],activeList=conversations; let readerSelection=null;
  let selectedThreadId=null,focusedRowIdentity=null; const shown=[];
  const snoozeDialog={show:targets=>{shown.push(targets);return true}};
  ${harnessCode}
  return {focus:focusConversation,open:row=>{readerSelection=row&&{threadId:row._canonicalConversationId||row.threadId,accountId:row.accountId,folderId:row.folderId}},snooze:snoozeSelection,shown};
`)

test('the actual snooze command takes the open conversation of the right account, not the row under the mouse', () => {
  const list = makeList(rows)
  list.focus(rows[0])
  list.snooze()
  assert.deepEqual(list.shown, [], 'nothing open')
  list.open(rows[1])
  list.snooze()
  assert.deepEqual(list.shown, [[{ accountId: 'B', conversationId: 'shared' }]])
})

const script = listSource.slice(listSource.indexOf('>', listSource.lastIndexOf('<script', listSource.indexOf('function focusConversation'))) + 1, listSource.indexOf('</script>', listSource.indexOf('function focusConversation')))
const parsed = ts.createSourceFile('list.ts', script, ts.ScriptTarget.Latest, true, ts.ScriptKind.TS)
const actions = ['getOpenMessageIds', 'getOpenMessageRefs', 'isOpenStarred', 'isOpenUnread', 'getSelectedIndex', 'selectNext', 'selectPrevious', 'pastLeaving']
const methods = parsed.statements.filter(n => ts.isFunctionDeclaration(n) && actions.includes(n.name?.text)).map(n => n.getText(parsed).replace(/^export /, '')).join('\n')
const actionCode = ts.transpileModule(source.replaceAll('export ', '') + setter + openRow + methods, { compilerOptions: { target: ts.ScriptTarget.ES2022 } }).outputText
const makeActionList = new Function('activeList', 'leaving = []', `
  const folderRows={isLeaving:row=>leaving.includes(row)};
  const accountId='unified',folderId='inbox',isUnifiedView=true,isSearchMode=false,filesShown=false,activeCount=activeList.length;
  const document={activeElement:null},scrollToIndex=()=>{},focusActiveRow=()=>{}; let loadMoreButtonRef=null;
  const mailIds=c=>c.messageIds,mailRefs=c=>c.messageIds.map(messageId=>({accountId:c.accountId,messageId}));
  let selectedThreadId=null,focusedRowIdentity=null,readerSelection=null;
  ${actionCode}
  return {focus:focusConversation,open:row=>{readerSelection={threadId:row._canonicalConversationId||row.threadId,accountId:row.accountId,folderId:row.folderId}},${actions.join(',')}};
`)
const actionRows = [
  { ...rows[0], messageIds: ['a-message'], _canonicalConversationId:'a-canonical', isStarred:false, unreadCount:0 },
  { ...rows[1], messageIds: ['b-message'], _canonicalConversationId:'b-canonical', isStarred:true, unreadCount:2 },
]

test('an action takes the open mail of the right account, with matching state, wherever the arrows are', () => {
  const list = makeActionList(actionRows)
  list.open(actionRows[1]); list.focus(actionRows[1]); list.selectPrevious()
  assert.equal(list.getSelectedIndex(),0)
  // App's archive/read/trash context takes these refs, not a bare thread ID.
  assert.deepEqual(list.getOpenMessageRefs(), [{accountId:'B',messageId:'b-message'}])
  assert.deepEqual(list.getOpenMessageIds(), ['b-message'])
  assert.equal(list.isOpenStarred(),true)
  assert.equal(list.isOpenUnread(),true)
})

test('the arrow keys start at the first row, stop at the ends and step over rows on their way out', () => {
  const three = [...actionRows, { ...actionRows[0], threadId: 'c', accountId: 'C', messageIds: ['c-message'] }]
  for (const key of ['selectNext', 'selectPrevious']) {
    const list = makeActionList(three)
    list[key]()
    assert.equal(list.getSelectedIndex(), 0, key)
  }
  const down = makeActionList(three, [three[1]])
  down.focus(three[0]); down.selectNext()
  assert.equal(down.getSelectedIndex(), 2)
  down.selectNext()
  assert.equal(down.getSelectedIndex(), 2, 'the last row')
  down.selectPrevious()
  assert.equal(down.getSelectedIndex(), 0)
  const top = makeActionList(three, [three[0]])
  top.focus(three[1]); top.selectPrevious()
  assert.equal(top.getSelectedIndex(), 1, 'nothing above it stays')
})

test('an open mail that left the list never falls back to the other account for a mailbox mutation', () => {
  const remaining = [...actionRows]
  const list = makeActionList(remaining)
  list.open(actionRows[1]); list.focus(actionRows[0]); remaining.pop()
  assert.deepEqual(list.getOpenMessageRefs(),[])
  assert.deepEqual(list.getOpenMessageIds(),[])
  assert.equal(list.isOpenStarred(),false)
  assert.equal(list.isOpenUnread(),false)
})
