const MARGIN = 8

/** Keep the composer inside its area. `box` is where it sits undisplaced; a
 * box larger than the area keeps its top left corner, where the title is. */
export function clampDockOffset(
  offset: { x: number; y: number },
  box: { left: number; top: number; width: number; height: number },
  area: { width: number; height: number },
): { x: number; y: number } {
  const axis = (value: number, start: number, size: number, limit: number) =>
    Math.max(MARGIN - start, Math.min(value, limit - MARGIN - size - start))
  return { x: axis(offset.x, box.left, box.width, area.width), y: axis(offset.y, box.top, box.height, area.height) }
}
