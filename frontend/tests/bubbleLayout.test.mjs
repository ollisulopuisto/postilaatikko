import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'
import ts from 'typescript'
const source = await readFile(new URL('../src/lib/components/viewer/bubbleLayout.ts', import.meta.url), 'utf8')
const { outputText } = ts.transpileModule(source, { compilerOptions: { module: ts.ModuleKind.ESNext, target: ts.ScriptTarget.ES2022 } })
const { bubbleLayout } = await import(`data:text/javascript;base64,${Buffer.from(outputText).toString('base64')}`)
const message = (id, fromEmail) => ({ id, fromEmail })
test('all own identities use the right side; peers use left; consecutive sender is labelled once', () => {
  const result = bubbleLayout([message('a', 'peer@example.com'), message('b', 'PEER@example.com'), message('c', 'alias@example.com'), message('d', 'me@example.com')], email => ['me@example.com', 'alias@example.com'].includes(email))
  assert.equal(result.get('a').side, 'left')
  assert.equal(result.get('b').showSender, false)
  assert.equal(result.get('c').side, 'right')
  assert.equal(result.get('d').side, 'right')
})
test('two other participants keep stable sides; group threads retain sender labels', () => {
  const result = bubbleLayout([message('a', 'one@example.com'), message('b', 'two@example.com'), message('c', 'one@example.com')], () => false)
  assert.equal(result.get('b').side, 'left')
  assert.equal(result.get('c').side, 'right')
  assert.equal(result.get('c').showSender, true)
  const group = bubbleLayout([message('a', 'one'), message('b', 'two'), message('c', 'three')], () => false)
  assert.equal(group.get('a').side, 'right')
  assert.equal(group.get('b').side, 'left')
  assert.equal(group.get('c').side, 'left')
})

test('unknown historic identity still gets two sides with a peer using two addresses', () => {
  const rows=[message('a','historic@example.com'),message('b','peer@old.example'),message('c','historic@example.com'),message('d','peer@new.example')]
  const result=bubbleLayout(rows,()=>false)
  assert.equal(result.get('a').side,'right')
  assert.equal(result.get('b').side,'left')
  assert.equal(result.get('c').side,'right')
  assert.equal(result.get('d').side,'left')
})

test('display-address and bare-address forms of the same identity share a side',()=>{
  const result=bubbleLayout([message('a','Example Sender <ME@EXAMPLE.COM>'),message('b','peer@example.com')],email=>email==='me@example.com')
  assert.equal(result.get('a').side,'right')
  assert.equal(result.get('b').side,'left')
})

test('message bubble records provide sender side required for avatar alignment next to tail', () => {
  const result = bubbleLayout([
    message('incoming-1', 'alice@example.com'),
    message('outgoing-1', 'me@example.com'),
  ], email => email === 'me@example.com')

  // Incoming message bubbles sit on the left; avatar aligns beside left-pointing tail
  assert.equal(result.get('incoming-1').side, 'left')
  // Outgoing message bubbles sit on the right; avatar aligns beside right-pointing tail
  assert.equal(result.get('outgoing-1').side, 'right')
})


test('conversation avatars use local fallback and disappear with expanded details', async () => {
  const { readFile } = await import('node:fs/promises')
  const source = await readFile(new URL('../src/lib/components/viewer/ConversationViewer.svelte', import.meta.url), 'utf8')
  assert.doesNotMatch(source, /getFaviconUrl|google\.com\/s2/)
  assert.match(source, /getShowViewerCircles\(\) && !expandedHeaders.has\(msg.id\)/)
})

test('a thread between two of my own accounts alternates: only the reading account is me', async () => {
  const { readerSelf } = await import(`data:text/javascript;base64,${Buffer.from(outputText).toString('base64')}`)
  const allMine = email => ['olli@gmail.example', 'olli@peliteoria.example'].includes(email)
  const isSelf = readerSelf(['Olli@Peliteoria.example'], allMine)
  const result = bubbleLayout([message('a', 'Olli <olli@gmail.example>'), message('b', 'olli@peliteoria.example')], isSelf)
  assert.equal(result.get('a').side, 'left')
  assert.equal(result.get('b').side, 'right')
  assert.equal(readerSelf([], allMine)('olli@gmail.example'), true, 'unknown reading account falls back to all of my addresses')
})

test('the viewer decides sides from the reading account\'s own addresses', async () => {
  const viewer = await readFile(new URL('../src/lib/components/viewer/ConversationViewer.svelte', import.meta.url), 'utf8')
  assert.match(viewer, /bubbleLayout\(readerMessages, readerSelf\(readingAccountEmails/)
})

test('my mail sent from an address outside the reading account still sits on the right', async () => {
  const { readerSelf } = await import(`data:text/javascript;base64,${Buffer.from(outputText).toString('base64')}`)
  const allMine = email => ['olli@gmail.example', 'olli@iki.example'].includes(email)
  const rows = [message('a', 'peer@example.com'), message('b', 'Olli <olli@iki.example>'), message('c', 'peer@example.com')]
  // Read in the Gmail account, but I wrote from my iki address: no message is
  // from the reading account, so any of my addresses counts as me.
  const isSelf = readerSelf(['olli@gmail.example'], allMine, rows.map(row => row.fromEmail))
  const result = bubbleLayout(rows, isSelf)
  assert.equal(result.get('a').side, 'left')
  assert.equal(result.get('b').side, 'right')
  assert.equal(result.get('c').side, 'left')
})
