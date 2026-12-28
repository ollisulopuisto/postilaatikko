export interface SelectionRow { top: number; bottom: number; checked: boolean }
export interface SelectionRun { top: number; bottom: number }
// Cards stand a few pixels apart; a group's heading takes more room than this.
const CARD_GAP = 8

// Geometry describes the checked object, never the hovered row or
// the mail between that is not ticked.
export function selectionRuns(rows: readonly SelectionRow[]): SelectionRun[] {
  const runs: SelectionRun[] = []
  let current: SelectionRun | undefined
  for (const row of rows) {
    if (!row.checked) { current = undefined; continue }
    if (current && row.top <= current.bottom + CARD_GAP) current.bottom = row.bottom
    else { current = {top: row.top, bottom: row.bottom}; runs.push(current) }
  }
  return runs
}
