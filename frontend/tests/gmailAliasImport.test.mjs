import test from 'node:test'
import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'
import ts from 'typescript'

const source = await readFile(new URL('../src/lib/components/settings/account/gmailAliases.ts', import.meta.url), 'utf8')
const { outputText } = ts.transpileModule(source, { compilerOptions: { module: ts.ModuleKind.ESNext, target: ts.ScriptTarget.ES2022 } })
const { aliasesToImport } = await import(`data:text/javascript;base64,${Buffer.from(outputText).toString('base64')}`)

test('imports Gmail aliases that are not identities yet', () => {
  const result = aliasesToImport([
    { sendAsEmail: 'me@gmail.example', isPrimary: true },
    { sendAsEmail: 'Me@Iki.example', displayName: 'Olli' },
    { sendAsEmail: 'old@work.example', verificationStatus: 'pending' },
    { sendAsEmail: 'have@it.example', displayName: 'X' },
    { sendAsEmail: 'ok@work.example', verificationStatus: 'accepted' },
  ], ['HAVE@it.example', 'me@gmail.example'], 'Default Name')
  assert.deepEqual(result, [
    { email: 'Me@Iki.example', name: 'Olli' },
    { email: 'ok@work.example', name: 'Default Name' },
  ])
})

test('the Identiteetti tab offers the import for Gmail accounts only', async () => {
  const tab = await readFile(new URL('../src/lib/components/settings/account/AccountIdentityTab.svelte', import.meta.url), 'utf8')
  assert.match(tab, /GetGmailAliases\(accountId\)/)
  assert.match(tab, /\{#if isGmail\}/)
  assert.match(tab, /\$_\('identity\.importFromGmail'\)/)
})
