// Owner 2026-12-22: the find-in-message bar searches the message only; the
// all-mail button there read as a scope switch and is gone from both windows.
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
for (const file of ['App.svelte', 'MailWindowApp.svelte']) {
  test(`${file}: the find bar has a field and Close, no all-mail button`, () => {
    const source = readFileSync(new URL(`../src/${file}`, import.meta.url), 'utf8')
    const start = source.search(/\{#if (active && )?messageFind\.open\}/)
    assert.ok(start > 0, 'find bar present')
    const bar = source.slice(start, source.indexOf('{/if}', start))
    assert.match(bar, /reader-find/)
    assert.match(bar, /searchUI\.closeFind/)
    assert.doesNotMatch(bar, /openAllMail|searchUI\.allMail/)
  })
}
