import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'

const plugin = await readFile(new URL('../src/lib/spellcheck/plugin.ts', import.meta.url), 'utf8')

test('the HTML editor spellchecker skips quoted text, like Punakynä and the Markdown editor', () => {
  const fn = plugin.slice(plugin.indexOf('function collectWords('), plugin.indexOf('\n}\n', plugin.indexOf('function collectWords(')))
  assert.match(fn, /node\.type\.name === 'blockquote'\) return false/)
})

const composerTab = await readFile(new URL('../src/lib/components/settings/ComposerTab.svelte', import.meta.url), 'utf8')
test('a missing Punakynä release is explained, not shown as "404 Not Found"', () => {
  assert.match(composerTab, /no release published yet[\s\S]{0,80}proofreader\.noRelease/)
})
