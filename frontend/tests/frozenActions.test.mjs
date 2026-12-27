import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'
import ts from 'typescript'
const root = new URL('../src/', import.meta.url)
const files = Object.fromEntries(await Promise.all([
  'App.svelte', 'MailWindowApp.svelte', 'lib/components/common/MessageContextMenu.svelte',
  'lib/components/common/SnoozeDialog.svelte', 'lib/components/list/MessageList.svelte',
].map(async path => [path, await readFile(new URL(path, root), 'utf8')])))
function functionBody(source, name) {
  const match = source.match(new RegExp(`(?:async )?function ${name}\\([^\\n]*\\) \\{`))
  assert.ok(match, name)
  let depth = 1, i = match.index + match[0].length
  const start = i
  for (; depth && i < source.length; i++) { if (source[i] === '{') depth++; if (source[i] === '}') depth-- }
  return source.slice(start, i - 1)
}
const js = source => ts.transpileModule(source, { compilerOptions: { target: ts.ScriptTarget.ES2022 } }).outputText
function expression(source, prefix) {
  const start = source.indexOf(prefix) + prefix.length
  assert.ok(start >= prefix.length)
  let depth = 1, i = start
  for (; depth && i < source.length; i++) { if (source[i] === '{') depth++; if (source[i] === '}') depth-- }
  return source.slice(start, i - 1)
}

test('detached viewer forwards false completion rather than turning Later into auto-next', () => {
  const source = files['MailWindowApp.svelte']
  const expr = expression(source.slice(source.indexOf('<ConversationViewer')), 'onActionComplete={')
  const seen = []; const run = new Function('list', `return (${js(`const action = ${expr}`).replace(/^const action = /, '').replace(/;\s*$/, '')})`)({ handleActionComplete: value => seen.push(value) })
  run(false); run(true)
  assert.deepEqual(seen, [false, true])
})

test('detached compose, full reply and inline reply each release their own list', async () => {
  const source = files['MailWindowApp.svelte']; let released = 0; const calls = []
  const compose = functionBody(source, 'compose'), reply = functionBody(source, 'reply')
  const scope = { list: { releaseFrozenOrder: () => released++ }, accountStore: { accounts: [{ account: { id: 'one' } }] }, windowState: { scope: { accountId: 'one' } }, run: fn => fn(), OpenComposerWindow: (...args) => calls.push(args), GetMessage: async () => ({ accountId: 'one' }), $_: x => x }
  const make = body => new Function('scope', `with(scope) { return async function(mode, messageId) { ${js(body)} } }`)(scope)
  await make(compose)(); await make(reply)('reply', 'm')
  const expr = expression(source.slice(source.indexOf('<ConversationViewer')), 'onReplyStart={')
  new Function('list', `return (${expr})`)(scope.list)()
  assert.equal(released, 3); assert.equal(calls.length, 2)
})

test('Later context-menu change and its toast undo reconcile without auto-next', async () => {
  const body = functionBody(files['lib/components/common/MessageContextMenu.svelte'], 'toggleLater')
  const completions = [], notices = []
  const scope = { queueTargets: [{ accountId: 'one', conversationId: 'a' }], laterActionsEnabled: true, laterBusy: false,
    readLaterQueue: { load: async () => {}, has: () => true, setWithUndo: async () => ({ changed: true, operationId: 'undo' }) },
    onActionComplete: value => completions.push(value), $_: x => x,
    undoable: (message, operation, { after }) => notices.push({ message, operation, after }),
    toasts: { error: error => { throw new Error(error) } },
  }
  await new Function('scope', `with(scope) { return async function(kind) { ${js(body)} } }`)(scope)('readLater')
  assert.deepEqual(completions, [false])
  assert.deepEqual([notices.length, notices[0].message, notices[0].operation], [1, 'readLater.removed', 'undo'])
  notices[0].after()
  assert.deepEqual(completions, [false, false])
})

test('primary Later action and bulk Later undo release membership without advancing selection', async () => {
  for (const bulk of [false, true]) {
    const source = files[bulk ? 'lib/components/list/MessageList.svelte' : 'App.svelte']
    const body = functionBody(source, bulk ? 'toggleSelectedLaterQueue' : 'toggleLaterQueue')
    const completions = [], notices = []
    const complete = value => completions.push(value)
    const scope = { selectedConversationAccountId: 'one', selectedAccountId: 'one', selectedThreadId: 'a',
      selectedQueueReady: true, laterQueueMutationInFlight: false, selectedQueueRefs: [{ accountId: 'one', conversationId: 'a' }],
      readLaterQueue: { load: async () => {}, has: () => true, setWithUndo: async () => ({ changed: true, operationId: 'undo' }) },
      messageListRef: { handleActionComplete: complete }, handleActionComplete: complete,
      $_: x => x, addToast: value => { throw new Error(value.message) },
      undoable: (message, operation, { after }) => notices.push({ message, operation, after }),
      toasts: { error: error => { throw new Error(error) } },
    }
    await new Function('scope', `with(scope) { return async function(kind) { ${js(body)} } }`)(scope)('readLater')
    assert.deepEqual(completions, [false])
    assert.deepEqual([notices.length, notices[0].message, notices[0].operation], [1, 'readLater.removed', 'undo'])
    notices[0].after()
    assert.deepEqual(completions, [false, false])
  }
})

test('Snooze offers one undo for all it did, and reconciles restored membership after it', async () => {
  const body = functionBody(files['lib/components/common/SnoozeDialog.svelte'], 'snoozeUntil')
  const events = [], notices = []
  const scope = { busy: false, open: true, targets: [{ accountId: 'one', conversationId: 'a' }, { accountId: 'one', conversationId: 'b' }],
    SnoozeConversationWithUndo: async (_, id) => ({ changed: true, operationId: id }),
    onDone: autoNext => events.push(autoNext), describe: () => 'later', $_: x => x,
    announceSnoozed: targets => targets.map(target => `mail of ${target.conversationId}`),
    undoable: (_, operations, { messageIds, after }) => notices.push({ operations, messageIds, after }),
    toasts: { error: error => { throw new Error(error) } },
  }
  await new Function('scope', `with(scope) { return async function(wakeAt) { ${js(body)} } }`)(scope)(new Date('2026-12-01T12:00:00Z'))
  assert.deepEqual(events, [true])
  assert.deepEqual(notices.map(notice => notice.operations), [['a', 'b']])
  assert.deepEqual(notices[0].messageIds, ['mail of a', 'mail of b'], 'an undo brings these rows back')
  notices[0].after()
  assert.deepEqual(events, [true, false])
})


test('all Snooze callers preserve the completion selection policy', () => {
  for (const name of ['App.svelte', 'MailWindowApp.svelte', 'lib/components/common/MessageContextMenu.svelte']) {
    const source = files[name]
    const expr = expression(source.slice(source.indexOf('<SnoozeDialog')), 'onDone={')
    const results = [], handler = value => results.push(value)
    const run = new Function('messageListRef', 'list', 'onActionComplete', `return (${js(`const callback = ${expr}`).replace(/^const callback = /, '').replace(/;\s*$/, '')})`)({ handleActionComplete: handler }, { handleActionComplete: handler }, handler)
    run(true); run(false)
    assert.deepEqual(results, [true, false], name)
  }
})

test('Snooze undo completion cannot invalidate or advance the next active search result', async () => {
  const body = functionBody(files['lib/components/list/MessageList.svelte'], 'doHandleActionComplete')
  const results = ['A', 'B', 'C'].map(threadId => ({ threadId }))
  const scope = { selectedThreadId: 'A', activeList: results, checkedThreadIds: new Set(), pendingServerActionSelection: null,
    affectedThreadIds: undefined,
    affectedMessageIds: undefined,
    threadIdsForMessageIds: () => [],
    openConversationAffected: (open, affected) => { if (!open) return false; if (!affected) return true; return affected.includes(open) },
    // The open message is the active row here (A was opened, then snoozed).
    openRowThreadId: () => scope.selectedThreadId,
    releaseFrozenOrder: () => {}, captureAutoSelectNext: (_, selected) => ({ originThreadId: selected }),
    isSearchMode: true, found: { rows: results },
    serverSearchResultIdentity: result => result.threadId,
    removeSearchResults: (_, identities) => { for (const id of identities) results.splice(results.findIndex(row => row.threadId === id), 1) },
    onRowActionComplete: () => {}, listContainerRef: null,
    finishAutoSelectAfterSearchAction: (_, autoNext) => { if (autoNext) scope.selectedThreadId = results[0]?.threadId },
  }
  const complete = new Function('scope', `with(scope) { return async function(autoSelectNext) { ${js(body)} } }`)(scope)
  await complete(true)
  assert.equal(scope.selectedThreadId, 'B'); assert.deepEqual(results.map(row => row.threadId), ['B', 'C'])
  results.unshift({ threadId: 'A' }) // successful backend undo restores A
  await complete(false)
  assert.equal(scope.selectedThreadId, 'B'); assert.deepEqual(results.map(row => row.threadId), ['A', 'B', 'C'])
})
