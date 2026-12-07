// Owner, 2026-12-07, after a before/after comparison: toolbar buttons that
// lift, grow and cast a shadow on hover are restless; a plain hover fill is
// "more peaceful and better".
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'
const read = path => readFile(new URL(path, import.meta.url), 'utf8')

test('viewer toolbar buttons only change colour on hover', async () => {
  for (const file of ['viewer/ConversationViewer.svelte', 'viewer/ReaderModeToggle.svelte']) {
    const source = await read(`../src/lib/components/${file}`)
    const toolbarButtons = source.match(/class="viewer-toolbar-action[^"]*"/g) || []
    assert.ok(toolbarButtons.length > 0, file)
    for (const cls of toolbarButtons) {
      assert.doesNotMatch(cls, /scale-|translate-y|shadow|transition-all/, `${file}: ${cls}`)
      assert.match(cls, /hover:bg-muted/, `${file}: ${cls}`)
    }
  }
})
