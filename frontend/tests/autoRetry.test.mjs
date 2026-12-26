// The list's own retries after a failed load, and the limit on a stalled one.
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { loadModule } from './support/loadModule.mjs'

const { AutoRetry } = await loadModule('components/list/autoRetry.svelte.ts')
const { withLoadTimeout, isTransientLoadError } = await loadModule('list/loadFailure.ts')
const clock = t => { t.mock.timers.enable({ apis: ['setInterval', 'setTimeout'] }); return seconds => { for (let i = 0; i < seconds; i++) t.mock.timers.tick(1000) } }
const always = () => true

test('it counts down and tries again, then waits longer each time', t => {
  const wait = clock(t), retry = new AutoRetry()
  let tries = 0
  retry.start(always, () => { tries += 1 })
  assert.equal(retry.secondsLeft, 10)
  wait(9)
  assert.deepEqual([retry.secondsLeft, tries], [1, 0])
  wait(1)
  assert.deepEqual([retry.secondsLeft, tries], [null, 1])
  wait(60)
  assert.equal(tries, 1, 'one failure, one try')
  retry.start(always, () => {})
  assert.equal(retry.secondsLeft, 30)
  retry.start(always, () => {})
  assert.equal(retry.secondsLeft, 60)
})

test('a view that changed meanwhile ends the countdown without a try', t => {
  const wait = clock(t), retry = new AutoRetry()
  let wanted = true
  retry.start(() => wanted, () => assert.fail('must not load'))
  wait(3); wanted = false; wait(1)
  assert.equal(retry.secondsLeft, null)
  wait(60)
})

test('trying by hand keeps the longer wait; a load that came through brings the short one back', t => {
  const wait = clock(t), retry = new AutoRetry()
  retry.start(always, () => assert.fail('stopped'))
  retry.stop(); wait(60)
  retry.start(always, () => {})
  assert.equal(retry.secondsLeft, 30)
  retry.succeeded()
  assert.equal(retry.secondsLeft, null)
  retry.start(always, () => {})
  assert.equal(retry.secondsLeft, 10)
})

test('a new failure replaces the running countdown', t => {
  const wait = clock(t), retry = new AutoRetry(), tries = []
  retry.start(always, () => tries.push('first')); wait(5)
  retry.start(always, () => tries.push('second')); wait(30)
  assert.deepEqual(tries, ['second'])
})

test('a stalled load fails as a timeout, which the list retries; an answer in time passes through', async t => {
  t.mock.timers.enable({ apis: ['setTimeout'] })
  const stalled = withLoadTimeout(new Promise(() => {}), 'conversation list')
  t.mock.timers.tick(12_000)
  await assert.rejects(stalled, error => error.message === 'conversation list timed out' && isTransientLoadError(error))
  assert.equal(await withLoadTimeout(Promise.resolve(3), 'count', 10), 3)
  await assert.rejects(withLoadTimeout(Promise.reject(new Error('gone')), 'count', 10), /gone/)
})
