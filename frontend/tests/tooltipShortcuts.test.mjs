// Tooltip shortcut audit: action tooltips must show the bound shortcut from
// the keyboard registry (via withShortcut), never a hardcoded combo, so the
// hints cannot drift from the real bindings. Each source assertion below
// guards one audited control.

import { test, after } from 'node:test'
import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'
import { fileURLToPath } from 'node:url'
import path from 'path'
import { createServer } from 'vite'

const frontendDir = fileURLToPath(new URL('..', import.meta.url))

const server = await createServer({
  root: frontendDir,
  configFile: path.join(frontendDir, 'vite.config.ts'),
  logLevel: 'error',
  server: { middlewareMode: true, hmr: false, watch: null },
  appType: 'custom',
  optimizeDeps: { noDiscovery: true, include: [] },
})
after(() => server.close())

const { withShortcut, formatShortcut, ariaKeyshortcuts } = await server.ssrLoadModule('/src/lib/keyboard/format.ts')
const { getShortcut } = await server.ssrLoadModule('/src/lib/keyboard/registry.ts')

const read = (rel) => readFile(path.join(frontendDir, rel), 'utf8')

// Every id the audited tooltips point at must resolve in the registry.
const AUDITED_IDS = [
  'list.filterAll',
  'list.filterUnread',
  'list.filterReadLater',
  'app.syncFolder',
  'composer.undo',
  'composer.redo',
  'composer.send',
  'composer.bold',
  'composer.italic',
  'composer.underline',
  'viewer.loadImages',
  'viewer.alwaysLoadImages',
]

test('every audited tooltip id resolves in the keyboard registry', () => {
  for (const id of AUDITED_IDS) {
    assert.ok(getShortcut(id), `registry has ${id}`)
    assert.ok(formatShortcut(id, true), `${id} formats on mac`)
    assert.ok(formatShortcut(id, false), `${id} formats off mac`)
    assert.ok(ariaKeyshortcuts(id, true), `${id} has an aria-keyshortcuts value`)
  }
})

test('withShortcut appends the registry combo and stays drift-free', () => {
  assert.equal(withShortcut('Myöhemmin', 'list.filterReadLater', true), `Myöhemmin (${formatShortcut('list.filterReadLater', true)})`)
  assert.equal(withShortcut('Myöhemmin', 'list.filterReadLater', false), `Myöhemmin (${formatShortcut('list.filterReadLater', false)})`)
  assert.equal(withShortcut('Lähetä', 'composer.send', true), 'Lähetä (⌘↩)')
  assert.equal(withShortcut('Send', 'composer.send', false), 'Send (Ctrl+Enter)')
})

// #448: the view bar shows the cycle key; each segment and the grouping link show theirs.
test('the view bar and grouping link show their bindings', async () => {
  const list = await read('src/lib/components/list/MessageList.svelte')
  assert.ok(list.includes("withShortcut($_('listHeader.show'), 'list.triageCycle')"), 'view bar shows list.triageCycle')
  assert.ok(list.includes('withShortcut(segment.label, segment.shortcut)'), 'each segment shows its direct key')
  assert.ok(list.includes("withShortcut($_('listHeader.groupingHint'), 'list.groupToggle')"), 'grouping link shows list.groupToggle')
})

test('no separate triage button rows remain (the folder pane no longer reuses them to prune folders)', async () => {
  const app = await read('src/App.svelte')
  assert.ok(!app.includes('triageButtonClick('), 'triage button row removed')
})

test('composer undo/redo/send tooltips come from the keymap', async () => {
  const composer = await read('src/lib/components/composer/Composer.svelte')
  assert.ok(composer.includes("withShortcut($_('composer.undo'), 'composer.undo')"), 'undo')
  assert.ok(composer.includes("withShortcut($_('shortcuts.action.redo'), 'composer.redo')"), 'redo')
  // Every send button tooltip derives from the registry; none hardcodes a combo.
  const sendTitles = composer.split('\n').filter((line) => line.includes('title=') && line.includes('composer.send'))
  assert.ok(sendTitles.length >= 2, 'both send button variants found')
  for (const line of sendTitles) {
    assert.ok(line.includes("withShortcut($_('shortcuts.action.send'), 'composer.send')"), `send title via keymap: ${line.trim()}`)
  }
  assert.ok(!composer.includes('ctrlEnterToSend'), 'no hardcoded Ctrl+Enter hint remains in the composer')
  assert.ok(composer.includes("formatShortcut('composer.send')"), 'the visible send hint is derived from the keymap')
})

test('composer formatting toolbar shows bold/italic/underline bindings', async () => {
  const toolbar = await read('src/lib/components/composer/EditorToolbar.svelte')
  assert.ok(toolbar.includes("withShortcut($_('shortcuts.action.bold'), 'composer.bold')"), 'bold')
  assert.ok(toolbar.includes("withShortcut($_('shortcuts.action.italic'), 'composer.italic')"), 'italic')
  assert.ok(toolbar.includes("withShortcut($_('shortcuts.action.underline'), 'composer.underline')"), 'underline')
  const signature = await read('src/lib/components/settings/account/SignatureEditor.svelte')
  assert.ok(signature.includes("withShortcut($_('shortcuts.action.bold'), 'composer.bold')"), 'signature bold')
  assert.ok(signature.includes("withShortcut($_('shortcuts.action.italic'), 'composer.italic')"), 'signature italic')
  assert.ok(signature.includes("withShortcut($_('shortcuts.action.underline'), 'composer.underline')"), 'signature underline')
})

test('no locale hardcodes a shortcut combo that the keymap owns', async () => {
  const { readdir } = await import('node:fs/promises')
  const locales = await readdir(path.join(frontendDir, 'src/lib/i18n/locales'))
  for (const file of locales.filter((f) => f.endsWith('.json'))) {
    const dict = JSON.parse(await read(`src/lib/i18n/locales/${file}`))
    const flat = []
    const walk = (o, p) => { for (const [k, v] of Object.entries(o)) { if (v && typeof v === 'object') walk(v, `${p}${k}.`); else if (typeof v === 'string') flat.push([`${p}${k}`, v]) } }
    walk(dict, '')
    for (const [key, value] of flat) {
      assert.ok(![/(Ctrl|Strg|Cmd)\+/, /⌘/, /⌃/, /⌥/, /⇧/].some((re) => re.test(value) && /[(（][^)）]*(Ctrl|Strg|Cmd|⌘|⌃|⌥|⇧)[^)）]*[)）]/.test(value)), `${file}: ${key} hardcodes a combo hint: ${value}`)
    }
  }
})

test('selection action bar renders titles through withShortcut', async () => {
  const bar = await read('src/lib/components/kit/ActionBar.svelte')
  assert.ok(bar.includes('withShortcut(action.label, action.shortcut)'), 'action title via withShortcut')
})

test('virtual-folder refresh and remote-image buttons show their bindings', async () => {
  const list = await read('src/lib/components/list/MessageList.svelte')
  assert.ok(list.includes("withShortcut($_('messageList.refreshVirtualFolder'), 'app.syncFolder')"), 'virtual-folder refresh')
  const body = await read('src/lib/components/viewer/EmailBody.svelte')
  assert.ok(body.includes("withShortcut($_('shortcuts.action.loadImages'), 'viewer.loadImages')"), 'load images')
  assert.ok(body.includes("withShortcut($_('viewer.alwaysLoad'), 'viewer.alwaysLoadImages')"), 'always-load images dropdown')
})
