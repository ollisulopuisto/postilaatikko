// Owner, 2026-12-07, after a before/after comparison: toolbar buttons that
// lift, grow and cast a shadow on hover are restless. Since 2026-12-23 they
// are soft (Selkeä): a fill at rest, and hover adds only an outline.
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'

test('reader toolbar buttons are a fill without an outline, and hover only adds one', async () => {
  const source = await readFile(new URL('../src/lib/components/viewer/ReaderToolbar.svelte', import.meta.url), 'utf8')
  const rule = selector => { const start = source.indexOf(`:global(${selector}) {`); assert.ok(start > 0, selector); return source.slice(source.indexOf('{', start) + 1, source.indexOf('}', start)) }
  assert.match(rule('.viewer-toolbar-action'), /border: 1px solid transparent;/)
  assert.match(rule('.viewer-toolbar-action'), /background: var\(--surface-active\);/)
  assert.equal(rule('.viewer-toolbar-action:hover:not(:disabled)').trim(), 'border-color: var(--text-secondary);')
  assert.match(source, /\.spark-viewer-toolbar \{[^}]*background: var\(--surface-raised\);/)
})
