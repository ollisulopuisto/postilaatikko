import { test } from 'node:test'
import assert from 'node:assert/strict'
import ts from 'typescript'
import { readFile } from 'node:fs/promises'

async function loadThreadScope() {
  const source = await readFile(new URL('../src/lib/components/viewer/threadScope.ts', import.meta.url), 'utf8')
  const { outputText } = ts.transpileModule(source, {
    compilerOptions: { module: ts.ModuleKind.ESNext, target: ts.ScriptTarget.ES2022 },
  })
  return import(`data:text/javascript;base64,${Buffer.from(outputText).toString('base64')}`)
}

const { preserveThreadMessageScope } = await loadThreadScope()

test('body refresh keeps the original thread-scope marker', () => {
  const original = { id: 'context', matched: false, bodyFetched: false }
  const fetched = { id: 'context', bodyFetched: true, bodyText: 'body' }
  assert.deepEqual(preserveThreadMessageScope(original, fetched), {
    id: 'context',
    matched: false,
    bodyFetched: true,
    bodyText: 'body',
  })
})

test('local messages without a service scope marker stay unmarked', () => {
  const original = { id: 'local' }
  assert.deepEqual(preserveThreadMessageScope(original, { id: 'local', bodyFetched: true }), {
    id: 'local',
    matched: undefined,
    bodyFetched: true,
  })
})

test('a body fetched from another copy keeps the displayed message identity', () => {
  // The helper can serve a body from another copy of the message (its
  // cached body source). Swapping in that copy's id or folder left the
  // displayed entry on its loading spinner until the thread was reopened.
  const original = { id: 'inbox-copy', folderId: 'inbox', threadId: 't1', accountId: 'a', matched: true, bodyFetched: false }
  const fetched = { id: 'allmail-copy', folderId: 'all', threadId: 't1', accountId: 'a', bodyFetched: true, bodyHtml: '<p>x</p>' }
  const merged = preserveThreadMessageScope(original, fetched)
  assert.equal(merged.id, 'inbox-copy')
  assert.equal(merged.folderId, 'inbox')
  assert.equal(merged.bodyFetched, true)
  assert.equal(merged.bodyHtml, '<p>x</p>')
  assert.equal(merged.matched, true)
})
