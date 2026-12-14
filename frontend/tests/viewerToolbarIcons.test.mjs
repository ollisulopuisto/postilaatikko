// Owner 2026-12-14: the reading-pane toolbar mixed filled Material icons with
// outline ones. Every toolbar icon comes from one outline set, Lucide (Selkeä).
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'

const read = path => readFileSync(new URL(`../src/lib/components/${path}`, import.meta.url), 'utf8')
const icons = text => [...text.matchAll(/icon=(?:"([^"]+)"|\{([^}]+)\})/g)].flatMap(m => m[1] ? [m[1]] : [...m[2].matchAll(/'([a-z-]+:[a-z0-9-]+)'/g)].map(n => n[1]))

test('every reading-pane toolbar icon is Lucide', () => {
  const viewer = read('viewer/ConversationViewer.svelte')
  const start = viewer.indexOf('spark-viewer-toolbar')
  const toolbar = viewer.slice(start, viewer.indexOf('spark-viewer-scroll', start))
  const found = [
    ...icons(toolbar),
    ...icons(read('viewer/ReaderModeToggle.svelte')),
    ...icons(read('common/SnoozeButton.svelte')),
    ...icons(read('common/LaterQueueButton.svelte')),
  ]
  assert.ok(found.length >= 15, `found only ${found.length} icons`)
  assert.deepEqual(found.filter(name => !name.startsWith('lucide:')), [])
})
