// Where the window drawn over the app's own may be: it can always be dragged back.
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { firstPlace, isInside, whollyInside, withinReach } from '../src/lib/components/ui/floating-window/place.ts'

const view = { width: 1000, height: 700 }

test('a window inside the app stays where it is put', () => {
  assert.deepEqual(withinReach({ x: 120, y: 60 }, 680, view), { x: 120, y: 60 })
})

test('its title row stays in sight on every side', () => {
  assert.deepEqual(withinReach({ x: -5000, y: -5000 }, 680, view), { x: -360, y: 0 })
  assert.deepEqual(withinReach({ x: 5000, y: 5000 }, 680, view), { x: 680, y: 656 })
})

test('a window narrower than what must be in sight stays whole', () => {
  assert.deepEqual(withinReach({ x: -50, y: 0 }, 300, { width: 320, height: 500 }), { x: 0, y: 0 })
  assert.deepEqual(withinReach({ x: 90, y: 0 }, 300, { width: 320, height: 500 }), { x: 20, y: 0 })
})

test('it opens in the middle, and below the top of a low window', () => {
  assert.deepEqual(firstPlace(680, view), { x: 160, y: 30 })
  assert.deepEqual(firstPlace(680, { width: 700, height: 400 }), { x: 10, y: 16 })
})

test('it can be brought wholly inside, from the top left when it does not fit', () => {
  const size = { width: 468, height: 580 }
  assert.deepEqual(whollyInside({ x: 210, y: 400 }, size, { width: 500, height: 800 }), { x: 32, y: 220 })
  assert.deepEqual(whollyInside({ x: -40, y: 90 }, size, { width: 500, height: 400 }), { x: 0, y: 0 })
  assert.equal(isInside({ x: 210, y: 80 }, size, { width: 1100, height: 800 }), true)
  assert.equal(isInside({ x: -1, y: 80 }, size, { width: 1100, height: 800 }), false)
  assert.equal(isInside({ x: 700, y: 80 }, size, { width: 1100, height: 800 }), false)
})
