// #392: transient helper failures are retried quietly; raw errors never reach the banner.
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
const { isTransientLoadError, MAX_TRANSIENT_LOAD_RETRIES } = await load('../src/lib/list/loadFailure.ts')

test('helper internal_error, SQLite lock and timeout are transient', () => {
  assert.equal(isTransientLoadError(new Error('failed to list conversations through local mailbox service: api error (internal_error): Failed to load conversations')), true)
  assert.equal(isTransientLoadError(new Error('database is locked (5) (SQLITE_BUSY)')), true)
  assert.equal(isTransientLoadError('GetConversations timed out'), true)
})

test('other failures are not retried', () => {
  assert.equal(isTransientLoadError(new Error('invalid_request: Unsupported conversation filter')), false)
  assert.equal(isTransientLoadError(null), false)
})

test('retries are bounded and the banner text is friendly in en and fi', async () => {
  assert.equal(MAX_TRANSIENT_LOAD_RETRIES, 2)
  const list = await read('../src/lib/components/list/MessageList.svelte')
  assert.match(list, /const loadFailureText = \(_err: unknown\) => \$_\('viewer\.failedToLoadMessagesFriendly'\)/)
  assert.doesNotMatch(list, /failedToLoadMessagesWithReason/)
  for (const l of ['en', 'fi']) {
    const j = JSON.parse(await read(`../src/lib/i18n/locales/${l}.json`))
    assert.ok(j.viewer.failedToLoadMessagesFriendly && !/\{message\}/.test(j.viewer.failedToLoadMessagesFriendly), l)
  }
})
