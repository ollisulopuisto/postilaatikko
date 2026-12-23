// UI round 1 quick fixes (#448). Source-level checks, like favoriteButtonA11y.
import test from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'

const read = (path) => readFileSync(new URL(`../src/${path}`, import.meta.url), 'utf8')

test('focus buttons use a focus icon, not the fullscreen icon (#448 item 4)', () => {
  const viewer = read('lib/components/viewer/ConversationViewer.svelte')
  assert.doesNotMatch(viewer, /mdi:fullscreen/)
})

test('the list sync button syncs on click; force resync is on its context menu (#448 item 5)', () => {
  const list = read('lib/components/list/MessageList.svelte')
  assert.doesNotMatch(list, /<DropdownMenu\.Trigger[^>]*\n?[^>]*title=\{\$_\('messageList\.syncFolder'\)\}/)
  const sync = list.slice(list.indexOf('{:else if !isVirtualFolderView && !isSearchMode}'))
  assert.match(sync.slice(0, 2500), /<button[\s\S]*?onclick=\{syncFolder\}/)
  assert.match(sync.slice(0, 2500), /ContextMenu\.Item[\s\S]*?onSelect=\{forceSyncFolder\}/)
})

test('the context-column pin shows its state (#448 item 6)', () => {
  const app = read('App.svelte')
  assert.doesNotMatch(app, /lucide:pin-off/)
  assert.match(app, /icon="lucide:pin"[^>]*contextPaneAutoHide \? '' : 'icon-filled'/)
})

test('the main list header has no second folder-tree toggle (#448 item 8)', () => {
  const app = read('App.svelte')
  assert.doesNotMatch(app, /showFolderToggle=\{true\}/)
})

test('Finnish names All Inboxes (#448)', () => {
  const fi = JSON.parse(readFileSync(new URL('../src/lib/i18n/locales/fi.json', import.meta.url), 'utf8'))
  const values = []
  const walk = (o) => {
    for (const v of Object.values(o)) {
      if (typeof v === 'string') values.push(v)
      else walk(v)
    }
  }
  walk(fi)
  assert.ok(!values.some((v) => /All Inboxes/.test(v)), 'a Finnish string still says "All Inboxes"')
  assert.doesNotMatch(read('App.svelte'), /handleUnifiedSpecialFolderSelect\('inbox', 'All Inboxes'\)/, 'the unified inbox name is hardcoded in English')
})
