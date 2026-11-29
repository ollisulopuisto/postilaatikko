import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'
import ts from 'typescript'

const source = await readFile(new URL('../src/lib/contextPaneVisibility.ts', import.meta.url), 'utf8')
const js = ts.transpileModule(source, { compilerOptions: { module: ts.ModuleKind.ESNext, target: ts.ScriptTarget.ES2022 } }).outputText
const { contextPaneVisible } = await import(`data:text/javascript;base64,${Buffer.from(js).toString('base64')}`)

test('auto-hide off or revealed always shows the column', () => {
  assert.equal(contextPaneVisible({ autoHide: false, revealed: false, narrow: false }), true)
  assert.equal(contextPaneVisible({ autoHide: true, revealed: true, narrow: true }), true)
})

test('auto-hide never hides the column in a wide window (no blank view after launch)', () => {
  assert.equal(contextPaneVisible({ autoHide: true, revealed: false, narrow: false }), true)
})

test('auto-hide still hides the column in a narrow window until revealed', () => {
  assert.equal(contextPaneVisible({ autoHide: true, revealed: false, narrow: true }), false)
})

test('App.svelte uses the helper instead of its own copy of the rule', async () => {
  const app = await readFile(new URL('../src/App.svelte', import.meta.url), 'utf8')
  assert.match(app, /computeContextPaneVisible\(/)
})
