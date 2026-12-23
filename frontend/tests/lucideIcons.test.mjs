// Owner decision (Selkeä): one outline icon set, Lucide, never Material icons.
// Company logos have no Lucide drawing and stay as they are.
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readdirSync, readFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import { join, relative } from 'node:path'

const root = fileURLToPath(new URL('../..', import.meta.url))
const LOGOS = new Set(['mdi:google', 'mdi:microsoft', 'mdi:microsoft-outlook', 'mdi:github'])
const files = dir => readdirSync(join(root, dir), { recursive: true, withFileTypes: true })
  .filter(entry => entry.isFile() && /\.(svelte|ts|go)$/.test(entry.name) && !entry.parentPath.includes('node_modules'))
  .map(entry => join(entry.parentPath, entry.name))
const sources = [...files('frontend/src'), ...files('extensions')].map(path => [relative(root, path), readFileSync(path, 'utf8')])

test('no Material icons besides company logos', () => {
  const found = sources.flatMap(([path, text]) => (text.match(/\bmdi:[a-z0-9-]+/g) || []).filter(name => !LOGOS.has(name)).map(name => `${path}: ${name}`))
  assert.deepEqual(found, [])
})

test('every Lucide icon used exists', () => {
  const set = JSON.parse(readFileSync(new URL('../node_modules/@iconify-json/lucide/icons.json', import.meta.url), 'utf8'))
  const missing = sources.flatMap(([path, text]) => (text.match(/\blucide:[a-z0-9-]+/g) || []).filter(name => !set.icons[name.slice(7)] && !set.aliases?.[name.slice(7)]).map(name => `${path}: ${name}`))
  assert.deepEqual(missing, [])
})

test('an icon does not switch between two states that look the same', () => {
  const same = sources.flatMap(([path, text]) => [...text.matchAll(/\?\s*'(lucide:[a-z0-9-]+)'\s*:\s*'\1'/g)].map(match => `${path}: ${match[0]}`))
  assert.deepEqual(same, [])
})
