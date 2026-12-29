import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'
const read = p => readFile(new URL(p, import.meta.url), 'utf8')
const toast = await read('../src/lib/components/common/PendingSendToast.svelte')
const app = await read('../src/App.svelte')
test('quiet toast has no numeric countdown and its ring is silent', () => {
  assert.doesNotMatch(toast, /countdown|seconds|role="progressbar"|setInterval|setTimeout/)
  assert.match(toast, /aria-hidden="true"/)
  assert.match(toast, /motion-reduce:transition-none/)
  assert.match(toast, /role="status" aria-live="polite" aria-atomic="true"/)
  assert.doesNotMatch(app, /pendingRemaining|pendingSend\.countdown/)
})
test('Undo and Send now keep the existing dispatch/cancel paths and lock during dispatch', () => {
  assert.match(toast, /onclick=\{onSendNow\}/)
  assert.match(toast, /onclick=\{onUndo\}/)
  assert.equal((toast.match(/disabled=\{dispatching\}/g) || []).length, 3)
  assert.match(app, /onSendNow=\{\(\) => void pendingDispatch\(pendingSends\[0\]\)\}/)
  assert.match(app, /onUndo=\{\(\) => void pendingCancel\(pendingSends\[0\]\)\}/)
  assert.match(app, /await CancelPendingSend\(ps.id\)/)
  assert.match(app, /if \(ps.draftId\) await handleEditDraft\(ps.draftId, \{ accountId: ps.accountId, focusRecipients: editRecipients \}\)/)
})
test('queued notification no longer instructs the user to click a countdown', async () => {
  const en = JSON.parse(await read('../src/lib/i18n/locales/en.json'))
  const fi = JSON.parse(await read('../src/lib/i18n/locales/fi.json'))
  for (const locale of [en, fi]) {
    assert.doesNotMatch(locale.composer.sendQueued, /30|countdown|laskuri/)
    assert.ok(locale.pendingSend.queued)
    assert.ok(locale.pendingSend.sending)
    assert.ok(locale.pendingSend.undo)
  }
})
test('remote pending dispatch uses durable queue ID and leaves helper-owned cleanup alone', () => {
  assert.match(app, /remoteHandled = await DispatchRemotePendingSend\(ps.id\)/)
  assert.match(app, /if \(!remoteHandled\) \{/)
  assert.match(app, /if \(ps.draftId && !remoteHandled && !keepDraft\) \{/)
  assert.match(app, /EventsOn\('pending-send:warning'/)
})
test('local delivery errors cannot enter the remote claim retry path', () => {
  const dispatch=app.slice(app.indexOf('function pendingDispatch'), app.indexOf('async function finishQuitRequest'))
  assert.match(dispatch,/localAttempted = true\s+keepDraft = await SendMessageWithDraftGuard/)
  assert.match(dispatch,/if \(localAttempted\) \{\s+pendingRemove\(ps.id\)/)
})

test('failed mode lookup and failed reload never arm an automatic resend', () => {
  const failure=app.slice(app.indexOf('} catch (err) {',app.indexOf('function pendingDispatch')), app.indexOf('// SMTP accepted'))
  assert.doesNotMatch(failure,/ps.dispatchAt =/)
  assert.match(failure,/pendingRemove\(ps.id\)/)
})

test('a sent mail without a saved copy keeps its draft, and any other sent mail does not', async () => {
  const { default: ts } = await import('typescript')
  const { runInNewContext } = await import('node:vm')
  const source=app.slice(app.indexOf('  function pendingDispatch('),app.indexOf('  async function finishQuitRequest'))
  const js=ts.transpileModule(source,{compilerOptions:{target:ts.ScriptTarget.ES2022}}).outputText
  for (const keep of [true, false]) {
    const calls=[], call=name=>async()=>{calls.push(name)}
    const sandbox={pendingSendDispatches:new Map(),DispatchRemotePendingSend:async()=>false,SendMessageWithDraftGuard:async()=>keep,
      CompletePendingSend:call('complete'),DeleteDraft:call('delete draft'),ClearDraftHistory:call('clear history'),
      pendingRemove:()=>{},addToast:toast=>calls.push(toast.message),$_:key=>key,sendErrorMessage:String,messageListRef:null,JSON,console}
    runInNewContext(js,sandbox)
    assert.equal(await sandbox.pendingDispatch({id:'one',accountId:'a',draftId:'d',payload:'{}'}),true)
    assert.deepEqual(calls,[...(keep?[]:['delete draft','clear history']),'complete','composer.messageSent'])
  }
})

test('attempted local delivery never retries when cleanup and reload both fail', async () => {
  const { default: ts } = await import('typescript')
  const { runInNewContext } = await import('node:vm')
  const source=app.slice(app.indexOf('  function pendingDispatch('),app.indexOf('  async function finishQuitRequest'))
  const js=ts.transpileModule(source,{compilerOptions:{target:ts.ScriptTarget.ES2022}}).outputText
  let sends=0,removes=0,reloads=0
  const sandbox={pendingSendDispatches:new Map(),DispatchRemotePendingSend:async()=>false,
    SendMessageWithDraftGuard:async()=>{sends++;throw Error('uncertain delivery')},
    CompletePendingSend:async()=>{throw Error('cleanup failed')},
    ListPendingSends:async()=>{reloads++;throw Error('reload failed')},
    pendingRemove:()=>{removes++},addToast:()=>{},$_:key=>key,sendErrorMessage:String,Date,JSON,console}
  runInNewContext(js,sandbox)
  const item={id:'one',accountId:'a',draftId:'d',payload:'{}',dispatchAt:'original'}
  assert.equal(await sandbox.pendingDispatch(item),false)
  assert.equal(sends,1);assert.equal(removes,1);assert.equal(reloads,0)
  assert.equal(item.dispatchAt,'original');assert.equal(item.dispatching,true)
})

test('unknown dispatch mode is never retried after a failed reload', async () => {
  const { default: ts } = await import('typescript')
  const { runInNewContext } = await import('node:vm')
  const source=app.slice(app.indexOf('  function pendingDispatch('),app.indexOf('  async function finishQuitRequest'))
  const js=ts.transpileModule(source,{compilerOptions:{target:ts.ScriptTarget.ES2022}}).outputText
  let removes=0,reloads=0,sends=0
  const sandbox={pendingSendDispatches:new Map(),DispatchRemotePendingSend:async()=>{throw Error('mode unknown')},
    SendMessageWithDraftGuard:async()=>{sends++},CompletePendingSend:async()=>{throw Error('cleanup failed')},
    ListPendingSends:async()=>{reloads++;throw Error('reload failed')},pendingRemove:()=>{removes++},addToast:()=>{},$_:key=>key,sendErrorMessage:String,Date,JSON,console}
  runInNewContext(js,sandbox)
  const item={id:'one',payload:'{}',dispatchAt:'original'}
  assert.equal(await sandbox.pendingDispatch(item),false)
  assert.equal(sends,0);assert.equal(removes,1);assert.equal(reloads,1)
  assert.equal(item.dispatchAt,'original');assert.equal(item.dispatching,true)
})

test('verified pending claim failure keeps explicit controls without a countdown', async () => {
  const { default: ts } = await import('typescript')
  const { runInNewContext } = await import('node:vm')
  const source=app.slice(app.indexOf('  function pendingDispatch('),app.indexOf('  async function finishQuitRequest'))
  const js=ts.transpileModule(source,{compilerOptions:{target:ts.ScriptTarget.ES2022}}).outputText
  let removes=0
  const item={id:'one',payload:'{}',dispatchAt:'original'}
  const sandbox={pendingSendDispatches:new Map(),DispatchRemotePendingSend:async()=>{throw Error('claim failed')},
    CompletePendingSend:async()=>{},ListPendingSends:async()=>[{id:'one'}],pendingRemove:()=>{removes++},addToast:()=>{},$_:key=>key,sendErrorMessage:String,Date,JSON,console}
  runInNewContext(js,sandbox)
  assert.equal(await sandbox.pendingDispatch(item),false)
  assert.equal(removes,0);assert.equal(item.manualRecovery,true);assert.equal(item.dispatching,false)
  assert.match(app,/!ps.manualRecovery && !ps.dispatching/)
})

test('manual recovery has a persistent localized action-needed status', async () => {
  assert.match(app,/manualRecovery=\{!!pendingSends\[0\].manualRecovery\}/)
  for(const code of ['en','fi']){
    const locale=JSON.parse(await read(`../src/lib/i18n/locales/${code}.json`))
    assert.ok(locale.pendingSend.recoveryRequired)
  }
})

test('undo bar shows reply mode and recipients and can reopen the draft at the To field', async () => {
  const composer = await read('../src/lib/components/composer/Composer.svelte')
  const en = JSON.parse(await read('../src/lib/i18n/locales/en.json'))
  assert.match(toast, /data-pending-send-recipients/)
  assert.match(toast, /onclick=\{onEditRecipients\}/)
  assert.match(app, /summary=\{pendingSummary\(pendingSends\[0\]\.payload\)\}/)
  assert.match(app, /pendingCancel\(pendingSends\[0\], true\)/)
  assert.match(composer, /if \(focusRecipients\) \{\s+toInputRef\?\.focus\(\)/)
  assert.match(composer, /const displayMode = \$derived\(composeMode\(initialMessage\)\)/) // the mode itself: composeMessage.test.mjs
  for (const k of ['reply', 'replyAll', 'to', 'cc', 'bcc', 'editRecipients', 'goesTo', 'goesToMany']) assert.ok(en.pendingSend[k], k)
})

test('editing a draft without an explicit account keeps the conversation account fallback', async () => {
  assert.match(app, /const accountId = \(options\.accountId \? resolveAccountId\(options\.accountId\) : undefined\) \|\| resolveAccountId\(selectedConversationAccountId\) \|\| resolveAccountId\(selectedAccountId\)/)
  const composer = await read('../src/lib/components/composer/Composer.svelte')
  assert.match(composer, /buildComposeMessage\(composerFields\(\), .*, initialMessage\?\.reply_mode\)/) // stored as given: composeMessage.test.mjs
})

test('the bar names everyone a waiting mail goes to, and survives a payload it cannot read', async () => {
  const { default: ts } = await import('typescript')
  const source = await read('../src/lib/composer/pendingSummary.ts')
  const js = ts.transpileModule(source, { compilerOptions: { target: ts.ScriptTarget.ES2022, module: ts.ModuleKind.ES2022 } }).outputText
  const { pendingSummary } = await import(`data:text/javascript,${encodeURIComponent(js)}`)
  const mail = { reply_mode: 'reply-all', to: [{ name: 'Anna, A.', address: 'a@example.test' }, { name: '', address: 'b@example.test' }], cc: null, bcc: [{ name: 'Carl', address: 'c@example.test' }] }
  assert.deepEqual(pendingSummary(JSON.stringify(mail)), { mode: 'reply-all', people: ['Anna, A.', 'b@example.test', 'Carl'], to: 'Anna, A. <a@example.test>, b@example.test', cc: '', bcc: 'Carl <c@example.test>' })
  for (const bad of ['', '{', 'null', '{}']) assert.deepEqual(pendingSummary(bad), { mode: '', people: [], to: '', cc: '', bcc: '' })
})
