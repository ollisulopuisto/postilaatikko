// What the main window reads before the list is what everybody waits for on
// every start. The composer, the settings and the calendar were 60 % of it.
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'
import ts from 'typescript'
import { START_LIMITS, lateFiles, startSizes, writeLateFiles } from '../scripts/late-files.mjs'

const chunk = (code, imports = [], more = {}) => ({ type: 'chunk', code, imports, modules: {}, viteMetadata: { importedCss: new Set() }, ...more })
const bundle = () => ({
  'main.js': chunk('m'.repeat(100) + 'part("late-files:editor/Editor.svelte")', ['shared.js'], { isEntry: true, name: 'main' }),
  'shared.js': chunk('s'.repeat(50)),
  'editor.js': chunk('e'.repeat(1000), ['shared.js', 'words.js'], { modules: { '/src/editor/Editor.svelte': {} }, viteMetadata: { importedCss: new Set(['editor.css']) } }),
  'words.js': chunk('w'.repeat(500)),
  'editor.css': { type: 'asset', source: '' },
})

test('a window\'s first load is its own file and all it imports, not what comes later', () => {
  assert.deepEqual(startSizes(bundle()), { main: Buffer.byteLength(bundle()['main.js'].code) + 50 })
})

test('each part learns its files, without those the window has already', () => {
  const files = bundle()
  writeLateFiles(files, '/')
  assert.match(files['main.js'].code, /part\(\["\/editor\.js","\/editor\.css","\/words\.js"\]\)$/)
})

test('the build stops when a part is imported at once again', () => {
  const files = bundle()
  files['main.js'].imports.push('editor.js')
  assert.throws(() => writeLateFiles(files), /editor\/Editor\.svelte is not in files of its own/)
})

test('the build stops when the first load grows past its limit', () => {
  const build = (limit) => {
    const plugin = lateFiles({ main: limit })
    plugin.generateBundle.handler.call({ error: message => { throw new Error(message) } }, {}, bundle())
  }
  build(1000)
  assert.throws(() => build(100), /The main window needs \d+ bytes of script before it shows anything; the limit is 100/)
})

test('the build uses it, and the limits stay well under what the start once was', async () => {
  assert.match(await readFile(new URL('../vite.config.ts', import.meta.url), 'utf8'), /plugins: \[[^\]]*lateFiles\(\)/)
  assert.ok(START_LIMITS.main < 3_200_000 / 2)
})

async function latePart() {
  const source = await readFile(new URL('../src/lib/late/latePart.svelte.ts', import.meta.url), 'utf8')
  const { outputText } = ts.transpileModule(source.replace('$state.raw<C>()', 'undefined as C | undefined'), { compilerOptions: { module: ts.ModuleKind.ESNext, target: ts.ScriptTarget.ES2022 } })
  return import(`data:text/javascript;base64,${Buffer.from(outputText).toString('base64')}`)
}

test('a part loads once, however many ask', async () => {
  const { latePart: part } = await latePart()
  let loads = 0
  const editor = part(async () => { loads++; return { default: 'Editor' } }, 'late-files:x', [])
  assert.equal(editor.current, undefined)
  assert.deepEqual(await Promise.all([editor.bring(), editor.bring()]), ['Editor', 'Editor'])
  await editor.bring()
  assert.equal(loads, 1)
  assert.equal(editor.current, 'Editor')
})

test('a failed load is tried again, and a part that never came is tried by the next one', async () => {
  const { latePart: part, bringLater } = await latePart()
  let loads = 0, works = 3
  const editor = part(async () => { if (++loads < works) throw new Error('lost'); return { default: 'Editor' } }, 'late-files:x', [1, 1])
  assert.equal(await editor.bring(), 'Editor')
  assert.equal(loads, 3)

  loads = 0; works = 4
  const pane = part(async () => { if (++loads < works) throw new Error('lost'); return { default: 'Pane' } }, 'late-files:y', [1, 1])
  const warn = console.warn; console.warn = () => {}
  const after = part(async () => ({ default: 'After' }), 'late-files:z', [])
  try { await bringLater([pane, after], 0) } finally { console.warn = warn }
  assert.equal(pane.current, undefined)
  assert.equal(after.current, 'After', 'one failure does not stop the others')
  assert.equal(await pane.bring(), 'Pane')
})

// WebKit never asks again for a module that failed once, so import() must not
// be the first to find out.
test('the files are read before the import, which a missing file never reaches', async t => {
  const { latePart: part } = await latePart()
  let missing = true, imports = 0
  t.mock.method(globalThis, 'fetch', async () => ({ ok: !missing, status: 404, arrayBuffer: async () => {} }))
  const editor = part(async () => { imports++; return { default: 'Editor' } }, ['/assets/editor.js'], [1])
  await assert.rejects(editor.bring(), /editor\.js: 404/)
  assert.equal(imports, 0)
  missing = false
  assert.equal(await editor.bring(), 'Editor')
})

// A web view may not let scripts read the app's own files. Then only the import
// can tell, and it must be asked: without it the composer would never open.
test('where files cannot be read at all, the part is imported in the end', async t => {
  const { latePart: part } = await latePart()
  let reads = 0, imports = 0
  t.mock.method(globalThis, 'fetch', async () => { reads++; throw new TypeError('Load failed') })
  const editor = part(async () => { imports++; return { default: 'Editor' } }, ['/assets/editor.js'], [1, 1])
  assert.equal(await editor.bring(), 'Editor')
  assert.deepEqual([reads, imports], [3, 1], 'a lost connection gets its chances first')
})
