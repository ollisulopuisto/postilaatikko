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

// A muted-grey fill on the pressed half was too faint to read as "on" in the
// dark toolbar. The current mode is filled with the primary colour and shows a
// filled icon; the other stays an outline.
test('the current reading mode stands out: primary fill and filled icon', async () => {
  const toggle = await readFile(new URL('../src/lib/components/viewer/ReaderModeToggle.svelte', import.meta.url), 'utf8')
  assert.match(toggle, /\.reader-mode-active[^{]*\{[^}]*background:\s*hsl\(var\(--primary\)\)/)
  assert.match(toggle, /\.reader-mode-active[^{]*\{[^}]*color:\s*hsl\(var\(--primary-foreground\)\)/)
  assert.match(toggle, /mode === 'conversation' \? 'mdi:chat' : 'mdi:chat-outline'/)
})
