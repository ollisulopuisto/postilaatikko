import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'
const read = path => readFile(new URL(path, import.meta.url), 'utf8')
const app = await read('../src/App.svelte')
const rail = await read('../src/lib/components/rail/ExtensionRail.svelte')
const controls = await read('../src/lib/components/common/WindowControls.svelte')
const composer = await read('../src/ComposerApp.svelte')

test('main window has no custom title bar row; the composer keeps its own', () => {
  assert.doesNotMatch(app, /<TitleBar|components\/common\/TitleBar/)
  assert.match(composer, /Custom Title Bar for frameless window/)
  assert.match(app, /<WindowControls/)
})

// #448: the window buttons live in a full-width title strip above the
// columns, so the rail stays 48 px instead of widening to fit them.
const strip = app.slice(app.indexOf('<!-- Title strip (#448)'), app.indexOf('<!-- Main Content -->'))

test('traffic lights sit in the title strip only in custom title bar mode, same condition as the old bar', () => {
  assert.match(app, /const customWindowControls = \$derived\(getShowTitleBar\(\) && !getNativeTitleBar\(\) && effectiveTitleBarMode === 'custom'\)/)
  assert.match(strip, /\{#if customWindowControls\}\s*<WindowControls onClose=\{handleClose\} \/>/)
  assert.doesNotMatch(rail, /WindowControls/)
})

test('the rail keeps its 48 px width; the full-width strip leaves the traffic lights room', () => {
  assert.match(rail, /<nav class="flex flex-col items-stretch w-12 pt-2 /)
  assert.match(strip, /class="flex h-10 shrink-0 items-center/)
})

test('traffic lights are in the standard Mac order and opt out of dragging', () => {
  const order = ['aria.closeWindow', 'aria.minimizeWindow', 'aria.maximizeWindow'].map(key => controls.indexOf(key))
  assert.ok(order.every(i => i > -1))
  assert.deepEqual([...order].sort((a, b) => a - b), order)
  assert.match(controls, /--wails-draggable: no-drag/)
  assert.match(strip, /h-10[^\n]*--wails-draggable: drag/)
})

test('history arrows and the new window button live in the title strip', () => {
  assert.match(strip, /<MessageHistoryBar/)
  assert.match(strip, /mailWindow\.newWindow/)
  assert.equal((app.match(/<MessageHistoryBar/g) || []).length, 1)
})

test('double-clicking empty strip space toggles maximise, and the buttons do not drag', () => {
  assert.match(strip, /--wails-draggable: drag" ondblclick=\{\(e\) => \{ if \(e\.target === e\.currentTarget\) void toggleMaximise\(\) \}\}/)
  assert.match(strip, /style="--wails-draggable: no-drag"/)
  assert.match(app, /import \{ toggleMaximise \}/)
})

test('the zoom button and the strip share one maximised state, so the label never goes stale', async () => {
  const state = await read('../src/lib/windowState.svelte.ts')
  assert.match(state, /WindowIsMaximised\(\)/)
  assert.match(controls, /windowState\.maximised \? \$_\('window\.restore'\)/)
  assert.match(controls, /onclick=\{\(\) => void toggleMaximise\(\)\}/)
  assert.doesNotMatch(controls, /\$state\(false\)[^\n]*\n[^\n]*isMaximized|let isMaximized/)
})

test('settleMaximised keeps reading until a delayed native toggle shows the new state', async () => {
  const { default: ts } = await import('typescript')
  const source = await read('../src/lib/windowState.svelte.ts')
  const start = source.indexOf('export async function settleMaximised')
  const end = source.indexOf('export async function toggleMaximise')
  const js = ts.transpileModule(source.slice(start, end), { compilerOptions: { target: ts.ScriptTarget.ES2022, module: ts.ModuleKind.ESNext } }).outputText
  const { settleMaximised } = await import(`data:text/javascript;base64,${Buffer.from(js).toString('base64')}`)
  const noWait = async () => {}
  // The native window reports the old state twice before the zoom finishes.
  const reads = [false, false, true]
  let calls = 0
  assert.equal(await settleMaximised(async () => reads[Math.min(calls++, 2)], false, noWait), true)
  assert.equal(calls, 3)
  // A toggle that never changes the state gives up with the last real value.
  assert.equal(await settleMaximised(async () => false, false, noWait, 3), false)
})
