// Whether and how a mail is signed and encrypted.
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { get } from 'svelte/store'
import { viteModules } from './fixtures/viteModules.mjs'

const load = await viteModules()
const { MailSecurity } = await load('components/composer/composerSecurity.svelte.ts')
const { toasts } = await load('stores/toast.ts')
await (await load('i18n/index.ts')).initI18n('en')

const key = (fingerprint = '1234567890abcdef', isExpired = false) => ({ fingerprint, isExpired })
function mail({ smime = [], pgp = [], cert = key(), pgpKey = key(), account = () => 'one', ...api } = {}) {
  const calls = []
  const policy = on => async () => on ? 'always' : 'never'
  const recipients = { list: ['anna@example.test', 'bea@example.test'] }
  const known = async emails => Object.fromEntries(emails.map(email => [email, true]))
  const security = new MailSecurity({
    getSMIMECertificateForEmail: async (...args) => { calls.push(args); return cert }, getPGPKeyForEmail: async () => pgpKey,
    getSMIMESignPolicy: policy(smime.includes('sign')), getSMIMEEncryptPolicy: policy(smime.includes('encrypt')),
    getPGPSignPolicy: policy(pgp.includes('sign')), getPGPEncryptPolicy: policy(pgp.includes('encrypt')),
    checkRecipientCerts: known, checkRecipientPGPKeys: known, lookupPGPKey: async () => '',
    ...api,
  }, account, () => recipients.list)
  return { security, recipients, calls }
}
const flags = ({ choices: c }) => [c.signMessage, c.encryptMessage, c.pgpSignMessage, c.pgpEncryptMessage]

test('a mail starts from the policies of its account; S/MIME goes before PGP', async () => {
  const both = mail({ smime: ['encrypt'], pgp: ['sign', 'encrypt'] })
  await both.security.load('me@one.test')
  assert.deepEqual(flags(both.security), [false, true, true, false])
  assert.deepEqual(both.calls, [['one', 'me@one.test']])
  assert.deepEqual([both.security.smime.keyName, both.security.pgp.keyName], ['12345678', '90ABCDEF'])
  assert.equal(both.security.encrypts, true)
})

test('without a key, or with an expired one, a method is not offered or used', async t => {
  t.mock.method(console, 'error', () => {})
  for (const over of [{ cert: null, pgpKey: null }, { cert: key('1', true), pgpKey: key('1', true) }, { getSMIMECertificateForEmail: async () => { throw new Error('away') }, pgpKey: null }]) {
    const { security } = mail({ smime: ['sign', 'encrypt'], pgp: ['sign', 'encrypt'], ...over })
    await security.load('me@one.test')
    assert.deepEqual([flags(security), security.smime.available, security.pgp.available], [[false, false, false, false], false, false])
  }
})

test('only the last picked sender counts, however late the answers for another come', async () => {
  let account = 'strict'
  const answer = {}
  const { security } = mail({
    account: () => account, pgpKey: null,
    getSMIMECertificateForEmail: id => new Promise(done => { answer[id] = () => done(key(id)) }),
    getSMIMEEncryptPolicy: async id => id === 'strict' ? 'always' : 'never',
  })
  for (const [first, last] of [['open', 'strict'], ['strict', 'open']]) {
    account = first; const early = security.load('me@one.test')
    const settled = security.settled().then(() => security.smime.keyName)
    account = last; const now = security.load('me@one.test')
    answer[last](); await new Promise(resolve => setImmediate(resolve))
    answer[first](); await Promise.all([early, now])
    assert.equal(security.smime.encrypt, last === 'strict', `${first}, then ${last}`)
    assert.equal(security.smime.keyName, last.toUpperCase())
    assert.equal(await settled, last.toUpperCase(), 'who waits, waits for the last one')
  }
})

test('turning off what the account always does is told; what was never on is not', async () => {
  const off = ({ choices: c }) => [c.signRuleOff, c.encryptRuleOff]
  const { security } = mail({ smime: ['encrypt'], pgp: ['sign', 'encrypt'] })
  assert.deepEqual(off(security), [false, false], 'before the rules are known')
  await security.load('me@one.test')
  assert.deepEqual(off(security), [false, false])
  security.toggle('smime', 'encrypt')
  assert.deepEqual(off(security), [false, true])
  security.toggle('pgp', 'encrypt')
  assert.deepEqual(off(security), [false, false], 'encrypted another way')
  security.toggle('pgp', 'sign')
  assert.deepEqual(off(security), [true, false])
  await security.load('me@one.test')
  assert.deepEqual([flags(security), off(security)], [[false, true, true, false], [false, false]], 'a new sender starts from the rules')

  const free = mail().security
  await free.load('me@one.test')
  free.toggle('pgp', 'encrypt'); free.toggle('pgp', 'encrypt')
  assert.deepEqual(off(free), [false, false], 'an account without rules')
  const keyless = mail({ smime: ['encrypt'], cert: null, pgpKey: null }).security
  await keyless.load('me@one.test')
  assert.deepEqual(off(keyless), [false, false], 'nobody turned it off')
})

test('a reopened mail has the choices it was left with', async () => {
  for (const [left, want] of [
    [{}, [false, true, true, false]],
    [{ pgp_encrypt_message: true }, [false, false, true, true]],
    [{ sign_message: true }, [true, true, false, false]],
    [{ encrypt_rule_off: true, sign_rule_off: true }, [false, false, false, false]],
  ]) {
    const { security } = mail({ smime: ['encrypt'], pgp: ['sign'] })
    await security.load('me@one.test')
    security.restore(left)
    assert.deepEqual(flags(security), want, JSON.stringify(left))
  }
})

test('a mail is signed one way and encrypted one way', async () => {
  const { security } = mail()
  security.toggle('pgp', 'sign'); security.toggle('pgp', 'encrypt'); security.toggle('smime', 'encrypt')
  assert.deepEqual(flags(security), [false, true, true, false])
  security.toggle('smime', 'encrypt')
  assert.deepEqual(flags(security), [false, false, true, false], 'turning one off does not turn the other on')
})

for (const [kind, check, text] of [['smime', 'checkRecipientCerts', /missing S\/MIME certificate for bea@example\.test$/], ['pgp', 'checkRecipientPGPKeys', /missing PGP key for bea@example\.test$/]]) {
  test(`nothing goes encrypted to someone who cannot read it (${kind})`, async t => {
    t.mock.timers.enable({ apis: ['setTimeout'] })
    const asked = []
    const { security, recipients } = mail({ [check]: async emails => { asked.push(emails); return { 'anna@example.test': true, 'bea@example.test': false } } })
    const settle = async () => { t.mock.timers.tick(300); for (let i = 0; i < 10; i++) await null }
    security[kind].checkRecipients(); await settle()
    assert.deepEqual(asked, [], 'not asked for a mail that is not encrypted')
    security.toggle(kind, 'encrypt')
    security[kind].checkRecipients(); security[kind].checkRecipients(); await settle()
    assert.deepEqual(asked, [['anna@example.test', 'bea@example.test']])
    assert.deepEqual(security[kind].missing, ['bea@example.test']); assert.match(security.problem, text)
    recipients.list = ['anna@example.test']
    assert.equal(security.problem, '')
    recipients.list = ['bea@example.test']; security.toggle(kind, 'encrypt')
    assert.equal(security.problem, '')
  })
}

test('a key can be found by lookup or added from a file', async t => {
  t.mock.timers.enable({ apis: ['setTimeout'] })
  const keys = { 'anna@example.test': false, 'bea@example.test': false }, imported = []
  const { security } = mail({
    checkRecipientPGPKeys: async () => ({ ...keys }),
    lookupPGPKey: async email => { if (email.startsWith('bea')) return 'KEY'; throw new Error('not found') },
    pickRecipientPGPKeyFile: async () => '/tmp/anna.key',
    importRecipientPGPKey: async (...args) => { imported.push(args); keys['anna@example.test'] = keys['bea@example.test'] = true },
  })
  security.toggle('pgp', 'encrypt')
  security.pgp.checkRecipients(); t.mock.timers.tick(300); for (let i = 0; i < 20; i++) await null
  assert.deepEqual(security.pgp.missing, ['anna@example.test'])
  await security.pgp.importKey()
  assert.deepEqual(imported, [['anna@example.test', '/tmp/anna.key']]); assert.deepEqual(security.pgp.missing, [])
  assert.match(get(toasts).at(-1).message, /anna@example\.test/)
})
