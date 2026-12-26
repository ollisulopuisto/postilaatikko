// Who a mail comes from: at open, on a second try, and by past mail.
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { get } from 'svelte/store'
import { viteModules } from './fixtures/viteModules.mjs'

const load = await viteModules()
const { ComposerSenders } = await load('components/composer/composerSenders.svelte.ts')
const { toasts } = await load('stores/toast.ts')
await (await load('i18n/index.ts')).initI18n('en')

const identity = (id, accountId, email, isDefault = false) => ({ id, accountId, email, isDefault })
const group = (id, identities, account = {}) => ({ account: { id, ...account }, identities })
const groups = [
  group('home', [identity('h1', 'home', 'me@home.test'), identity('h2', 'home', 'main@home.test', true)]),
  group('work', [identity('w1', 'work', 'me@work.test', true), identity('w2', 'work', 'Team@Work.test')]),
]
const inbox = group('inbox', [identity('x1', 'inbox', 'in@only.test', true)], { noOutgoingServer: true, replyForwardIdentityId: 'w2' })

function mail({ accountId = 'home', opened = null, ...api } = {}) {
  return new ComposerSenders({ getAllAccountIdentities: async () => [...groups, inbox], ...api }, { accountId: () => accountId, opened: () => opened })
}
const chosen = async options => { const senders = mail(options); await senders.fetch(); senders.choose(); return senders.selectedId }

test('the sender at open: the one the mail names, or else that of the account', async () => {
  assert.equal(await chosen(), 'h2', 'the default of the account')
  assert.equal(await chosen({ opened: { from: { address: 'TEAM@work.test' } } }), 'w2', 'the address the mail came to')
  assert.equal(await chosen({ accountId: 'work', opened: { identity_id: 'w2', from: { address: 'me@work.test' } } }), 'w2', 'the one a draft was saved with')
  assert.equal(await chosen({ opened: { identity_id: 'w2', from: { address: 'me@home.test' } } }), 'h1', 'but only of this account')
  assert.equal(await chosen({ accountId: 'gone' }), 'h1', 'the first there is')
})

test('an account that only receives sends with the identity chosen for it, and is not offered', async () => {
  const senders = mail({ accountId: 'inbox', opened: { from: { address: 'in@only.test' } } })
  await senders.fetch(); senders.choose()
  assert.equal(senders.selectedId, 'w2')
  assert.equal(senders.accountId, 'work')
  assert.deepEqual(senders.groups.map(g => g.account.id), ['home', 'work'])
  assert.ok(!senders.all.some(i => i.id === 'x1'))
})

test('a detached window has the senders of its account', async () => {
  const senders = mail({ getAllAccountIdentities: undefined, getIdentities: async id => groups.find(g => g.account.id === id).identities })
  assert.equal(senders.accountId, 'home', 'also before they are there')
  await senders.fetch(); senders.choose()
  assert.deepEqual([senders.selectedId, senders.groups.length, senders.all.length], ['h2', 0, 2])
})

test('senders that did not load are loaded again once, by the same choice, and the reason is shown', async () => {
  let tries = 0, loaded = 0
  const senders = mail({ accountId: 'inbox', getAllAccountIdentities: async () => { if (++tries < 2) throw new Error('helper away'); return [...groups, inbox] } })
  await senders.ensure(async () => { loaded++ })
  assert.match(get(toasts).at(-1).message, /helper away/); assert.deepEqual([senders.selectedId, loaded], ['', 0])
  await Promise.all([senders.ensure(async () => { loaded++ }), senders.ensure(async () => { loaded++ })])
  await senders.ensure(async () => { loaded++ })
  assert.deepEqual([senders.selectedId, tries, loaded], ['w2', 2, 1])
})

test('a new mail follows past mail until the user picks a sender, and says why', async t => {
  t.mock.timers.enable({ apis: ['setTimeout'] })
  const settle = async () => { t.mock.timers.tick(300); for (let i = 0; i < 10; i++) await null }
  const asked = []
  const suggestSender = async recipients => { asked.push(recipients); return { email: recipients[0], accountId: 'work', fromEmail: 'team@work.test', reason: 'sent' } }
  const senders = mail({ suggestSender })
  await senders.fetch(); senders.choose()
  const pick = id => { senders.selectedId = id }

  assert.equal(senders.suggestFor([], pick), undefined)
  const stop = senders.suggestFor(['a@example.test'], pick); stop()
  senders.suggestFor(['b@example.test'], pick); await settle()
  assert.deepEqual(asked, [['b@example.test']]); assert.equal(senders.selectedId, 'w2'); assert.match(senders.note, /b@example\.test/)

  senders.suggestFor(['c@example.test'], pick)
  senders.pickByHand(); senders.selectedId = 'h1'; await settle()
  assert.deepEqual([senders.selectedId, senders.note], ['h1', ''], 'also when the question was already asked')
  assert.equal(senders.suggestFor(['d@example.test'], pick), undefined)

  for (const opened of [{ reply_mode: 'reply' }, { identity_id: 'h1' }]) assert.equal(mail({ suggestSender, opened }).suggestFor(['a@example.test'], pick), undefined)
})
