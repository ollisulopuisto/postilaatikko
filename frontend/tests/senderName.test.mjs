import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'
import { build } from 'esbuild'

const out = await build({ entryPoints: [new URL('../src/lib/utils/senderName.ts', import.meta.url).pathname], bundle: true, format: 'esm', write: false, platform: 'neutral' })
const { shownSender } = await import(`data:text/javascript;base64,${Buffer.from(out.outputFiles[0].text).toString('base64')}`)

// The Go twin (app/sender_name.go) runs the same cases.
const cases = JSON.parse(await readFile(new URL('../../app/testdata/sender_names.json', import.meta.url), 'utf8'))
for (const { name, email, shown, why } of cases) {
  test(`sender name: ${why}`, () => assert.equal(shownSender(name, email), shown))
}

test('the list, the reader and all-mail search use the rule', async () => {
  for (const file of ['list/ConversationRow.svelte', 'viewer/ConversationViewer.svelte', 'common/GlobalSearch.svelte']) {
    assert.match(await readFile(new URL(`../src/lib/components/${file}`, import.meta.url), 'utf8'), /shownSender\(/, file)
  }
})

test('a huge name does not slow the list down', () => {
  const start = performance.now()
  shownSender('a'.repeat(500_000), 'evil@x.test')
  assert.ok(performance.now() - start < 200)
})
