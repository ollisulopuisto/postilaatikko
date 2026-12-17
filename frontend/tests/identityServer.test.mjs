import test from 'node:test'
import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'
import ts from 'typescript'

const source = await readFile(new URL('../src/lib/components/settings/account/identityServer.ts', import.meta.url), 'utf8')
const { outputText } = ts.transpileModule(source, { compilerOptions: { module: ts.ModuleKind.ESNext, target: ts.ScriptTarget.ES2022 } })
const { ownServer, serverSummary, gmailSendAsEnding, identityServerChange } = await import(`data:text/javascript;base64,${Buffer.from(outputText).toString('base64')}`)

const own = { host: 'smtp.example.test', port: 587, security: 'starttls', username: 'alias' }

test('an identity has its own server only with a host', () => {
  assert.equal(ownServer({ email: 'a@example.test' }), false)
  assert.equal(ownServer({ email: 'a@example.test', smtp: { host: ' ' } }), false)
  assert.equal(ownServer({ email: 'a@example.test', smtp: own }), true)
})

test('the list shows where each address sends from', () => {
  assert.equal(serverSummary({ smtp: own }), 'smtp.example.test:587')
  assert.equal(serverSummary({}), null, 'null: the account server, labelled by the caller')
})

// Owner 2026-12-16: the January 2027 warning shows only on addresses outside
// Gmail that still go out through a Gmail account.
test('Gmail send-as warning only for non-Gmail addresses through a Gmail account', () => {
  assert.equal(gmailSendAsEnding(true, { email: 'alias@example.test' }), true)
  assert.equal(gmailSendAsEnding(true, { email: 'Me@GMAIL.com' }), false)
  assert.equal(gmailSendAsEnding(true, { email: 'me@googlemail.com' }), false)
  assert.equal(gmailSendAsEnding(true, { email: 'alias@example.test', smtp: own }), false, 'own server: no warning')
  assert.equal(gmailSendAsEnding(false, { email: 'alias@example.test' }), false, 'not a Gmail account')
})

test('the editor sends a server, a clear, or nothing', () => {
  // Account server chosen on an identity that never had its own: send nothing,
  // so an older helper and a newer one agree.
  assert.deepEqual(identityServerChange('account', own, '', false), { ok: true, smtp: undefined, smtpPassword: undefined })
  // Switching an own server back to the account: clear it (and its password).
  assert.deepEqual(identityServerChange('account', own, 'typed', true), { ok: true, smtp: { host: '', port: 0, security: '', username: '' }, smtpPassword: undefined })
  // Own server, new password typed.
  assert.deepEqual(identityServerChange('own', { ...own, host: ' smtp.example.test ', username: ' alias ' }, 'pw', false),
    { ok: true, smtp: own, smtpPassword: 'pw' })
  // Own server, already saved, password left empty: keep the stored one.
  assert.deepEqual(identityServerChange('own', own, '', true), { ok: true, smtp: own, smtpPassword: undefined })
})

test('the editor refuses an incomplete own server', () => {
  assert.deepEqual(identityServerChange('own', { ...own, host: '' }, 'pw', false), { ok: false, error: 'host' })
  assert.deepEqual(identityServerChange('own', { ...own, port: 0 }, 'pw', false), { ok: false, error: 'port' })
  assert.deepEqual(identityServerChange('own', { ...own, port: 70000 }, 'pw', false), { ok: false, error: 'port' })
  assert.deepEqual(identityServerChange('own', { ...own, username: '' }, 'pw', false), { ok: false, error: 'username' })
  assert.deepEqual(identityServerChange('own', { ...own, security: 'none' }, 'pw', false), { ok: false, error: 'security' })
  // A new own server needs a password; a saved one may keep its own.
  assert.deepEqual(identityServerChange('own', own, '', false), { ok: false, error: 'password' })
})
