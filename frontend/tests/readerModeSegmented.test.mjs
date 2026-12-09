import test from 'node:test'
import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'

// The reading-mode control shows both modes at once, the current one pressed,
// so the toolbar says which mode is on instead of one icon that could mean
// either the mode or its target.
test('reading mode is a two-state toggle with both modes visible', async () => {
  const toggle = await readFile(new URL('../src/lib/components/viewer/ReaderModeToggle.svelte', import.meta.url), 'utf8')
  assert.match(toggle, /role="group"/)
  assert.match(toggle, /aria-pressed=\{mode === 'conversation'\}/)
  assert.match(toggle, /aria-pressed=\{mode === 'traditional'\}/)
  assert.match(toggle, /onclick=\{\(\) => onChange\('conversation'\)\}/)
  assert.match(toggle, /onclick=\{\(\) => onChange\('traditional'\)\}/)
  // The traditional icon must not be the envelope used by mark read/unread.
  assert.doesNotMatch(toggle, /mdi:email-outline/)
})

// The pressed half must read as "on" without the toolbar's 36px rounded
// squares turning it into a blob: a compact segmented control (track, raised
// thumb, accent-coloured icon) whose buttons override the toolbar sizing.
test('the reading-mode toggle is a compact segmented control', async () => {
  const toggle = await readFile(new URL('../src/lib/components/viewer/ReaderModeToggle.svelte', import.meta.url), 'utf8')
  assert.match(toggle, /:global\(\.spark-viewer-toolbar\) \.reader-mode-toggle \.reader-mode-option\s*\{[^}]*height:\s*1\.75rem/)
  assert.match(toggle, /\.reader-mode-active[^{]*\{[^}]*color:\s*hsl\(var\(--primary\)\)/)
  assert.doesNotMatch(toggle, /background:\s*hsl\(var\(--primary\)\)/)
  assert.match(toggle, /mode === 'conversation' \? 'mdi:chat' : 'mdi:chat-outline'/)
})
