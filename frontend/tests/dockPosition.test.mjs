import { test } from 'node:test'
import assert from 'node:assert/strict'
import { clampDockOffset } from '../src/lib/components/composer/dockPosition.ts'
const area = { width: 1000, height: 700 }
const box = { left: 380, top: 140, width: 600, height: 540 }
test('the composer moves freely inside its area and stops at the edges', () => {
  assert.deepEqual(clampDockOffset({ x: -100, y: -50 }, box, area), { x: -100, y: -50 })
  assert.deepEqual(clampDockOffset({ x: -9999, y: -9999 }, box, area), { x: -372, y: -132 })
  assert.deepEqual(clampDockOffset({ x: 9999, y: 9999 }, box, area), { x: 12, y: 12 })
})
test('a composer larger than the area keeps its title in reach', () => {
  assert.deepEqual(clampDockOffset({ x: 0, y: 0 }, { ...box, top: -40, height: 740 }, area), { x: 0, y: 48 })
})
