import { test } from 'node:test'
import assert from 'node:assert/strict'
import { loadModule } from './support/loadModule.mjs'

globalThis.window = { matchMedia: () => ({ matches: false, addEventListener() {}, removeEventListener() {} }) }
const { leap } = await loadModule('markMotion.ts')

test('a mark leaps up large, hangs, falls to its own size and lands with a squash', () => {
  assert.deepEqual(leap(0), { x: 0, y: 0, lift: 0 })
  for (const t of [0.28, 0.38, 0.47]) assert.deepEqual(leap(t), { x: 2.8, y: 2.8, lift: 5 }, `hangs at ${t}`)
  const fall = [0.5, 0.6, 0.7, 0.75].map(t => leap(t).x)
  assert.ok(fall.every((size, i) => i === 0 || size < fall[i - 1]), String(fall))
  assert.ok(fall[0] - fall[1] < fall[1] - fall[2], 'it falls faster and faster')
  const landing = leap(0.88)
  assert.ok(landing.x > 1.3 && landing.y < 0.75, JSON.stringify(landing))
  const end = leap(1)
  assert.ok(Math.abs(end.x - 1) < 1e-9 && Math.abs(end.y - 1) < 1e-9 && end.lift === 0)
})
