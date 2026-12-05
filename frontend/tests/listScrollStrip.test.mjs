import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'

const css = await readFile(new URL('../src/sidebar-video-fixes.css', import.meta.url), 'utf8')

test('a short message list shows no scrollbar track', () => {
  const rule = css.slice(css.indexOf('.message-list-scroll {'), css.indexOf('}', css.indexOf('.message-list-scroll {')))
  // overflow-y: scroll keeps a disabled native scrollbar when nothing overflows
  // (empty All Mail search); WebKit paints its track as a white strip.
  assert.doesNotMatch(rule, /overflow-y:\s*scroll/)
  assert.match(rule, /overflow-y:\s*auto/)
  assert.match(rule, /scrollbar-gutter:\s*stable/, 'the gutter stays reserved so rows do not shift')
})
