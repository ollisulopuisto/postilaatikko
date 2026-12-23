// Browser tests start a Vite server each, two at a time. Vite keeps prepared
// dependencies in one folder and empties it when another set of plugins asks,
// so a test could lose its modules while its page was loading:
// "Failed to fetch dynamically imported module" (CI, 2026-12-23).
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { existsSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import { resolveConfig } from 'vite'

test('a test server keeps its prepared modules to itself', async () => {
  const root = fileURLToPath(new URL('..', import.meta.url))
  const resolve = env => {
    const before = process.env.NODE_TEST_CONTEXT
    if (env === undefined) delete process.env.NODE_TEST_CONTEXT
    else process.env.NODE_TEST_CONTEXT = env
    return resolveConfig({ root, logLevel: 'silent' }, 'serve').finally(() => {
      if (before === undefined) delete process.env.NODE_TEST_CONTEXT
      else process.env.NODE_TEST_CONTEXT = before
    })
  }
  const shared = (await resolve(undefined)).cacheDir, own = (await resolve('child-v8')).cacheDir
  assert.match(shared, /node_modules\/\.vite$/, 'development keeps the usual folder')
  assert.notEqual(own, shared)
  assert.ok(own.includes(String(process.pid)), 'one folder per process')
  assert.ok(existsSync(root))
})
