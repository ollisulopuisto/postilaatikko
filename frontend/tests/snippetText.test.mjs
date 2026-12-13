import { test } from 'node:test'
import assert from 'node:assert/strict'
import ts from 'typescript'
import { readFile } from 'node:fs/promises'

// Some senders' plain-text part is Markdown; the list preview showed it raw
// ("[Flovi](https://…) # Hei Olli!", owner 2026-12-13). Synthetic text only.
const source = await readFile(new URL('../src/lib/utils/snippetText.ts', import.meta.url), 'utf8')
const { outputText } = ts.transpileModule(source, { compilerOptions: { module: ts.ModuleKind.ESNext, target: ts.ScriptTarget.ES2022 } })
const { snippetText } = await import(`data:text/javascript;base64,${Buffer.from(outputText).toString('base64')}`)

test('Markdown links, images and headings read as plain text', () => {
  assert.equal(snippetText('[Shop](https://api.example.test) # Hello Anna! Welcome aboard'), 'Shop Hello Anna! Welcome aboard')
  assert.equal(snippetText('![logo](https://cdn.example.test/l.png) ## Order ready'), 'Order ready')
  assert.equal(snippetText('Read [the guide](https://example.test/g "Guide") today'), 'Read the guide today')
})

test('emphasis, code and bare autolinks lose their markers', () => {
  assert.equal(snippetText('**Important:** your __card__ expires `soon`'), 'Important: your card expires soon')
  assert.equal(snippetText('See <https://example.test/x> now'), 'See https://example.test/x now')
})

test('ordinary text is left alone', () => {
  for (const text of ['Price is 5 * 3 = 15', 'Ticket #4521 is open', 'snake_case_name stays', 'C# and F# courses', 'Hello Anna, see you at 10'])
    assert.equal(snippetText(text), text)
  assert.equal(snippetText(''), '')
  assert.equal(snippetText(undefined), '')
})
