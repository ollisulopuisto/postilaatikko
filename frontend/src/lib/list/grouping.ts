// List grouping (#448): ⌘⇧D switches between by day and by sender. The
// removed "priority" grouping (Tärkeys) falls back to by day.

export type GroupingMode = 'chronological' | 'categories'

export const GROUPING_MODES: GroupingMode[] = ['chronological', 'categories']

export function parseGroupingMode(raw: string | null | undefined): GroupingMode {
  return raw === 'categories' ? 'categories' : 'chronological'
}

export function nextGroupingMode(mode: GroupingMode): GroupingMode {
  return mode === 'categories' ? 'chronological' : 'categories'
}
