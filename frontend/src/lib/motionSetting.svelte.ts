// Settings > Appearance > Animation (Selkeä: full, subtle or off). The choice
// is on <html data-motion>, where src/motion.css reads it. A computer that asks
// for less motion is always heard, whatever is chosen here.
import { prefersReducedMotion } from 'svelte/motion'

export type Motion = 'full' | 'subtle' | 'off'

const KEY = 'postilaatikko.motion'
let chosen = $state<Motion>('full')

const parse = (value: string | null): Motion => value === 'subtle' || value === 'off' ? value : 'full'

function show(value: Motion) {
  chosen = value
  document.documentElement.dataset.motion = value
}

/** Called once in each window; a change in another window is followed. */
export function installMotionSetting() {
  try { show(parse(localStorage.getItem(KEY))) } catch { show('full') }
  window.addEventListener('storage', event => { if (event.key === KEY) show(parse(event.newValue)) })
}

export const getMotion = () => chosen

export function setMotion(value: string) {
  const motion = parse(value)
  show(motion)
  try { localStorage.setItem(KEY, motion) } catch { /* full again next time */ }
}

/** The motion to use now: the choice, or none when the computer asks for less. */
export const currentMotion = (): Motion => prefersReducedMotion.current ? 'off' : chosen

/** A duration in milliseconds: whole, half or none. */
export function motionTime(ms: number): number {
  const motion = currentMotion()
  return motion === 'off' ? 0 : motion === 'subtle' ? ms / 2 : ms
}
