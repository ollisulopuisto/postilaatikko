import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readdir, readFile } from 'node:fs/promises'
import { join } from 'node:path'

const menuSource = await readFile(
  new URL('../src/lib/components/common/MessageContextMenu.svelte', import.meta.url),
  'utf8',
)
const appSource = await readFile(new URL('../src/App.svelte', import.meta.url), 'utf8')
const messageListSource = await readFile(
  new URL('../src/lib/components/list/MessageList.svelte', import.meta.url),
  'utf8',
)
const rowSource = await readFile(
  new URL('../src/lib/components/list/ConversationRow.svelte', import.meta.url),
  'utf8',
)
const viewerSource = await readFile(
  new URL('../src/lib/components/viewer/ConversationViewer.svelte', import.meta.url),
  'utf8',
)

function extractFunction(source, name) {
  const asyncMarker = `async function ${name}(`
  const functionMarker = `function ${name}(`
  const start = source.includes(asyncMarker)
    ? source.indexOf(asyncMarker)
    : source.indexOf(functionMarker)
  assert.notEqual(start, -1, `${name} was not found`)
  const bodyStart = source.indexOf('{', start)
  let depth = 0
  for (let index = bodyStart; index < source.length; index += 1) {
    if (source[index] === '{') depth += 1
    if (source[index] === '}') {
      depth -= 1
      if (depth === 0) return source.slice(start, index + 1)
    }
  }
  throw new Error(`${name} has no closing brace`)
}

test('MessageContextMenu uses targeted mutation APIs and no global/lookup Undo path', () => {
  for (const api of [
    'archiveWithUndo',
    'TrashWithUndo',
    'moveWithUndo',
    'MoveToInboxWithUndo',
    'MarkAsSpamWithUndo',
    'MarkAsNotSpamWithUndo',
  ]) {
    assert.match(menuSource, new RegExp(`await ${api}\\(`), `${api} is not wired`)
  }
  for (const legacy of ['Archive', 'Trash', 'MoveToFolder', 'MoveToInbox', 'MarkAsSpam', 'MarkAsNotSpam']) {
    assert.doesNotMatch(menuSource, new RegExp(`\\b${legacy}\\(`), `${legacy} remains in a specific UI flow`)
  }
  assert.doesNotMatch(menuSource, /GetUndoOperationForMessages/)
  assert.doesNotMatch(menuSource, /\bUndo\s*\(/)
  assert.match(menuSource, /undoable\([^;]*result\.operationId/s)
})

test('every MessageContextMenu message mutation uses the shared in-flight guard', () => {
  for (const handler of [
    'handleMoveToInbox',
    'handleArchive',
    'handleDelete',
    'handleConfirmPermanentDelete',
    'handleSpam',
    'handleToggleStar',
    'handleToggleRead',
    'handleMoveTo',
    'handleCopyTo',
  ]) {
    assert.match(extractFunction(menuSource, handler), /(runMessageMutation|runRemoval)\(targetIds,/)
  }
  // Removals share one wrapper, which holds the guard.
  assert.match(extractFunction(menuSource, 'runRemoval'), /await runMessageMutation\(ids, mutation\)/)
})

test('App specific Archive/Spam toasts use returned tokens while Ctrl+Z remains global LIFO', () => {
  assert.match(appSource, /const result = await archiveWithUndo\(messageIds\)/)
  assert.match(appSource, /const result = await MarkAsSpamWithUndo\(messageIds\)/)
  assert.match(appSource, /const result = await MarkAsNotSpamWithUndo\(messageIds\)/)
  assert.doesNotMatch(appSource, /GetUndoOperationForMessages/)
  assert.doesNotMatch(appSource, /\bUndo\s*\(/)

  const globalUndo = extractFunction(appSource, 'handleGlobalUndo')
  assert.match(globalUndo, /UndoLatestWithResult\(\)/)
  assert.doesNotMatch(globalUndo, /UndoOperation\(/)
  assert.match(appSource, /'app\.undo': \(\) => void executeCommand\('app\.undo'\)/)
  assert.match(appSource, /registerCommand\('app\.undo'[\s\S]*?handleGlobalUndo\(\)/)
})

test('App-owned message mutations share one guard through the list action executor', () => {
  for (const handler of [
    'handleBulkSpam',
    'handleBulkMarkRead',
    'handleUndoLastFlag',
    'handleBulkMarkUnread',
    'handleBulkToggleStar',
  ]) {
    assert.match(extractFunction(appSource, handler), /runMessageMutation\(messageIds,/)
  }

  assert.match(extractFunction(appSource, 'handleBulkArchive'), /runArchiveMutation\(messageIds,/)
  assert.match(extractFunction(appSource, 'runListAction'), /runActionOnTarget\(/)
  assert.match(messageListSource, /onBulkAction\?: \(actionId: string/)
  assert.match(messageListSource, /onBulkAction\?\.\(actionId\)/)
  assert.doesNotMatch(messageListSource, /function handleBulkArchive\(/)
})

test('remaining explicit row, list, and viewer mutations use the shared guard', () => {
  assert.match(extractFunction(rowSource, 'handleQuickToggleRead'), /runMessageMutation\(ownMessageIds,/)
  assert.match(extractFunction(messageListSource, 'handleConfirmPermanentDelete'), /runMessageMutation\(messageIds,/)
  assert.match(extractFunction(viewerSource, 'handleStar'), /runMessageMutation\(messageIds,/)
  assert.match(extractFunction(viewerSource, 'setReadState'), /runMessageMutation\(messageIds,/)

  const readOnLeave = extractFunction(viewerSource, 'finalizeReadOnLeave')
  assert.doesNotMatch(readOnLeave, /runMessageMutation\(/)
  assert.match(readOnLeave, /take\(\) is single-consumer/)
})

test('undo is written once: nothing else calls the backend for it', async () => {
  const src = new URL('../src/', import.meta.url).pathname
  const files = (await readdir(src, { recursive: true })).filter(file => /\.(svelte|ts)$/.test(file))
  const callers = []
  for (const file of files) if (/\bUndoOperation\(/.test(await readFile(join(src, file), 'utf8'))) callers.push(file)
  assert.deepEqual(callers, ['lib/components/list/undoToast.ts'])
})
