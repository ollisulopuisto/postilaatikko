import { test } from 'node:test'
import assert from 'node:assert/strict'
import ts from 'typescript'
import { readFile } from 'node:fs/promises'
const source = await readFile(new URL('../src/lib/composer/senderSuggestion.ts', import.meta.url), 'utf8')
const { outputText } = ts.transpileModule(source, { compilerOptions: { module: ts.ModuleKind.ESNext, target: ts.ScriptTarget.ES2022 } })
const { pickSuggestedIdentity, senderFollowsRecipients } = await import(`data:text/javascript;base64,${Buffer.from(outputText).toString('base64')}`)
const composer = await readFile(new URL('../src/lib/components/composer/Composer.svelte', import.meta.url), 'utf8')

const identities = [
  { id: 'home', accountId: 'gmail', email: 'me@gmail.example', isDefault: true },
  { id: 'work', accountId: 'work', email: 'me@work.example', isDefault: true },
  { id: 'team', accountId: 'work', email: 'Team@Work.example' },
]

test('the address you last wrote from wins, then the account default', () => {
  assert.equal(pickSuggestedIdentity(identities, { email: 'x', accountId: 'work', fromEmail: 'team@work.example', reason: 'sent' }).id, 'team')
  assert.equal(pickSuggestedIdentity(identities, { email: 'x', accountId: 'work', fromEmail: '', reason: 'received' }).id, 'work')
  assert.equal(pickSuggestedIdentity(identities, { email: 'x', accountId: 'work', fromEmail: 'gone@work.example', reason: 'sent' }).id, 'work')
  assert.equal(pickSuggestedIdentity(identities, { email: 'x', accountId: 'nope', fromEmail: '', reason: 'received' }), null)
  assert.equal(pickSuggestedIdentity(identities, null), null)
})

test('only new messages follow their recipients', () => {
  assert.equal(senderFollowsRecipients(null), true)
  assert.equal(senderFollowsRecipients({}), true)
  assert.equal(senderFollowsRecipients({ inReplyTo: '<a@b>' }), false)
  assert.equal(senderFollowsRecipients({ reply_mode: 'forward' }), false)
  assert.equal(senderFollowsRecipients({ identity_id: 'home' }), false)
})

test('the composer asks for a suggestion, never overrides a hand-picked sender, and says why', () => {
  assert.match(composer, /suggestSender!?\(/)
  assert.match(composer, /senderTouched/)
  assert.match(composer, /composer\.senderFromHistory/)
})
