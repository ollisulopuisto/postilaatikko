import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'

const read = path => readFile(new URL(path, import.meta.url), 'utf8')

test('every window of the app follows the Animation setting', async () => {
  for (const file of ['main', 'composerMain', 'mailWindow', 'reader']) {
    assert.match(await read(`../src/${file}.ts`), /^ +installMotionSetting\(\)$/m, file)
  }
})
