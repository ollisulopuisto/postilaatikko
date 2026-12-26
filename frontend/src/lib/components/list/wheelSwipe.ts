// Two fingers sideways on a trackpad, over a row of the mail list. One listener
// on the list reads the wheel for all its rows, and it is passive: a listener on
// each row made WebKit work on every move, and wait for the page on every scroll.
export type SwipeKind = 'select' | 'delete'

const FIRE_PX = 60             // sideways travel that counts as a swipe
const COOLDOWN_MS = 500        // swallows the momentum after a swipe
const LINE_PX = 16             // a delta in lines (deltaMode 1), in px
const DOMINANCE = 2            // sideways must beat up and down by this factor
const MIN_EVENTS = 3           // one notch of a mouse (about 126 px) cannot swipe
const QUIET_MS = 300           // sideways drift this soon after scrolling is not a swipe
const PAUSE_MS = 350           // a longer pause starts over

const rows = new WeakMap<Element, (kind: SwipeKind) => void>()

/** The row's own part: what a swipe over it does. */
export function swipeableRow(row: Element, onSwipe: (kind: SwipeKind) => void): void {
  rows.set(row, onSwipe)
}

export function wheelSwipes(list: HTMLElement): { destroy: () => void } {
  let row: Element | undefined
  // Fingers to the right count up (select), to the left down (delete).
  let travel = 0, events = 0, lastAt = 0
  let lastScrollAt = 0, cooldownUntil = 0

  function rowOf(target: EventTarget | null): Element | undefined {
    for (let node = target as Element | null; node && node !== list; node = node.parentElement) {
      if (rows.has(node)) return node
    }
    return undefined
  }

  function onWheel(event: WheelEvent): void {
    const now = Date.now()
    if (now < cooldownUntil) return
    // Shift and the wheel is how a mouse scrolls sideways, never a swipe.
    if (event.shiftKey || Math.abs(event.deltaX) <= DOMINANCE * Math.abs(event.deltaY)) {
      lastScrollAt = now
      travel = events = 0
      return
    }
    if (now - lastScrollAt < QUIET_MS) return
    const over = rowOf(event.target)
    const px = event.deltaMode === 1 ? event.deltaX * LINE_PX : event.deltaX
    // Another row, another direction or a pause: a new movement.
    if (over !== row || px * travel < 0 || now - lastAt > PAUSE_MS) travel = events = 0
    row = over
    lastAt = now
    travel += px
    events += 1
    if (!row || events < MIN_EVENTS || Math.abs(travel) < FIRE_PX) return
    const kind = travel > 0 ? 'select' : 'delete'
    travel = events = 0
    cooldownUntil = now + COOLDOWN_MS
    rows.get(row)?.(kind)
  }

  list.addEventListener('wheel', onWheel, { passive: true })
  return { destroy: () => list.removeEventListener('wheel', onWheel) }
}
