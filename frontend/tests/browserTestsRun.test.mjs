// The browser tests guard real behaviour only if they run. Until 2026-12-23
// half of them ran nowhere but on a developer's machine, and four broke there
// unseen: a browser path that existed on one computer, a silent skip, and
// buttons and a tab strip that had been redesigned since.
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readdir, readFile } from 'node:fs/promises'

const names = (await readdir(new URL('.', import.meta.url))).filter(name => name.endsWith('.browser.test.mjs')).sort()
const sources = new Map(await Promise.all(names.map(async name => [name, await readFile(new URL(name, import.meta.url), 'utf8')])))
const failing = (check) => [...sources].filter(([, source]) => !check(source)).map(([name]) => name)

test('CI runs every browser test, by pattern and not by a list to forget', async () => {
  const ci = await readFile(new URL('../../.github/workflows/ci.yml', import.meta.url), 'utf8')
  const runs = ci.split('\n').filter(line => line.includes('node --test') && line.includes('browser.test.mjs'))
  assert.equal(runs.length, 1, 'one command runs them all')
  assert.match(runs[0], /tests\/\*\.browser\.test\.mjs/)
  assert.match(runs[0], /--test-shard=\$\{\{ matrix\.shard \}\}\/3\b/)
  assert.match(ci, /shard: \[1, 2, 3\]/, 'every shard has a job')
  assert.ok(names.length > 60)
})

test('every browser test is skipped only when no Playwright is given', () => {
  assert.deepEqual(failing(s => /const browserModule\s*=\s*process\.env\.POSTI_PLAYWRIGHT_PATH/.test(s)), [])
  assert.deepEqual(failing(s => [...s.matchAll(/\bskip:\s*([^,}]+)/g)].every(m => m[1].trim() === '!browserModule')), [])
})

test('every browser test can use the browser that comes with Playwright', () => {
  assert.deepEqual(failing(s => {
    const launches = s.match(/\.launch\(/g)?.length ?? 0
    const bundled = s.match(/executablePath:\s*process\.env\.POSTI_CHROMIUM_BUNDLED\s*\?\s*undefined\s*:/g)?.length ?? 0
    return launches > 0 && launches === bundled
  }), [])
})

test('no two browser tests share a port, so they can run side by side', () => {
  const owner = new Map(), shared = []
  for (const [name, source] of sources) {
    for (const port of new Set([...source.matchAll(/(?:\bport:\s*|'--port',\s*')(\d{4,5})/g)].map(m => m[1]))) {
      if (owner.has(port)) shared.push(`${port}: ${owner.get(port)}, ${name}`)
      owner.set(port, name)
    }
  }
  assert.deepEqual(shared, [])
})

test('no browser test writes to a folder that exists on one computer only', () => {
  assert.deepEqual(failing(s => !s.includes("'/downloads")), [])
})
