import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'
import ts from 'typescript'

const read = (path) => readFile(new URL(path, import.meta.url), 'utf8')
const { outputText } = ts.transpileModule(await read('../src/lib/utils/shownName.ts'), { compilerOptions: { module: ts.ModuleKind.ESNext, target: ts.ScriptTarget.ES2022 } })
const { shownName } = await import(`data:text/javascript;base64,${Buffer.from(outputText).toString('base64')}`)

test('a file name from a mail reads the way it is', () => {
  assert.equal(shownName('report\u202efdp.command'), 'reportfdp.command')
  assert.equal(shownName('a\u2066b\u2069\u0007c'), 'abc')
  for (const name of ['kesä 2026 (1).pdf', 'דוח\u200f 1.pdf', 'Family 👨\u200d👩\u200d👧', '']) assert.equal(shownName(name), name)
})

test('the lists of attachments show the cleaned name', async () => {
  const list = await read('../src/lib/components/viewer/AttachmentList.svelte')
  const markup = list.slice(list.indexOf('</script>'))
  assert.doesNotMatch(markup, /attachment\.filename/, 'shown as it came')
  assert.match(markup, /item\.name/)
  const person = await read('../src/lib/components/list/PersonAttachments.svelte')
  assert.doesNotMatch(person.slice(person.lastIndexOf('</script>')), />\{item\.filename\}/)
})
