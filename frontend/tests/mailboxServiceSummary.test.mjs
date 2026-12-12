import { test } from 'node:test'
import assert from 'node:assert/strict'
import ts from 'typescript'
import { readFile } from 'node:fs/promises'
const read = (p) => readFile(new URL(p, import.meta.url), 'utf8')
const { outputText } = ts.transpileModule(await read('../src/lib/settings/mailboxServiceSummary.ts'), { compilerOptions: { module: ts.ModuleKind.ESNext, target: ts.ScriptTarget.ES2022 } })
const { describeMailboxService } = await import(`data:text/javascript;base64,${Buffer.from(outputText).toString('base64')}`)

// Owner 2026-12-11: settings must clearly show whether mail comes from a
// server on another computer or from this one.
test('a remote endpoint is named by its machine, the local one is "this computer"', () => {
  assert.deepEqual(describeMailboxService('https://budjettirajoite.narwhal-tyrannosaurus.ts.net', true), { where: 'remote', host: 'budjettirajoite', connected: true })
  assert.deepEqual(describeMailboxService('https://mail.example.org:8443/', false), { where: 'remote', host: 'mail.example.org', connected: false })
  assert.deepEqual(describeMailboxService('http://127.0.0.1:8029', true), { where: 'local', host: '', connected: true })
  assert.deepEqual(describeMailboxService('', false), { where: 'local', host: '', connected: false })
})

test('the card is the first thing in General settings and heads the mail-service section', async () => {
  const general = await read('../src/lib/components/settings/GeneralTab.svelte')
  const markup = general.slice(general.indexOf('</script>'))
  assert.ok(markup.indexOf('<MailboxServiceSummary') > 0 && markup.indexOf('<MailboxServiceSummary') < markup.indexOf('<Label'), 'summary before the first setting')
  const section = await read('../src/lib/components/settings/MailboxServiceAccess.svelte')
  assert.match(section, /<MailboxServiceSummary/)
})
