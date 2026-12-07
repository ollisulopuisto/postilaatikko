// 2026-12-07: "print does nothing". WKWebView on macOS ignores window.print();
// the viewer now asks the app to print natively and falls back to
// window.print() only where that is unsupported.
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'
const read = path => readFile(new URL(path, import.meta.url), 'utf8')

test('the viewer prints through the native PrintHTML binding first', async () => {
  const viewer = await read('../src/lib/components/viewer/ConversationViewer.svelte')
  const body = viewer.slice(viewer.indexOf('function printDocument'), viewer.indexOf('async function handlePrint'))
  assert.match(body, /await PrintHTML\(doc, subject\)/)
  assert.ok(body.indexOf('PrintHTML(') < body.indexOf('win.print()'), 'native first, iframe fallback after')
  const handle = viewer.slice(viewer.indexOf('async function handlePrint'), viewer.indexOf('// Read receipt handling'))
  assert.doesNotMatch(handle, /window\.print\(\)/, 'no bare window.print() path left')
})

test('PrintHTML is bound for the main window', async () => {
  const js = await read('../wailsjs/go/app/App.js')
  const dts = await read('../wailsjs/go/app/App.d.ts')
  assert.match(js, /export function PrintHTML\(arg1, arg2\)/)
  assert.match(dts, /export function PrintHTML\(arg1:string,arg2:string\):Promise<void>;/)
})
