import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'

// Owner 2026-12-13 (mock approved): message-list cards get room between them
// and inside, and their hover/selected colours come from theme tokens, not
// fixed blues, so they follow Selkeä and the system accent.
const css = (await Promise.all(['app.css', 'sidebar-polish.css'].map(f => readFile(new URL(`../src/${f}`, import.meta.url), 'utf8')))).join('\n')
const row = await readFile(new URL('../src/lib/components/list/ConversationRow.svelte', import.meta.url), 'utf8')
const rules = [...css.matchAll(/([^{}]*\[data-conversation-row\][^{}]*)\{([^}]*)\}/g)].map(m => [m[1].trim(), m[2]])

test('row rules use theme tokens, not literal colours', () => {
  assert.ok(rules.length > 0)
  for (const [selector, body] of rules) {
    assert.doesNotMatch(body, /#[0-9a-f]{3,8}\b|linear-gradient/i, `${selector} uses a literal colour`)
  }
})

test('cards are spaced by one gap token, tighter in compact density', () => {
  assert.match(css, /--list-card-gap:\s*var\(--list-gap\)/)
  assert.match(css, /\[data-density="(compact|micro)"\][^{]*\{[^}]*--list-card-gap:\s*var\(--list-gap-compact\)/)
  assert.doesNotMatch(css, /\[data-conversation-row\][^{]*\{[^}]*margin:\s*(1px 0|0);/)
  assert.match(row, /data-density=\{density\}/)
})

test('rows take Selkeä list padding (10 px, 6 px compact)', () => {
  assert.match(row, /standard: 'pl-9 pr-5 py-\[var\(--list-pad-y\)\] gap-3'/)
  assert.match(row, /compact: 'pl-8 pr-4 py-\[var\(--list-pad-y-compact\)\] gap-3'/)
})
