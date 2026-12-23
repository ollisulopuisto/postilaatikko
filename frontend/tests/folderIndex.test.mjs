import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'
import ts from 'typescript'

const load = async (path) => {
  const source = await readFile(new URL(path, import.meta.url), 'utf8')
  const { outputText } = ts.transpileModule(source, { compilerOptions: { module: ts.ModuleKind.ESNext, target: ts.ScriptTarget.ES2022 } })
  return import(`data:text/javascript;base64,${Buffer.from(outputText).toString('base64')}`)
}
const { indexFolders } = await load('../src/lib/stores/folderIndex.ts')

test('folder index builds an O(1) map of all folders across accounts and trees', () => {
  const accounts = [
    {
      account: { id: 'acc1', email: 'user1@example.com' },
      folders: [
        {
          folder: { id: 'f-inbox', name: 'Inbox', type: 'inbox' },
          children: [
            {
              folder: { id: 'f-sub', name: 'Subfolder', type: 'user' },
              children: [],
            },
          ],
        },
        {
          folder: { id: 'f-sent', name: 'Sent', type: 'sent' },
          children: [],
        },
      ],
    },
    {
      account: { id: 'acc2', email: 'user2@example.com' },
      folders: [
        {
          folder: { id: 'f-work', name: 'Work', type: 'user' },
          children: [],
        },
      ],
    },
  ]

  accounts.push({ account: { id: 'new' }, folders: null }) // not synced yet
  const index = indexFolders(accounts)

  assert.equal(index['f-inbox']?.name, 'Inbox')
  assert.equal(index['f-sub']?.name, 'Subfolder')
  assert.equal(index['f-sent']?.name, 'Sent')
  assert.equal(index['f-work']?.name, 'Work')
  assert.equal(index['f-nonexistent'], undefined)
})

test('the account store uses this index', async () => {
  const store = await readFile(new URL('../src/lib/stores/accounts.svelte.ts', import.meta.url), 'utf8')
  assert.match(store, /return indexFolders\(this\.accounts\)/)
})
