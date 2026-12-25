import { test } from 'node:test'
import assert from 'node:assert/strict'
import ts from 'typescript'
import { readFile } from 'node:fs/promises'

const read = p => readFile(new URL(p, import.meta.url), 'utf8')
const load = async path => {
  const { outputText } = ts.transpileModule(await read(path), { compilerOptions: { module: ts.ModuleKind.ESNext, target: ts.ScriptTarget.ES2022 } })
  return import(`data:text/javascript;base64,${Buffer.from(outputText).toString('base64')}`)
}
const { PANES, SETTINGS, findSettings, nextMatch } = await load('../src/lib/settings/panes.ts')
const { createAppSettings } = await load('../src/lib/settings/saveAtOnce.ts')
const get = (o, path) => path.split('.').reduce((v, k) => v?.[k], o)
const locales = Object.fromEntries(await Promise.all(['fi', 'en'].map(async l => [l, JSON.parse(await read(`../src/lib/i18n/locales/${l}.json`))])))

test('Settings has the seven approved panes in order, and About is not one of them', () => {
  assert.deepEqual(PANES.map(p => locales.fi.settingsPanes[p.id]), ['Yleiset', 'Ulkoasu', 'Saapuneet', 'Kirjoittaminen', 'Ilmoitukset', 'Yksityisyys', 'Tilit'])
  assert.ok(PANES.length <= 7)
})

test('every setting on a pane can be found by search, in both languages', async () => {
  for (const { id } of PANES) {
    const source = await read(`../src/lib/components/settings/${id[0].toUpperCase()}${id.slice(1)}Pane.svelte`)
    const rows = [...source.matchAll(/<SettingsRow\s+id="([\w-]+)"/g)].map(m => m[1])
    assert.ok(rows.length > 0, id)
    assert.deepEqual([...new Set(rows)].sort(), Object.keys(SETTINGS[id]).sort(), id)
    for (const [row, keys] of Object.entries(SETTINGS[id])) {
      for (const key of keys) for (const l of ['fi', 'en']) assert.equal(typeof get(locales[l], key), 'string', `${l} ${row}: ${key}`)
    }
  }
})

test('search finds settings by their words and steps to the next pane with a match', () => {
  const fi = key => get(locales.fi, key)
  assert.deepEqual(findSettings('  KUVAT aina', fi), [{ pane: 'privacy', id: 'images' }])
  assert.deepEqual(findSettings('', fi), [])
  assert.deepEqual(findSettings('ei tällaista ole', fi), [])
  const found = [{ pane: 'general', id: 'a' }, { pane: 'general', id: 'b' }, { pane: 'privacy', id: 'c' }]
  assert.equal(nextMatch(found, 'general', 1), 'privacy')
  assert.equal(nextMatch(found, 'privacy', 1), 'general')
  assert.equal(nextMatch(found, 'privacy', -1), 'general')
  assert.equal(nextMatch([], 'privacy', 1), 'privacy')
})

const settle = () => new Promise(r => setTimeout(r, 5))
test('a change shows and saves at once, one save at a time', async () => {
  const values = {}, log = []
  const s = createAppSettings(values, {
    density: { get: async () => 'compact', set: async v => { log.push(`save ${v}`); await settle(); log.push(`saved ${v}`) }, show: v => log.push(`show ${v}`), fallback: 'standard' },
    circles: { get: async () => { throw Error('no') }, set: async v => { log.push(`save ${v}`) }, fallback: true },
  }, () => log.push('error'))
  assert.deepEqual(values, { density: 'standard', circles: true })
  assert.deepEqual(await s.load(), ['circles'], 'what could not be read is told')
  assert.equal(values.density, 'compact')
  void s.change('density', 'large')
  assert.equal(values.density, 'large')
  await s.change('circles', false)
  assert.deepEqual(log, ['show large', 'save large', 'saved large', 'save false'])
})

test('a change that cannot be saved goes back, unless something newer was chosen', async () => {
  const values = {}, shown = []
  let fail = true, errors = 0
  const s = createAppSettings(values, { theme: { get: async () => 'light', set: async () => { await settle(); if (fail) throw Error('locked') }, show: v => shown.push(v), fallback: 'system' } }, () => errors++)
  await s.load()
  await s.change('theme', 'dark')
  assert.deepEqual([values.theme, errors, shown], ['light', 1, ['dark', 'light']])
  const first = s.change('theme', 'dark')
  const second = s.change('theme', 'nord-dark')
  await first
  assert.equal(values.theme, 'nord-dark')
  fail = false
  await second
  assert.deepEqual([values.theme, errors], ['nord-dark', 2])
})
