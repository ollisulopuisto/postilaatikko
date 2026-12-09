import test from 'node:test'
import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'

// A designed HTML mail in a bubble is drawn on a white card; with zero body
// padding its text ran into the card's edges.
test('designed HTML in a bubble gets inner padding on its white card', async () => {
  const src = await readFile(new URL('../src/lib/components/viewer/EmailBody.svelte', import.meta.url), 'utf8')
  const start = src.indexOf('Render on a white canvas like Gmail')
  assert.ok(start > 0)
  const block = src.slice(start, src.indexOf('` : \'\'}', start))
  assert.match(block, /body \{[^}]*padding:\s*12px 16px/)
})
