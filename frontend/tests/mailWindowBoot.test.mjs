// A new mail window that waits forever on one startup call stayed blank with
// "Opening mail…" and no clue (#448 follow-up). Each step now has a deadline and
// names itself in the status line and in the error.
import { test } from 'node:test'
import assert from 'node:assert/strict'
import ts from 'typescript'
import { readFile } from 'node:fs/promises'
const read = path => readFile(new URL(path, import.meta.url), 'utf8')
const { outputText } = ts.transpileModule(await read('../src/lib/windows/bootSteps.ts'), { compilerOptions: { module: ts.ModuleKind.ESNext, target: ts.ScriptTarget.ES2022 } })
const { bootStep } = await import(`data:text/javascript;base64,${Buffer.from(outputText).toString('base64')}`)

test('a step that never answers fails with its own name', async () => {
  const shown = []
  await assert.rejects(bootStep('settings', () => new Promise(() => {}), { timeoutMs: 30, onStep: name => shown.push(name) }), /settings timed out/)
  assert.deepEqual(shown, ['settings'])
})

test('a step that fails keeps its name in the error', async () => {
  await assert.rejects(bootStep('config', async () => { throw new Error('reader connection timed out') }, { timeoutMs: 1000 }), /config: reader connection timed out/)
})

test('a step that answers passes its value through', async () => {
  assert.equal(await bootStep('theme', async () => 42, { timeoutMs: 1000 }), 42)
})

test('every awaited startup step in the mail window is named', async () => {
  const boot = await read('../src/mailWindow.ts')
  for (const name of ['config', 'translations', 'settings', 'ui state', 'theme']) {
    assert.ok(boot.includes(`bootStep('${name}'`), `step ${name} is wrapped`)
  }
})

// 2026.12.07.1: a window still went blank with "settings timed out after
// 15 s". Preferences have defaults, so a slow settings or UI-state read must
// open the window with those instead of stopping it.
test('a step with a fallback opens with the fallback when it times out', async () => {
  const warned = []
  const value = await bootStep('settings', () => new Promise(() => {}), { timeoutMs: 30, fallback: () => 'system', onFallback: error => warned.push(error.message) })
  assert.equal(value, 'system')
  assert.match(warned[0], /settings timed out/)
})

test('settings and ui state fall back in the mail window; config does not', async () => {
  const boot = await read('../src/mailWindow.ts')
  assert.match(boot, /bootStep\('settings',[^\n]*fallback/)
  assert.match(boot, /bootStep\('ui state',[^\n]*fallback/)
  assert.doesNotMatch(boot, /bootStep\('config',[^\n]*fallback/)
})
