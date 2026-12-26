// Every function that a window can call has a caller. One without a caller is
// untested in use, and still open to whatever runs in the window.
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readdirSync, readFileSync } from 'node:fs'
import { join } from 'node:path'

const root = new URL('../..', import.meta.url).pathname
const read = path => readFileSync(join(root, path), 'utf8')
const under = (folder, ends) => readdirSync(join(root, folder), { recursive: true })
  .filter(name => ends.some(end => name.endsWith(end)) && !name.includes('node_modules'))
  .map(name => join(folder, name))

const windows = [...under('frontend/src', ['.ts', '.svelte', '.js']), ...under('extensions', ['.ts', '.svelte', '.js'])].map(read).join('\n')
const go = [...under('app', ['.go']), ...under('internal', ['.go']), 'main.go'].filter(name => !name.endsWith('_test.go')).map(read).join('\n')

// Used by the operating system or through an interface, which the search below
// does not see. The composer's own window calls the main one by name.
const elsewhere = ['HandleOpenURL', 'Preflight', 'FindLocalMessageIDsByLocalID']

const used = name => new RegExp(`\\b${name}\\b`).test(windows)
  || new RegExp(`\\b(a|app|application|c\\.app|undoCtx|ctx)\\.${name}\\(|^\\t${name}\\(|callParent\\w*(\\[[^(]*\\])?\\(\\w+, "${name}"`, 'm').test(go)
const bound = window => [...read(`frontend/wailsjs/go/app/${window}.js`).matchAll(/^export function (\w+)\(/gm)].map(match => match[1])

test('every function that the windows can call is called', () => {
  const names = [...bound('App'), ...bound('ComposerApp'), ...bound('ReaderApp')]
  assert.ok(names.length > 400, `only ${names.length} functions found`)
  assert.deepEqual(names.filter(name => !elsewhere.includes(name) && !used(name)), [])
  assert.deepEqual(elsewhere.filter(name => !names.includes(name)), [], 'gone, so not needed on the list')
})

test("the main window answers everything that the composer's window asks for", () => {
  const asked = [...new Set([...go.matchAll(/callParent\w*(?:\[[^(]*\])?\(\w+, "(\w+)"/g)].map(match => match[1]))]
  assert.ok(asked.length > 40, `only ${asked.length} calls found`)
  const offered = new Set([...read('app/detached_reader.go').matchAll(/^\s*"(\w+)":\s+a\./gm)].map(match => match[1]))
  assert.deepEqual(asked.filter(name => !offered.has(name)), [])
})
