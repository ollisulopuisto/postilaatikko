import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'
const app = await readFile(new URL('../src/App.svelte', import.meta.url), 'utf8')

// Every way to start a message brings a collapsed draft back first, so it is
// never replaced unseen.
test('each path that opens the composer checks for a collapsed draft', () => {
  const opens = [...app.matchAll(/showComposer = true/g)]
  assert.ok(opens.length >= 5)
  for (const { index } of opens) {
    const start = Math.max(app.lastIndexOf('\n  function ', index), app.lastIndexOf('\n  async function ', index))
    const body = app.slice(start, index)
    assert.match(body, /if \(expandCollapsedComposer\(\)\) return/, body.trim().split('\n')[0])
  }
})
