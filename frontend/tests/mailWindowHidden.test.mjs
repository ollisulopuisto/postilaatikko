// "Uusi posti-ikkuna" never got past a blank window ("Opening mail… settings"),
// so the owner shelved it (2026-12-07). The code stays, commented out; nothing
// in the UI, the native menu or the command table may open a mail window.
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'

const read = path => readFile(new URL(`../${path}`, import.meta.url), 'utf8')
// Drop // line comments, /* */ and <!-- --> blocks so only live code is checked.
function cut(source, open, close) {
  let out = ''
  let at = 0
  for (let start = source.indexOf(open, at); start !== -1; start = source.indexOf(open, at)) {
    out += source.slice(at, start)
    const end = source.indexOf(close, start + open.length)
    at = end === -1 ? source.length : end + close.length
  }
  return out + source.slice(at)
}
const live = source => cut(cut(source, '<!' + '--', '--' + '>'), '/*', '*/').split('\n').filter(line => !line.trim().startsWith('//')).join('\n')

test('the main window offers no way to open a mail window', async () => {
  const app = live(await read('src/App.svelte'))
  assert.doesNotMatch(app, /OpenMailWindow\(/)
  assert.doesNotMatch(app, /'window\.new'/)
})

test('a mail tab offers no way to open a mail window', async () => {
  const tab = live(await read('src/MailWindowApp.svelte'))
  assert.doesNotMatch(tab, /onclick=\{newWindow\}/)
  assert.doesNotMatch(tab, /'window\.new'/)
})

test('the native menu has no New Mail Window item', async () => {
  const catalog = await read('../internal/nativemenu/catalog.json')
  assert.doesNotMatch(catalog, /"window\.new"/)
})
