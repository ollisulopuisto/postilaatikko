/** Where a floating window is: its top left corner, in pixels of the app's window. */
export interface Place { x: number; y: number }
export interface Size { width: number; height: number }

/** So much of the title row stays in sight, to take hold of it again. At its
 * right end are a search field and the close button, which do not drag. */
const REACH = { width: 320, height: 44 }

/** The nearest place from which the window can still be dragged back. */
export function withinReach(place: Place, width: number, view: Size): Place {
  const keep = Math.min(REACH.width, width)
  return {
    x: Math.round(Math.max(keep - width, Math.min(place.x, view.width - keep))),
    y: Math.round(Math.max(0, Math.min(place.y, view.height - REACH.height))),
  }
}

/** All of it inside the app, as far as it fits. */
export function whollyInside(place: Place, size: Size, view: Size): Place {
  return {
    x: Math.round(Math.max(0, Math.min(place.x, view.width - size.width))),
    y: Math.round(Math.max(0, Math.min(place.y, view.height - size.height))),
  }
}

export function isInside(place: Place, size: Size, view: Size): boolean {
  return place.x >= 0 && place.y >= 0 && place.x + size.width <= view.width && place.y + size.height <= view.height
}

/** Where it opens the first time: in the middle, a little above the centre. */
export function firstPlace(width: number, view: Size): Place {
  return { x: Math.round((view.width - width) / 2), y: Math.round(Math.max(16, view.height / 2 - 320)) }
}

export function savedPlace(key: string): Place | null {
  try {
    const { x, y } = JSON.parse(localStorage.getItem(key) ?? 'null') ?? {}
    return Number.isFinite(x) && Number.isFinite(y) ? { x, y } : null
  } catch {
    return null
  }
}

export function savePlace(key: string, place: Place) {
  try { localStorage.setItem(key, JSON.stringify(place)) } catch { /* opens in the middle */ }
}
