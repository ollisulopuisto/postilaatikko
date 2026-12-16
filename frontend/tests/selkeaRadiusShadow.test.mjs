import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFile, readdir } from 'node:fs/promises'
import { join } from 'node:path'

// SELKEA-002 (Selkeä step 2, owner 2026-12-13): corners and shadows come from
// Selkeä's scales: radius-xs/sm/md/lg/pill and shadow-raised/dialog. Tailwind's
// named classes resolve to those tokens, and hard-coded radii or shadows may
// only go down from today's count until the remaining ones are moved over.
const root = new URL('..', import.meta.url).pathname
// The config is CommonJS (Tailwind loads it itself): read its blocks as text.
const configText = await readFile(join(root, 'tailwind.config.js'), 'utf8')
const block = name => {
  const body = configText.match(new RegExp(`${name}:\\s*\\{([^}]*)\\}`))?.[1] ?? ''
  return Object.fromEntries([...body.matchAll(/['"]?([\w-]+)['"]?\s*:\s*'([^']*)'/g)].map(m => [m[1], m[2]]))
}
const extend = { borderRadius: block('borderRadius'), boxShadow: block('boxShadow') }

test('Tailwind corner classes are Selkeä radius tokens', () => {
  assert.deepEqual(extend.borderRadius, {
    xs: 'var(--radius-xs)', sm: 'var(--radius-sm)', DEFAULT: 'var(--radius-sm)', md: 'var(--radius-md)',
    lg: 'var(--radius-lg)', xl: 'var(--radius-lg)', '2xl': 'var(--radius-lg)', full: 'var(--radius-pill)',
  })
})

test('Tailwind elevation classes are Selkeä shadow tokens', () => {
  assert.equal(extend.boxShadow.md, 'var(--shadow-raised)')
  assert.equal(extend.boxShadow.lg, 'var(--shadow-raised)')
  assert.equal(extend.boxShadow.xl, 'var(--shadow-raised)')
  assert.equal(extend.boxShadow['2xl'], 'var(--shadow-dialog)')
})

async function files(dir, ext, out = []) {
  for (const entry of await readdir(dir, { withFileTypes: true })) {
    const path = join(dir, entry.name)
    if (entry.isDirectory()) { if (entry.name !== 'generated') await files(path, ext, out) } else if (ext.some(e => entry.name.endsWith(e))) out.push(path)
  }
  return out
}
const src = join(root, 'src')
const sources = await Promise.all((await files(src, ['.css', '.svelte'])).filter(f => !f.includes('/themes/')).map(async f => [f, await readFile(f, 'utf8')]))
const count = re => sources.reduce((n, [, text]) => n + [...text.matchAll(re)].length, 0)
const literalRadius = /border-radius:\s*(?!var\(|0\b|0;|50%|inherit)[^;]+/g
const literalShadow = /box-shadow:\s*(?!var\(|none\b|inherit)[^;]+/g
const arbitrary = /\b(?:rounded|shadow)(?:-[a-z]+)?-\[[^\]]+\]/g

// Today's counts. Lower them as rules move to tokens; never raise them.
const BASELINE = { literalRadius: 68, literalShadow: 28, arbitrary: 5 }
test('no new hard-coded radii or shadows', () => {
  const now = { literalRadius: count(literalRadius), literalShadow: count(literalShadow), arbitrary: count(arbitrary) }
  for (const key of Object.keys(BASELINE)) assert.ok(now[key] <= BASELINE[key], `${key}: ${now[key]} > ${BASELINE[key]}; use --radius-* / --shadow-* or a named class`)
})
