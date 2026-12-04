// #448: All folders scope presets (own Gmail / work Gmail / all / without notifications).
import { test } from 'node:test'
import assert from 'node:assert/strict'
import ts from 'typescript'
import { readFile } from 'node:fs/promises'

async function load(relative) {
  const source = await readFile(new URL(relative, import.meta.url), 'utf8')
  const { outputText } = ts.transpileModule(source, { compilerOptions: { module: ts.ModuleKind.ESNext, target: ts.ScriptTarget.ES2022 } })
  return import(`data:text/javascript;base64,${Buffer.from(outputText).toString('base64')}`)
}
const read = path => readFile(new URL(path, import.meta.url), 'utf8')
const { triageScopeId, effectiveTriageScopeId, parseTriageScopeId, isTriageScopeId, loadTriageScope, saveTriageScope } = await load('../src/lib/list/triageScope.ts')

test('scope ids match the helper grammar triage[@account][:quiet]', () => {
  assert.equal(triageScopeId({ accountId: '', quiet: false }), 'triage')
  assert.equal(triageScopeId({ accountId: '', quiet: true }), 'triage:quiet')
  assert.equal(triageScopeId({ accountId: 'work', quiet: false }), 'triage@work')
  assert.equal(triageScopeId({ accountId: 'work', quiet: true }), 'triage@work:quiet')
  for (const scope of [{ accountId: '', quiet: false }, { accountId: 'a-1', quiet: true }]) {
    assert.deepEqual(parseTriageScopeId(triageScopeId(scope)), scope)
  }
})

test('a saved account that is gone falls back to all accounts once accounts are known', () => {
  assert.equal(effectiveTriageScopeId({ accountId: 'gone', quiet: true }, ['a']), 'triage:quiet')
  assert.equal(effectiveTriageScopeId({ accountId: 'a', quiet: false }, ['a']), 'triage@a')
  assert.equal(effectiveTriageScopeId({ accountId: 'a', quiet: false }, []), 'triage@a')
})

test('every scoped id still counts as All folders; other folders do not', () => {
  for (const id of ['triage', 'triage:quiet', 'triage@w', 'triage@w:quiet']) assert.equal(isTriageScopeId(id), true, id)
  for (const id of ['inbox', 'triaged', '', undefined, 'readLater']) assert.equal(isTriageScopeId(id), false, String(id))
})

test('the scope persists and ignores an account that no longer exists', () => {
  const store = new Map()
  const storage = { getItem: k => store.get(k) ?? null, setItem: (k, v) => store.set(k, v) }
  assert.deepEqual(loadTriageScope(['a'], storage), { accountId: '', quiet: false })
  saveTriageScope({ accountId: 'a', quiet: true }, storage)
  assert.deepEqual(loadTriageScope(['a', 'b'], storage), { accountId: 'a', quiet: true })
  assert.deepEqual(loadTriageScope(['b'], storage), { accountId: '', quiet: true })
  // At startup the accounts are not loaded yet: keep the saved account.
  assert.deepEqual(loadTriageScope([], storage), { accountId: 'a', quiet: true })
  store.set('postilaatikko:triage-scope', '{not json')
  assert.deepEqual(loadTriageScope(['a'], storage), { accountId: '', quiet: false })
})

test('App sends the scoped id and list code treats it as All folders', async () => {
  const app = await read('../src/App.svelte')
  const list = await read('../src/lib/components/list/MessageList.svelte')
  assert.match(app, /folderId=\{listFolderId\}/)
  assert.match(app, /effectiveTriageScopeId\(triageScope,/)
  assert.doesNotMatch(list, /folderId === 'triage'/)
  assert.match(list, /isTriageScopeId\(folderId\)/)
})
