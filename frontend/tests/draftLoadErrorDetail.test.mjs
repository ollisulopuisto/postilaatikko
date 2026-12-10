import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'
const app = await readFile(new URL('../src/App.svelte', import.meta.url), 'utf8')

test('a failed draft load names the reason in the toast, not only "failed"', () => {
  const start = app.indexOf('async function handleEditDraft')
  const body = app.slice(start, app.indexOf('\n  }\n', start))
  assert.match(body, /failedToLoadDraft'\)\s*\+/)
})
