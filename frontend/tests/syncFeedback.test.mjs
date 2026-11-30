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
  assert.deepEqual(manualSyncOutcome([{ syncing: false, error: null }, { syncing: true, error: null }]), { kind: 'pending' })
})

test('pending wins over an error on another account until everything settles', () => {
  assert.deepEqual(manualSyncOutcome([{ syncing: true, error: null }, { syncing: false, error: 'boom' }]), { kind: 'pending' })
})

test('success once every account stopped syncing with no error', () => {
  assert.deepEqual(manualSyncOutcome([{ syncing: false, error: null }, { syncing: false, error: null }]), { kind: 'success' })
  assert.deepEqual(manualSyncOutcome([]), { kind: 'success' })
})

test('error reports the failing account message, not success', () => {
  assert.deepEqual(manualSyncOutcome([{ syncing: false, error: null }, { syncing: false, error: 'auth failed' }]), { kind: 'error', message: 'auth failed' })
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
