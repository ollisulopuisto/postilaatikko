import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'

// SELKEA-001b (owner approved the mock 2026-12-13): the built-in light and
// dark themes are Selkeä's own values, the accent follows the system accent
// colour where the engine knows it, and mail bubbles sit on the raised
// surface as in the mock.
const builtIn = await readFile(new URL('../src/themes/built-in.css', import.meta.url), 'utf8')
const accent = await readFile(new URL('../src/themes/_system-accent.css', import.meta.url), 'utf8').catch(() => '')
const themes = await readFile(new URL('../src/themes.css', import.meta.url), 'utf8')
const viewer = await readFile(new URL('../src/lib/components/viewer/ConversationViewer.svelte', import.meta.url), 'utf8')

const block = selector => builtIn.match(new RegExp(`${selector.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')}\\s*\\{([^}]*)\\}`))?.[1] ?? ''

test('light and dark set no colours of their own: Selkeä tokens apply', () => {
  for (const sel of ['[data-theme="light"]', '[data-theme="dark"]']) {
    const body = block(sel)
    assert.ok(body, `${sel} block exists`)
    assert.doesNotMatch(body, /--(surface|text|accent|border|danger|focus)[a-z-]*\s*:/, `${sel} still sets colours`)
  }
})

test('the accent follows the system accent colour in light and dark', () => {
  assert.match(themes, /@import '\.\/themes\/_system-accent\.css'/)
  assert.match(accent, /@supports \(color: AccentColor\)/)
  for (const token of ['--accent: AccentColor', '--text-on-accent: AccentColorText', '--focus-ring: AccentColor']) assert.ok(accent.includes(token), token)
  assert.match(accent, /\[data-theme="light"\]/)
  assert.match(accent, /\[data-theme="dark"\]/)
  assert.doesNotMatch(accent, /data-theme="(nord|dracula|adwaita)/, 'other theme families keep their own accent')
})

test('mail bubbles are tinted from the raised surface', () => {
  assert.match(viewer, /--bubble-fill: color-mix\(in srgb, var\(--bubble-accent\) 12%, var\(--surface-raised\)\)/)
  assert.doesNotMatch(viewer, /--bubble-fill: color-mix\([^)]*var\(--background\)\)/)
})
