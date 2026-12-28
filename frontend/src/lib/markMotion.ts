// A mark on a thing that stays, such as a star. Its coming and going is all the
// feedback there is, so it has to catch the eye (docs/motion.md): it leaps up
// large, hangs there for a moment, falls to its own size and lands with a
// squash. It stays until it is taken off, and then swells a little and is gone.
import { backOut, cubicIn, cubicOut, quadIn, sineInOut } from 'svelte/easing'
import { scale, type TransitionConfig } from 'svelte/transition'
import { currentMotion, motionTime as time } from './motionSetting.svelte'

const LEAP_SIZE = 2.8
/** The mark is drawn this many times its size and shrunk to rest (MarkIcon). A
 *  web view enlarges the picture it already has, so a small one would blur. */
export const DRAWN = 3
/** The part of `t` between two moments, as 0 to 1. */
const part = (t: number, from: number, to: number) => Math.min(1, Math.max(0, (t - from) / (to - from)))

/** Width, height and lift of the mark at a moment of its leap. */
export function leap(t: number): { x: number; y: number; lift: number } {
  if (t < 0.28) { const up = cubicOut(part(t, 0, 0.28)); return { x: LEAP_SIZE * up, y: LEAP_SIZE * up, lift: 5 * up } }
  if (t < 0.48) return { x: LEAP_SIZE, y: LEAP_SIZE, lift: 5 }
  if (t < 0.76) { const down = quadIn(part(t, 0.48, 0.76)), size = LEAP_SIZE + (1 - LEAP_SIZE) * down; return { x: size, y: size, lift: 5 * (1 - down) } }
  const squash = Math.sin(Math.PI * sineInOut(part(t, 0.76, 1)))
  return { x: 1 + 0.35 * squash, y: 1 - 0.3 * squash, lift: 0 }
}

export function markLeap(_node: Element): TransitionConfig {
  // Less motion: it grows to its size and does not leap.
  if (currentMotion() === 'subtle') return { duration: 160, css: t => `transform: scale(${cubicOut(t) / DRAWN});` }
  return {
    duration: time(620),
    css: t => { const { x, y, lift } = leap(t); return `transform: translateY(${-lift}px) scale(${x / DRAWN}, ${y / DRAWN}); z-index: 40;` },
  }
}

export function markGone(_node: Element): TransitionConfig {
  return {
    duration: time(260),
    // Told backwards: `u` runs from 0 to 1 as the mark goes.
    css: (_t, u) => `transform: scale(${(u < 0.35 ? 1 + 0.4 * cubicOut(u / 0.35) : 1.4 * (1 - cubicIn(part(u, 0.35, 1)))) / DRAWN});`,
  }
}

/** The same for what changes all the time, such as the unread dot: small. */
export const markIn = (node: Element) => scale(node, { duration: time(320), easing: backOut, opacity: 1 })
export const markOut = (node: Element) => scale(node, { duration: time(200), easing: cubicIn, opacity: 1 })
