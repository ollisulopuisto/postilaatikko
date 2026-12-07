// 2026.12.07.2: the viewer toolbar wrapped onto two rows in a normal-width
// pane because "Käsittele myöhemmin" and the Keskustelu/Perinteinen switch
// carried text. Both are icons now; the name shows on hover.
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'
const read = path => readFile(new URL(path, import.meta.url), 'utf8')

test('the read-later toolbar button is an icon with a hover name', async () => {
  const button = await read('../src/lib/components/common/LaterQueueButton.svelte')
  assert.doesNotMatch(button, /variant === 'toolbar'\}<span/)
  assert.match(button, /data-tooltip=\{variant === 'toolbar'/)
})

test('the reading-mode switch is one icon button with a hover name', async () => {
  const toggle = await read('../src/lib/components/viewer/ReaderModeToggle.svelte')
  assert.doesNotMatch(toggle, /\{#each READER_MODES/)
  assert.match(toggle, /<Icon /)
  assert.match(toggle, /data-tooltip=/)
  assert.match(toggle, /aria-label=/)
})
