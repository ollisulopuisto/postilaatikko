// 2026.12.07.2: the viewer toolbar wrapped onto two rows in a normal-width
// pane because "Käsittele myöhemmin" and the Keskustelu/Perinteinen switch
// carried text. The button is an icon with its name on hover; the reading mode
// is in the ⋯ menu since 2026-12-23.
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'
const read = path => readFile(new URL(path, import.meta.url), 'utf8')

test('the read-later toolbar button is an icon with a hover name', async () => {
  const button = await read('../src/lib/components/common/LaterQueueButton.svelte')
  assert.doesNotMatch(button, /variant === 'toolbar'\}<span/)
  assert.match(button, /data-tooltip=\{variant === 'toolbar'/)
})
