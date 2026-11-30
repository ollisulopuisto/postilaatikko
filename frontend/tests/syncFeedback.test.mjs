// Manual sync-all feedback (#379). SyncAllComplete resolves before background
// body downloads finish, so the success toast must wait until every account has
// stopped syncing, and report a failure instead of "complete" when one failed.

import { test } from 'node:test'
import assert from 'node:assert/strict'
import ts from 'typescript'
import { readFile } from 'node:fs/promises'

async function load(relative) {
  const source = await readFile(new URL(relative, import.meta.url), 'utf8')
  const { outputText } = ts.transpileModule(source, {
    compilerOptions: { module: ts.ModuleKind.ESNext, target: ts.ScriptTarget.ES2022 },
  })
  return import(`data:text/javascript;base64,${Buffer.from(outputText).toString('base64')}`)
}
const read = path => readFile(new URL(path, import.meta.url), 'utf8')
const { manualSyncOutcome, formatLastSyncTime } = await load('../src/lib/sidebar/syncFeedback.ts')

test('still pending while any account keeps syncing in the background', () => {
  assert.deepEqual(manualSyncOutcome([{ id: 'a', syncing: false, error: null }, { id: 'b', syncing: true, error: null }]), { kind: 'pending' })
})

test('pending wins over an error on another account until everything settles', () => {
  assert.deepEqual(manualSyncOutcome([{ id: 'a', syncing: true, error: null }, { id: 'b', syncing: false, error: 'boom' }]), { kind: 'pending' })
})

test('success once every account stopped syncing with no error', () => {
  assert.deepEqual(manualSyncOutcome([{ id: 'a', syncing: false, error: null }, { id: 'b', syncing: false, error: null }]), { kind: 'success' })
  assert.deepEqual(manualSyncOutcome([]), { kind: 'success' })
})

test('error reports the failing account message, not success', () => {
  assert.deepEqual(manualSyncOutcome([{ id: 'a', syncing: false, error: null }, { id: 'b', syncing: false, error: 'auth failed' }]), { kind: 'error', message: 'auth failed' })
})

test('background folder:syncError (stored in syncErrors, account.error null) is an error, not success', () => {
  const accounts = [{ id: 'a', syncing: false, error: null }, { id: 'b', syncing: false, error: null }]
  assert.deepEqual(manualSyncOutcome(accounts, { b: { error: 'mailbox unavailable' } }), { kind: 'error', message: 'mailbox unavailable' })
  assert.deepEqual(manualSyncOutcome(accounts, {}), { kind: 'success' })
  assert.deepEqual(manualSyncOutcome([{ id: 'a', syncing: true, error: null }], { a: { error: 'x' } }), { kind: 'pending' })
})

test('last-synced time is a short local clock time', () => {
  assert.match(formatLastSyncTime(new Date(2026, 10, 30, 9, 5)), /\d{1,2}[:.]05/)
})

test('Sidebar wires the toast to the real end of sync, tooltip to the last sync time', async () => {
  const sidebar = await read('../src/lib/components/sidebar/Sidebar.svelte')
  // The success toast comes only from the watcher, never straight after the call returns.
  assert.equal((sidebar.match(/toasts\.success\(\$_\('sidebar\.syncComplete'\)\)/g) || []).length, 1)
  const call = sidebar.slice(sidebar.indexOf('await accountStore.syncAllComplete()\n      watchingManualSync'))
  assert.ok(call.startsWith('await accountStore.syncAllComplete()\n      watchingManualSync = true'))
  assert.match(sidebar, /export async function cancelSync\(\) \{\n\s+watchingManualSync = false/)
  assert.match(sidebar, /toasts\.error\(`\$\{\$_\('sidebar\.syncFailed'\)\}: \$\{err instanceof Error/)
  assert.match(sidebar, /\$_\('sidebar\.synced', \{ values: \{ time: formatLastSyncTime\(last\) \} \}\)/)
  assert.match(sidebar, /\$_\('sidebar\.notSynced'\)/)
})

test('new strings exist in en and fi', async () => {
  for (const l of ['en', 'fi']) {
    const j = JSON.parse(await read(`../src/lib/i18n/locales/${l}.json`))
    assert.ok(j.sidebar.syncComplete && j.sidebar.syncFailed, l)
  }
})

// Runs the production folder:syncError listener body (not a simulated rejected
// call) and feeds the resulting store state to the feedback outcome.
test('production folder:syncError listener state yields an error outcome', async () => {
  const source = await read('../src/lib/stores/accounts.svelte.ts')
  const start = source.indexOf("EventsOn('folder:syncError'")
  assert.ok(start >= 0)
  const bodyStart = source.indexOf('=> {', start) + 4
  const end = source.indexOf('\n    })', bodyStart)
  assert.ok(end > bodyStart)
  const listener = new Function('data', source.slice(bodyStart, end))
  const state = {
    accounts: [{ account: { id: 'a' }, syncing: true, error: null }],
    syncProgress: {}, syncErrors: {},
  }
  listener.call(state, { accountId: 'a', folderId: 'inbox', error: 'background auth failed' })
  assert.equal(state.accounts[0].syncing, false)
  const states = state.accounts.map(a => ({ id: a.account.id, syncing: a.syncing, error: a.error }))
  assert.deepEqual(manualSyncOutcome(states, state.syncErrors), { kind: 'error', message: 'background auth failed' })
})
