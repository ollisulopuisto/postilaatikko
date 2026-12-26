import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import test from 'node:test'
import ts from 'typescript'

const source = readFileSync(new URL('../src/lib/sendErrorMessage.ts', import.meta.url), 'utf8')
const { outputText } = ts.transpileModule(source, { compilerOptions: { module: ts.ModuleKind.ESNext, target: ts.ScriptTarget.ES2022 } })
const { sendErrorMessage } = await import(`data:text/javascript;base64,${Buffer.from(outputText).toString('base64')}`)

test('a known outcome gets its text, and any other error keeps its own words', () => {
  const translate = (key) => `<${key}>`
  assert.equal(sendErrorMessage('pendingSend.error.refused', translate), '<pendingSend.error.refused>')
  assert.equal(sendErrorMessage(new Error('pendingSend.error.uncertain'), translate), '<pendingSend.error.uncertain>')
  assert.equal(sendErrorMessage(new Error('failed to connect to smtp.example.test'), translate), 'failed to connect to smtp.example.test')
  assert.equal(sendErrorMessage('see pendingSend.error.refused for more', translate), 'see pendingSend.error.refused for more')
})
