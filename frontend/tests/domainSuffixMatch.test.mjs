// The inbox groups mail by words in the sender's domain. This tests the app's
// own matcher: a name counts only as a whole part between dots or hyphens.
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'
import ts from 'typescript'

const load = async (path) => {
  const source = await readFile(new URL(path, import.meta.url), 'utf8')
  const { outputText } = ts.transpileModule(source, { compilerOptions: { module: ts.ModuleKind.ESNext, target: ts.ScriptTarget.ES2022 } })
  return import(`data:text/javascript;base64,${Buffer.from(outputText).toString('base64')}`)
}
const { domainHas } = await load('../src/lib/components/list/domainHas.ts')

for (const [domain, names, want] of [
  ['bank.example', ['bank'], true],
  ['my-bank.example', ['bank'], true],
  ['mail.bank', ['bank'], true],
  ['bank-mail.example', ['bank'], true],
  ['alerts.news.example', ['bank', 'news'], true],
  ['gmail.com', ['gmail'], true],
  ['banknotes.example', ['bank'], false],
  ['mybank.example', ['bank'], false],
  ['hotgmail.com', ['gmail'], false],
  ['bank_mail.example', ['bank'], false],
  ['example.com', ['bank', 'news'], false],
  ['', ['bank'], false],
  ['bank.example', [], false],
]) {
  test(`${domain || 'an empty domain'} ${want ? 'has' : 'has none of'} ${names.join(', ') || 'no names'}`, () => {
    assert.equal(domainHas(domain, names), want)
    assert.equal(domainHas(domain, names), want, 'the same answer the second time')
  })
}

test('each name is compiled once, however many domains are asked about', () => {
  const Real = globalThis.RegExp
  let built = 0
  globalThis.RegExp = class extends Real { constructor(...args) { super(...args); built++ } }
  try {
    for (let i = 0; i < 50; i++) domainHas(`sender${i}.example`, ['oncealpha', 'oncebeta'])
  } finally { globalThis.RegExp = Real }
  assert.equal(built, 2)
})

test('the inbox grouping uses this matcher', async () => {
  const list = await readFile(new URL('../src/lib/components/list/inboxCategory.ts', import.meta.url), 'utf8')
  assert.match(list, /domainHas\(domain, \[/)
  assert.doesNotMatch(list, /const domainHas\b/)
})
