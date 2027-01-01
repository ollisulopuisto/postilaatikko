import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import vm from 'node:vm'
import ts from 'typescript'

// Run the actual registered callbacks, not a copy of their dispatch logic.
const source = readFileSync(new URL('../src/App.svelte', import.meta.url), 'utf8')
const scriptMatch = source.match(/<script\b[^>]*>([\s\S]*?)<\/script\b[^>]*>/i)
assert.ok(scriptMatch, 'Expected App.svelte to contain a <script> block')
const script = scriptMatch[1]
const ast = ts.createSourceFile('App.ts', script, ts.ScriptTarget.Latest, true)
const callbacks = new Map()
function visit(node) {
  if (ts.isCallExpression(node) && node.expression.getText(ast) === 'registerCommand') {
    const id = node.arguments[0]?.text
    if (id === 'mail.moveTo' || id === 'mail.copyTo') callbacks.set(id, node.arguments[1].getText(ast))
  }
  ts.forEachChild(node, visit)
}
visit(ast)
// The real rule for who acts, the list or the reader.
const rule = ['hasTicked', 'actsInViewer'].map(name => ast.statements.find(node => node.name?.text === name || node.declarationList?.declarations[0].name.text === name).getText(ast)).join('\n')

for (const [id, action] of [['mail.moveTo', 'move'], ['mail.copyTo', 'copy']]) {
  test(`${id} reads current focus at execution and opens the right picker`, () => {
    assert.ok(callbacks.has(id))
    const calls = []
    let pane = 'messageList', ticked = false, inList = true
    const context = {
      getFocusedPane: () => pane,
      selectedThreadId: 'thread-1',
      viewerRef: { toggleFolderPicker: mode => calls.push(['viewer', mode]) },
      messageListRef: {
        hasCheckedMessages: () => ticked,
        hasOpenRow: () => inList,
        toggleMoveToDialog: () => calls.push(['list', 'move']),
        toggleCopyToDialog: () => calls.push(['list', 'copy']),
      },
    }
    const js = ts.transpileModule(`${rule}\n;(${callbacks.get(id)})`, {
      compilerOptions: { target: ts.ScriptTarget.ES2022, module: ts.ModuleKind.ESNext },
    }).outputText
    const run = vm.runInNewContext(js, context)
    run()
    pane = 'viewer'
    run()
    ticked = true
    run()
    ticked = false; pane = 'messageList'; inList = false
    run()
    context.selectedThreadId = null
    run()
    assert.deepEqual(calls, [['list', action], ['viewer', action], ['list', action], ['viewer', action], ['list', action]], 'list, reader, ticked, open mail not in the list, nothing open')
  })
}
