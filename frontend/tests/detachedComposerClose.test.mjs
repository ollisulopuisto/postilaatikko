import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'
const app = await readFile(new URL('../src/ComposerApp.svelte', import.meta.url), 'utf8')

// A close request is handled by the editor's save-or-discard prompt. While
// the window is still loading (or showed an error) there is no editor, so
// the request used to be ignored and the window could not be closed.
test('closing a detached composer works before the editor is mounted', () => {
  const start = app.indexOf('function requestClose()')
  const body = app.slice(start, app.indexOf('\n  }\n', start))
  assert.match(body, /if \(loading \|\| error \|\| !composeMode\)/)
  assert.match(body, /CloseWindow\(\)/)
})
