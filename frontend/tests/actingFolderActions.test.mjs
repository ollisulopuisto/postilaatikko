import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFile, readdir } from 'node:fs/promises'
import { join } from 'node:path'

// GMAIL-ONEROW-004b: after the collapse a Gmail message is one row with a
// label per folder. Actions name messages by id, so a move or archive must
// say which folder the user acted from, or the wrong label comes off.
// Every move/archive goes through lib/actions/actingFolder.ts.
const raw = /\b(MoveToFolderWithUndo|ArchiveWithUndo|ArchiveAndMarkReadWithUndo)\b/
async function* sources(dir) {
  for (const entry of await readdir(dir, { withFileTypes: true })) {
    const path = join(dir, entry.name)
    if (entry.isDirectory()) yield* sources(path)
    else if (/\.(svelte|ts)$/.test(entry.name)) yield path
  }
}

test('moves and archives go through the acting-folder wrapper', async () => {
  const offenders = []
  for await (const path of sources(new URL('../src', import.meta.url).pathname)) {
    if (path.endsWith('lib/actions/actingFolder.ts')) continue
    const text = await readFile(path, 'utf8')
    if (raw.test(text)) offenders.push(path.split('/src/')[1])
  }
  assert.deepEqual(offenders, [], 'call moveWithUndo / archiveWithUndo / archiveAndMarkReadWithUndo from lib/actions/actingFolder.ts')
})

test('the wrapper passes the acting folder to the backend', async () => {
  const wrapper = await readFile(new URL('../src/lib/actions/actingFolder.ts', import.meta.url), 'utf8')
  for (const name of ['MoveFromFolderWithUndo', 'ArchiveFromFolderWithUndo', 'ArchiveAndMarkReadFromFolderWithUndo']) {
    assert.match(wrapper, new RegExp(`\\b${name}\\(`), name)
  }
  const app = await readFile(new URL('../src/App.svelte', import.meta.url), 'utf8')
  assert.match(app, /actingFolderId\.set\(/, 'App.svelte keeps the acting folder current')
})
