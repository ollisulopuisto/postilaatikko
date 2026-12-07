// Owner 2026-12-07: "of course you should be able to save a virtual folder
// that's only limited to one account". Save was disabled while the search was
// limited to one account; now it opens the dialog with that account's folders
// selected (an account-wide search covers every folder of the account).
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'
import { build } from 'esbuild'

const out = await build({ entryPoints: [new URL('../src/lib/sidebar/folderSearch.ts', import.meta.url).pathname], bundle: true, format: 'esm', write: false, platform: 'neutral' })
const { accountFolderIds } = await import(`data:text/javascript;base64,${Buffer.from(out.outputFiles[0].text).toString('base64')}`)
const read = path => readFile(new URL(`../src/${path}`, import.meta.url), 'utf8')

test('every folder of the chosen account, nested ones too, and nothing else', () => {
  const f = (id, children = []) => ({ folder: { id, name: id, path: id, type: 'folder' }, children })
  const accounts = [
    { account: { id: 'peliteoria' }, folders: [f('inbox'), f('projects', [f('projects/2026')]), f('sent')] },
    { account: { id: 'iki' }, folders: [f('iki-inbox')] },
  ]
  assert.deepEqual(accountFolderIds(accounts, 'peliteoria'), ['inbox', 'projects', 'projects/2026', 'sent'])
  assert.deepEqual(accountFolderIds(accounts, 'missing'), [])
})

test('Save stays on for a one-account search and passes the account', async () => {
  const list = await read('lib/components/list/MessageList.svelte')
  const button = list.slice(list.indexOf('data-native-action="list.saveSearch"'), list.indexOf('</button>', list.indexOf('data-native-action="list.saveSearch"')))
  assert.doesNotMatch(button, /disabled=\{[^}]*searchAccountScope/)
  assert.match(button, /requestSaveSearch\(searchQuery\.trim\(\), null, searchAccountScope/)
})

test('the save dialog preselects the account in every window', async () => {
  const dialog = await read('lib/components/sidebar/VirtualFolderDialog.svelte')
  assert.match(dialog, /accountFolderIds\(accounts, initialAccountId\)/)
  for (const host of ['lib/components/sidebar/Sidebar.svelte', 'MailWindowApp.svelte']) {
    assert.match(await read(host), /initialAccountId=\{/, host)
  }
})
