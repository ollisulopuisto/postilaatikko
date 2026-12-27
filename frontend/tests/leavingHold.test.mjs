import { test } from 'node:test'
import assert from 'node:assert/strict'
import ts from 'typescript'
import { readFile } from 'node:fs/promises'

async function load() {
  const source = (await readFile(new URL('../src/lib/stores/leavingHold.svelte.ts', import.meta.url), 'utf8')).replace(/^import .*$/gm, '').replace(/export /g, '')
  const { outputText } = ts.transpileModule(source, { compilerOptions: { module: ts.ModuleKind.ESNext, target: ts.ScriptTarget.ES2022 } })
  const state = Object.assign(x => x, { raw: x => x })
  return new Function('$state', 'flushSync', 'matchesShortcut', 'window', outputText + '\nreturn leavingHold')(state, run => run(), () => false, new EventTarget())
}

test('the reader is held with mail that leaves, until the hold ends', async () => {
  const hold = await load(); let went = 0
  hold.start(['a'], 60000, () => went++)
  assert.equal(hold.holds(['a']), true)
  hold.end(); hold.end()
  assert.equal(hold.holds(['a']), false); assert.equal(went, 1)
})

test('mail that only lost its mark stays open, so its reading time still counts', async () => {
  const hold = await load(); let went = 0
  hold.start(['a'], 60000, () => went++, true)
  assert.equal(hold.holds(['a']), false, 'the reader is not told to stop its timer')
  hold.cancel(['a']); hold.end()
  assert.equal(went, 0, 'a refusal still leaves the highlight where it was')
})
