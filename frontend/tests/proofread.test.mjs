// Punakynä in the composer (#punakyna): positions, language guard and wiring.
import { test } from 'node:test'
import assert from 'node:assert/strict'
import ts from 'typescript'
import { readFile } from 'node:fs/promises'
const read = path => readFile(new URL(path, import.meta.url), 'utf8')
async function load(relative) {
  const { outputText } = ts.transpileModule(await read(relative), { compilerOptions: { module: ts.ModuleKind.ESNext, target: ts.ScriptTarget.ES2022 } })
  return import(`data:text/javascript;base64,${Buffer.from(outputText).toString('base64')}`)
}
const { codePointToUtf16, usableSuggestions, isFinnishParagraph, spacesToAbsorb } = await load('../src/lib/proofread/logic.ts')

test('Punakynä code point offsets map to editor (UTF-16) offsets', () => {
  const text = 'Hei 👋 virhe virhe'
  const map = codePointToUtf16(text)
  // In code points "virhe virhe" starts at 6; the emoji is two UTF-16 units.
  assert.equal(map(6), 7)
  assert.equal(text.slice(map(6), map(17)), 'virhe virhe')
  assert.equal(map(0), 0)
  assert.equal(map([...text].length), text.length)
  // Combining marks are separate code points and separate units.
  const combining = 'é sana'
  assert.equal(codePointToUtf16(combining)(3), 3)
})

const spell = (start, end) => ({ rule: 'SPELL_UNKNOWN', category: 'spelling', severity: 'error', start, end, message: '', replacements: [] })

test('a paragraph that is mostly unknown words is not Finnish: its spelling hits are dropped', () => {
  const english = 'Thanks for the update on the release'
  const words = [...english.matchAll(/\S+/g)].map(m => spell(m.index, m.index + m[0].length))
  assert.deepEqual(usableSuggestions(english, words, new Set()), [])
  // Grammar and style hits stay even then.
  const grammar = { ...spell(0, 6), category: 'grammar', rule: 'X' }
  assert.deepEqual(usableSuggestions(english, [...words, grammar], new Set()), [grammar])
})

test('Finnish with a typo keeps its spelling hit; custom words and ignored words are skipped', () => {
  const text = 'Kirjotin tämän viestin eilen illalla'
  const hit = spell(0, 8)
  assert.deepEqual(usableSuggestions(text, [hit], new Set()), [hit])
  assert.deepEqual(usableSuggestions(text, [hit], new Set(['Kirjotin'])), [])
  // Skipping an added word does not change whether the paragraph is Finnish.
  assert.equal(isFinnishParagraph(text, [hit]), true)
})

test('the composer loads Punakynä next to the built-in checker; detached composers reach it too', async () => {
  const editor = await read('../src/lib/components/composer/composerEditor.ts')
  assert.match(editor, /Proofread,/)
  const client = await read('../src/lib/proofread/client.ts')
  assert.match(client, /ComposerApp/)
  const settings = await read('../src/lib/components/settings/ComposeTab.svelte').catch(() => '')
  const dialog = settings || await read('../src/lib/components/settings/SettingsDialog.svelte')
  assert.match(dialog, /SetProofreaderEnabled/)
})

test('Settings installs or updates Punakynä.app without Terminal', async () => {
  const tab = await read('../src/lib/components/settings/ComposerTab.svelte')
  assert.match(tab, /InstallOrUpdatePunakyna\(\)/)
  assert.match(tab, /proofreader\.install/)
  assert.match(tab, /proofreader\.checkUpdates/)
  for (const locale of ['en', 'fi']) {
    const strings = JSON.parse(await read(`../src/lib/i18n/locales/${locale}.json`)).proofreader
    for (const key of ['install', 'installing', 'checkUpdates', 'installed', 'upToDate', 'installFailed', 'appVersion']) assert.ok(strings[key], `${locale} ${key}`)
  }
})

test('a fix that starts with punctuation takes the space before it, so ", koska" does not leave "kanssa , koska"', () => {
  assert.equal(spacesToAbsorb('asian kanssa ', ', koska'), 1)
  assert.equal(spacesToAbsorb('sanoi  ', '. Sitten'), 2)
  assert.equal(spacesToAbsorb('asian kanssa ', 'koska'), 0, 'a word replacement keeps the space')
  assert.equal(spacesToAbsorb('asian kanssa', ', koska'), 0, 'nothing to absorb')
  assert.equal(spacesToAbsorb('rivi\n', ', koska'), 0, 'never joins lines')
})

const plugin = await read('../src/lib/proofread/plugin.ts')
const checkers = await read('../src/lib/composer/markdownEditor/checkers.ts')
test('both editors apply the absorbed spaces when replacing', () => {
  assert.match(plugin, /spacesToAbsorb\(/)
  assert.match(checkers, /spacesToAbsorb\(/)
})
