// Owner 2026-12-22: the find box searches the open message only; an all-mail
// button there read as a scope switch.
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
const read = path => readFileSync(new URL(`../src/${path}`, import.meta.url), 'utf8')
test('the find box has no all-mail button, and neither window draws its own find bar', () => {
  const box = read('lib/components/viewer/FindBox.svelte')
  assert.match(box, /searchUI\.closeFind/)
  assert.doesNotMatch(box, /openAllMail|searchUI\.allMail/)
  for (const file of ['App.svelte', 'MailWindowApp.svelte']) assert.doesNotMatch(read(file), /searchUI\.find|\{#if [^}]*messageFind\.open/)
})
