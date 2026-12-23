/** A view-local header snapshot. Passive updates refresh row data, never membership/order. */
export interface FrozenOrder<T> {
  baseline: T[]
  latest: T[]
  live: T[]
  /** Rows a re-sort would add, remove or move. */
  changed: string[]
  /** The part of `changed` that is new mail: a new row, or a newer message in a known one. */
  fresh: string[]
}
export function freezeOrder<T>(rows: T[], clone: (row: T) => T): FrozenOrder<T> {
  return { baseline: rows.map(clone), latest: rows, live: rows, changed: [], fresh: [] }
}
export interface FrozenRules<T> {
  /** What decides a row's place. Flags and texts update in place and do not belong here. */
  place: (row: T) => string
  /** True when `row` holds newer mail than the snapshot's `before`. */
  newer: (row: T, before: T) => boolean
  /** A row whose absence the user caused in this view, such as reading it in Unread. */
  expected?: (row: T) => boolean
  clone: (row: T) => T
}
export function updateFrozenOrder<T>(state: FrozenOrder<T>, incoming: T[], key: (row: T) => string, rules: FrozenRules<T>): FrozenOrder<T> {
  const before = new Map(state.baseline.map(row => [key(row), row]))
  const after = new Map(incoming.map(row => [key(row), row]))
  // Older mail below the last known row only fills the end of the page, for
  // example after a removal. It takes its place at the end without notice.
  let lastKnown = -1
  incoming.forEach((row, index) => { if (before.has(key(row))) lastKnown = index })
  const filling = lastKnown < 0 ? [] : incoming.slice(lastKnown + 1)
  const arrivals = incoming.filter((row, index) => index < lastKnown || lastKnown < 0).filter(row => !before.has(key(row)))
  const changed = new Set(arrivals.map(key))
  const fresh = new Set(changed)
  // The list loads one page. When new rows arrive at the top of a full page,
  // the same number of oldest rows fall off its end: they moved past the page,
  // they did not change. Counting them doubled "N new or changed".
  const pushedOff = new Set<string>()
  if (incoming.length >= state.baseline.length) {
    for (let i = state.baseline.length - 1; i >= 0 && pushedOff.size < arrivals.length; i--) {
      const id = key(state.baseline[i])
      if (after.has(id)) break
      pushedOff.add(id)
    }
  }
  const shown = new Map(state.live.map(row => [key(row), row]))
  for (const [id, row] of before) {
    const now = after.get(id)
    if (now === undefined) {
      if (!pushedOff.has(id) && !rules.expected?.(shown.get(id) ?? row)) changed.add(id)
    } else if (rules.place(now) !== rules.place(row)) {
      changed.add(id)
      if (rules.newer(now, row)) fresh.add(id)
    }
  }
  // A date/sort-key change can reorder equal-looking rows too.
  const baselineKeys = state.baseline.map(key)
  const known = incoming.map(key).filter(id => before.has(id))
  if (known.length === baselineKeys.length) known.forEach((id, index) => { if (id !== baselineKeys[index]) changed.add(id) })
  const live = new Map([...shown].filter(([id]) => before.has(id)))
  for (const row of incoming) live.set(key(row), row)
  return { baseline: filling.length ? [...state.baseline, ...filling.map(rules.clone)] : state.baseline, latest: incoming, live: [...live.values()], changed: [...changed], fresh: [...fresh] }
}
export function frozenRows<T>(state: FrozenOrder<T>, key: (row: T) => string): T[] {
  const latest = new Map(state.live.map(row => [key(row), row]))
  return state.baseline.map(row => latest.get(key(row)) ?? row)
}
/** Explicit pagination appends rows without releasing existing positions. */
export function appendFrozenRows<T>(state: FrozenOrder<T>, incoming: T[], key: (row: T) => string, clone: (row: T) => T): FrozenOrder<T> {
  const known = new Set(state.baseline.map(key))
  const added = incoming.filter(row => !known.has(key(row)))
  const addedKeys = new Set(added.map(key))
  const live = new Map(state.live.filter(row => known.has(key(row))).map(row => [key(row), row]))
  for (const row of incoming) live.set(key(row), row)
  const keep = (id: string) => !addedKeys.has(id)
  return { baseline: [...state.baseline, ...added.map(clone)], latest: incoming, live: [...live.values()], changed: state.changed.filter(keep), fresh: state.fresh.filter(keep) }
}
/** Rows known to be gone leave the snapshot at once. Nothing else moves. */
export function dropFrozenRows<T>(state: FrozenOrder<T>, ids: ReadonlySet<string>, key: (row: T) => string): FrozenOrder<T> {
  const keep = (row: T) => !ids.has(key(row)), keepId = (id: string) => !ids.has(id)
  return { baseline: state.baseline.filter(keep), latest: state.latest.filter(keep), live: state.live.filter(keep), changed: state.changed.filter(keepId), fresh: state.fresh.filter(keepId) }
}
/** Puts dropped rows back where they were, lowest index first. */
export function restoreFrozenRows<T>(state: FrozenOrder<T>, rows: { row: T; index: number }[], key: (row: T) => string, clone: (row: T) => T): FrozenOrder<T> {
  const present = new Set(state.baseline.map(key))
  const baseline = [...state.baseline], latest = [...state.latest], live = [...state.live]
  for (const { row, index } of [...rows].sort((a, b) => a.index - b.index)) {
    if (present.has(key(row))) continue
    baseline.splice(Math.min(index, baseline.length), 0, clone(row))
    if (!latest.some(item => key(item) === key(row))) latest.splice(Math.min(index, latest.length), 0, row)
    if (!live.some(item => key(item) === key(row))) live.push(row)
  }
  const back = new Set(rows.map(item => key(item.row)))
  return { baseline, latest, live, changed: state.changed.filter(id => !back.has(id)), fresh: state.fresh.filter(id => !back.has(id)) }
}
