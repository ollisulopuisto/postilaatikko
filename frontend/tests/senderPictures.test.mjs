// Photos and logos for the senders on screen, on the module the list uses.
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { setTimeout as wait } from 'node:timers/promises'
import { loadModule } from './support/loadModule.mjs'

const calls = []
let photos = async () => []
globalThis.window = { runtime: { EventsOnMultiple: () => () => {} }, go: { app: { App: new Proxy({}, { get: (_, name) => async (...args) => { calls.push([name, ...args]); return /Photo/.test(name) ? photos(...args) : [] } }) } } }
const { ensureSenderPictures, ownAddresses } = await loadModule('components/list/senderPictures.ts')
const own = ownAddresses([{ account: { email: ' Me@Own.test ' } }, { account: { email: '' } }])
const rows = (...emails) => emails.map(email => ({ participants: [{ email }] }))
const logos = () => calls.splice(0).filter(([name]) => name === 'GetSenderLogos').map(([, domains]) => domains)

test('own addresses are compared without case or spaces, and empty ones are left out', () => assert.deepEqual([...own], ['me@own.test']))

test('own mail never asks for a company logo', async () => {
  ensureSenderPictures([...rows('me@own.test', 'a@shop-one.test'), {}, { participants: [] }], own)
  await wait(20)
  assert.deepEqual(logos(), [['shop-one.test']])
})

test('a failed photo lookup does not keep the logos away', async () => {
  photos = async () => { throw new Error('no contacts') }
  ensureSenderPictures(rows('b@shop-two.test'), own)
  await wait(20)
  assert.deepEqual(logos(), [['shop-two.test']])
})
