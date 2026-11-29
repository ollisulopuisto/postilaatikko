// The registry and the handlers must match (owner, 2026-11-29, after Kuulas
// beeped on a key bound to a command nobody had registered). Two directions:
//   - every palette command (CORE_COMMANDS) has a handler registered with
//     registerCommand, and every registered handler is a palette command;
//   - every shortcut that dispatches through the registry (dispatch: true) has
//     a KEY_HANDLERS entry, or its binding is handled inline and listed here.
// Menu coverage and native-menu shortcut labels have their own tests
// (commandMenuCoverage.test.mjs, shortcutRegistry.test.mjs).
import { test, after } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import path from 'node:path'
import { createServer } from 'vite'
import ts from 'typescript'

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

const { CORE_COMMANDS, CORE_SHORTCUTS, getCommand } = await server.ssrLoadModule('/src/lib/keyboard/registry.ts')

// App.svelte, parsed: the registerCommand ids and the KEY_HANDLERS keys.
const source = readFileSync(path.join(frontendDir, 'src/App.svelte'), 'utf8')
const script = source.match(/<script\b[^>]*>([\s\S]*?)<\/script\b[^>]*>/i)[1]
const ast = ts.createSourceFile('App.ts', script, ts.ScriptTarget.Latest, true)
const registered = new Set()
const keyHandlers = new Set()
function visit(node) {
  if (ts.isCallExpression(node) && node.expression.getText(ast) === 'registerCommand') {
    const id = node.arguments[0]
    if (id && ts.isStringLiteral(id)) registered.add(id.text)
  }
  if (ts.isVariableDeclaration(node) && node.name.getText(ast) === 'KEY_HANDLERS' && node.initializer && ts.isObjectLiteralExpression(node.initializer)) {
    for (const prop of node.initializer.properties) {
      if (ts.isPropertyAssignment(prop) || ts.isMethodDeclaration(prop) || ts.isShorthandPropertyAssignment(prop)) {
        const name = prop.name
        if (ts.isStringLiteral(name) || ts.isIdentifier(name)) keyHandlers.add(name.text)
      }
    }
  }
  ts.forEachChild(node, visit)
}
visit(ast)
assert.ok(registered.size > 0, 'no registerCommand calls found: the parser drifted')
assert.ok(keyHandlers.size > 0, 'KEY_HANDLERS not found: the parser drifted')

// dispatch: true shortcuts whose key is handled inline instead of through
// KEY_HANDLERS. Adding to this list is a visible decision; empty it as the
// handlers move into KEY_HANDLERS.
const INLINE_HANDLED = ['app.find']

test('every palette command has a registered handler', () => {
  const missing = CORE_COMMANDS.map(c => c.id).filter(id => !registered.has(id))
  assert.deepEqual(missing, [])
})

test('every registered handler is a known command', () => {
  const unknown = [...registered].filter(id => !getCommand(id))
  assert.deepEqual(unknown, [])
})

test('every dispatched shortcut resolves to a handler', () => {
  const missing = CORE_SHORTCUTS.filter(def => def.dispatch && !keyHandlers.has(def.id)).map(def => def.id)
  assert.deepEqual(missing.sort(), [...INLINE_HANDLED].sort())
})

test('the inline-handled list is exact', () => {
  for (const id of INLINE_HANDLED) {
    const def = CORE_SHORTCUTS.find(d => d.id === id)
    assert.ok(def?.dispatch, `${id}: not a dispatched shortcut`)
    assert.ok(def.inline, `${id}: not handled inline either, so its key is dead`)
    assert.ok(!keyHandlers.has(id), `${id}: has a KEY_HANDLERS entry, drop it from the list`)
  }
})
