import { test } from 'node:test'
import assert from 'node:assert/strict'
import ts from 'typescript'
import { readFile } from 'node:fs/promises'

const source = await readFile(new URL('../src/lib/utils/simpleEmailHtml.ts', import.meta.url), 'utf8')
const { outputText } = ts.transpileModule(source, { compilerOptions: { module: ts.ModuleKind.ESNext, target: ts.ScriptTarget.ES2022 } })
const { isSimpleEmailHtml } = await import(`data:text/javascript;base64,${Buffer.from(outputText).toString('base64')}`)

test('a Postilaatikko Markdown message is simple', () => {
  assert.equal(isSimpleEmailHtml('<div style="line-height:1.25"><p style="margin:0">Moi <em>boi</em>. <strong>x</strong> <a href="https://a.test">a</a></p><ul><li>x</li></ul></div>'), true)
})

test('a Gmail reply with a quoted block is simple', () => {
  assert.equal(isSimpleEmailHtml('<div dir="ltr">Hi</div><br><div class="gmail_quote"><blockquote class="gmail_quote" style="margin:0px 0px 0px 0.8ex;border-left:1px solid rgb(204,204,204);padding-left:1ex">old</blockquote></div>'), true)
})

test('designed mail keeps its own canvas', () => {
  for (const html of [
    '<table><tr><td>x</td></tr></table>',
    '<style>p{color:red}</style><p>x</p>',
    '<div style="background:#f00">x</div>',
    '<p style="color: #333">x</p>',
    '<body bgcolor="#fff">x</body>',
    '<font color="red">x</font>',
    '<p><img src="https://a.test/logo.png"></p>',
  ]) assert.equal(isSimpleEmailHtml(html), false, html)
})

const body = await readFile(new URL('../src/lib/components/viewer/EmailBody.svelte', import.meta.url), 'utf8')
test('bubbles render simple HTML in the app colours, not on a white sheet', () => {
  assert.match(body, /isSimpleEmailHtml\(/)
  assert.match(body, /getPropertyValue\('--text'\)/)
})
