import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'
import ts from 'typescript'
const source = await readFile(new URL('../src/lib/components/viewer/bodyFetch.ts', import.meta.url), 'utf8').catch(() => '')
const { outputText } = ts.transpileModule(source, { compilerOptions: { module: ts.ModuleKind.ESNext, target: ts.ScriptTarget.ES2022 } })
const mod = await import(`data:text/javascript;base64,${Buffer.from(outputText).toString('base64')}`)
const viewer = await readFile(new URL('../src/lib/components/viewer/ConversationViewer.svelte', import.meta.url), 'utf8')

test('one download per message, shared by every viewer that asks', async () => {
  let calls = 0
  let release
  const fetcher = () => { calls++; return new Promise(resolve => { release = resolve }) }
  const a = mod.fetchBodyOnce('acc', 'm1', fetcher)
  const b = mod.fetchBodyOnce('acc', 'm1', fetcher)
  release({ id: 'm1', bodyFetched: true, bodyText: 'hei' })
  assert.deepEqual(await a, await b)
  assert.equal(calls, 1)
})

test('a body downloaded earlier fills a reloaded conversation that still lacks it', async () => {
  await mod.fetchBodyOnce('acc', 'm2', async () => ({ id: 'm2', accountId: 'acc', bodyFetched: true, bodyText: 'sisältö' }))
  const reloaded = [{ id: 'm2', accountId: 'acc', bodyFetched: false, bodyText: '', bodyHtml: '' }, { id: 'm3', accountId: 'acc', bodyFetched: false }]
  const merged = mod.withFetchedBodies(reloaded)
  assert.equal(merged[0].bodyText, 'sisältö')
  assert.equal(merged[1].bodyFetched, false)
})

test('a failed download can be retried', async () => {
  await assert.rejects(mod.fetchBodyOnce('acc', 'm4', async () => { throw new Error('timeout') }))
  const ok = await mod.fetchBodyOnce('acc', 'm4', async () => ({ id: 'm4', bodyFetched: true, bodyText: 'x' }))
  assert.equal(ok.bodyText, 'x')
})

test('the viewer keeps a finished body even if the conversation reloaded meanwhile', () => {
  const fn = viewer.slice(viewer.indexOf('async function fetchUnfetchedBodies'), viewer.indexOf('function processSMIMEMessages'))
  assert.match(fn, /fetchBodyOnce\(/)
  assert.doesNotMatch(fn, /generation !== viewGeneration\) \{\s*continue/, 'dropping the result left the spinner forever')
  assert.match(viewer, /conversation = withFetchedConversation\(result\)/)
  const refresh = viewer.slice(viewer.indexOf('async function refreshConversation'), viewer.indexOf('async function loadConversation'))
  assert.match(refresh, /fetchUnfetchedBodies\(readerMessages\)/, 'a refresh that brings new messages must fetch their bodies')
})
