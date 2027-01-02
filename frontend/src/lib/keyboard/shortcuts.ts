// Shared keyboard shortcut predicates — single source of truth for "what key
// combination matches what action." Consumed by both Aerion's mail UI handler
// (App.svelte) and by extension UI components in the kit (frontend/src/lib/
// components/kit/).
//
// Implementation per consumer stays separate: mail's handler dispatches to
// mail component refs; kit components handle their own keys locally via
// tabindex + stopPropagation. The bridge is THIS file — rebinding a key
// changes exactly one place.

// Modifier-state helpers. Exported so extension shortcut files
// (extensions/<name>/frontend/keyboard/shortcuts.ts) compose their predicates
// against the SAME helpers mail and the kit use — single convention for
// "no modifiers," "ctrl-or-cmd," "alt only" across the whole app.
export function noMods(e: KeyboardEvent): boolean {
  return !e.ctrlKey && !e.metaKey && !e.altKey && !e.shiftKey
}

export function ctrlOrMeta(e: KeyboardEvent): boolean {
  return (e.ctrlKey || e.metaKey) && !e.altKey
}

export function altOnly(e: KeyboardEvent): boolean {
  return e.altKey && !e.ctrlKey && !e.metaKey
}

// List/pane navigation — shared between mail's MessageList AND kit's ListPane,
// and mail's Sidebar AND kit's SourceSidebar.
export const LIST_NEXT = (e: KeyboardEvent): boolean =>
  ((e.key === 'j' || e.key === 'ArrowDown') && !e.ctrlKey && !e.metaKey && !e.altKey && !e.shiftKey) ||
  // Mod+Shift+] — the produced character varies by layout (Shift+] is '}' on
  // US keyboards), and on some layouts ']' itself needs AltGr/Option, so Alt
  // is deliberately allowed (ctrlOrMeta would reject it).
  ((e.ctrlKey || e.metaKey) && e.shiftKey && (e.key === ']' || e.key === '}'))

export const LIST_PREV = (e: KeyboardEvent): boolean =>
  ((e.key === 'k' || e.key === 'ArrowUp') && !e.ctrlKey && !e.metaKey && !e.altKey && !e.shiftKey) ||
  ((e.ctrlKey || e.metaKey) && e.shiftKey && (e.key === '[' || e.key === '{'))

// Shift+J / Shift+K / Shift+Down / Shift+Up — select with checkbox toggle.
// Note: 'J' (capital) is what shift+j produces; ArrowDown stays the same key
// but with shiftKey set. Cover both forms.
export const LIST_NEXT_CHECK = (e: KeyboardEvent): boolean =>
  e.shiftKey && !e.ctrlKey && !e.metaKey && !e.altKey &&
  (e.key === 'J' || e.key === 'j' || e.key === 'ArrowDown')

export const LIST_PREV_CHECK = (e: KeyboardEvent): boolean =>
  e.shiftKey && !e.ctrlKey && !e.metaKey && !e.altKey &&
  (e.key === 'K' || e.key === 'k' || e.key === 'ArrowUp')

// Jump to first / last item in a list — g / Shift+G (vim-style)
export const LIST_FIRST = (e: KeyboardEvent): boolean =>
  e.key === 'g' && noMods(e)

export const LIST_LAST = (e: KeyboardEvent): boolean =>
  e.shiftKey && !e.ctrlKey && !e.metaKey && !e.altKey && (e.key === 'G' || e.key === 'g')

// Space, or T for "target" / "tähtää": the mail keys then act on this row. Not X,
// which cuts in the owner's other app (owner 2027-01-01).
export const LIST_TOGGLE_CHECK = (e: KeyboardEvent): boolean =>
  (e.key === ' ' || e.key === 't') && noMods(e)

// Enter / o — open the focused list item (Enter or 'o' for Gmail parity)
export const LIST_OPEN = (e: KeyboardEvent): boolean =>
  (e.key === 'Enter' || e.key === 'o') && noMods(e)

export const LIST_SELECT_ALL = (e: KeyboardEvent): boolean =>
  e.key.toLowerCase() === 'a' && ctrlOrMeta(e) && !e.shiftKey

// Delete/Backspace on the focused row. Matches mail's App.svelte behavior
// (both keys trigger delete intent). Consumers MUST stopPropagation so the
// global mail handler doesn't ALSO fire on the focused mail message.
export const LIST_DELETE = (e: KeyboardEvent): boolean =>
  (e.key === 'Delete' || e.key === 'Backspace') && !e.ctrlKey && !e.metaKey && !e.altKey && !e.shiftKey

// Message history is Cmd-only. Text fields retain native line-start/end keys.
export const HISTORY_BACK = (e: KeyboardEvent): boolean =>
  e.metaKey && !e.ctrlKey && !e.altKey && !e.shiftKey && e.key === 'ArrowLeft'
export const HISTORY_FORWARD = (e: KeyboardEvent): boolean =>
  e.metaKey && !e.ctrlKey && !e.altKey && !e.shiftKey && e.key === 'ArrowRight'

// Pane focus cycling — F6 / Shift+F6 from anywhere, text fields included
// (Selkeä), and Alt+H/L / Alt+Left/Right.
export const PANE_KEY = (e: KeyboardEvent): boolean =>
  e.key === 'F6' && !e.altKey && !e.ctrlKey && !e.metaKey

export const PANE_FOCUS_NEXT = (e: KeyboardEvent): boolean =>
  (PANE_KEY(e) && !e.shiftKey) || (altOnly(e) && (e.key === 'l' || e.key === 'ArrowRight'))

export const PANE_FOCUS_PREV = (e: KeyboardEvent): boolean =>
  (PANE_KEY(e) && e.shiftKey) || (altOnly(e) && (e.key === 'h' || e.key === 'ArrowLeft'))

// Folder/source navigation within a sidebar — Alt+Up/Down / Alt+J/K
export const SIDEBAR_NEXT = (e: KeyboardEvent): boolean =>
  altOnly(e) && (e.key === 'j' || e.key === 'ArrowDown')

export const SIDEBAR_PREV = (e: KeyboardEvent): boolean =>
  altOnly(e) && (e.key === 'k' || e.key === 'ArrowUp')

// Jump to first / last visible sidebar item — Alt+G / Alt+Shift+G
export const SIDEBAR_FIRST = (e: KeyboardEvent): boolean =>
  altOnly(e) && e.key === 'g'

export const SIDEBAR_LAST = (e: KeyboardEvent): boolean =>
  altOnly(e) && e.shiftKey && (e.key === 'G' || e.key === 'g')

// Move/Copy folder-picker dialog for the focused message-list row — v (Gmail) or Alt+M / Alt+C
export const LIST_MOVE_TO = (e: KeyboardEvent): boolean =>
  (altOnly(e) && e.key === 'm') || (e.key === 'v' && noMods(e))

export const LIST_COPY_TO = (e: KeyboardEvent): boolean =>
  altOnly(e) && e.key === 'c'

// Next / previous account in the move and copy dialog — Mod+D / Mod+Shift+D
// (owner 2027-01-01). The same keys belong to the list, which a dialog keeps out.
export const PICKER_NEXT_ACCOUNT = (e: KeyboardEvent): boolean =>
  ctrlOrMeta(e) && !e.shiftKey && e.key.toLowerCase() === 'd'

export const PICKER_PREV_ACCOUNT = (e: KeyboardEvent): boolean =>
  ctrlOrMeta(e) && e.shiftKey && e.key.toLowerCase() === 'd'

// A symbol is identified by its produced character, not the physical key.
// On Finnish macOS Option+3 produces #; on other platforms AltGr may also
// report Ctrl+Alt. Ordinary Ctrl+Alt combinations remain reserved.
export function LAYOUT_SYMBOL(e: KeyboardEvent): boolean {
  if (!['#', '/', '!', '?'].includes(e.key) || e.metaKey) return false
  if (!e.altKey) return !e.ctrlKey
  return !e.ctrlKey || !!e.getModifierState?.('AltGraph')
}

// Shift may be needed to type # on some layouts; it must not turn Trash into
// permanent deletion. Shift+Delete / Shift+Backspace retain their meaning.
export function PERMANENT_DELETE(e: KeyboardEvent): boolean {
  return e.shiftKey && e.key !== '#'
}

// `?` — open the keyboard shortcuts overlay. Shift is not checked: `?` needs
// Shift on most layouts (Shift+/ on US, Shift++ on Finnish), and e.key already
// reflects the layout.
export const SHORTCUTS_HELP = (e: KeyboardEvent): boolean =>
  (e.key === '?' && LAYOUT_SYMBOL(e)) ||
  // Cmd/Ctrl+/ — the common "show shortcuts" chord. Shift is not excluded:
  // '/' needs Shift on several layouts (Shift+7 on Finnish).
  (ctrlOrMeta(e) && !e.altKey && e.key === '/')

function macPalettePlatform(): boolean {
  return typeof navigator !== 'undefined' && /mac/i.test(navigator.platform || navigator.userAgent || '')
}

// Command on Mac, Control elsewhere: K opens the palette (P prints).
// Archive is plain `e` (archive and mark as read); no Ctrl/Cmd chord archives.
export const COMMAND_PALETTE = (e: KeyboardEvent, mac = macPalettePlatform()): boolean =>
  (mac ? e.metaKey && !e.ctrlKey : ctrlOrMeta(e)) && !e.altKey && (e.key === 'k' || e.key === 'K')

// `m` — toggle read/unread of the message target. Modifiers are excluded so
// Alt+M (move to folder) and the Ctrl/Cmd shortcuts keep their own meaning.
export const LIST_TOGGLE_READ = (e: KeyboardEvent): boolean =>
  e.key === 'm' && noMods(e)

// Convenience: namespace export for predicates that the kit imports as a group.
export const KEY = {
  HISTORY_BACK,
  HISTORY_FORWARD,
  LIST_NEXT,
  LIST_PREV,
  LIST_NEXT_CHECK,
  LIST_PREV_CHECK,
  LIST_FIRST,
  LIST_LAST,
  LIST_TOGGLE_CHECK,
  LIST_OPEN,
  LIST_SELECT_ALL,
  LIST_DELETE,
  PANE_FOCUS_NEXT,
  PANE_FOCUS_PREV,
  SIDEBAR_NEXT,
  SIDEBAR_PREV,
  SIDEBAR_FIRST,
  SIDEBAR_LAST,
  LIST_MOVE_TO,
  LIST_COPY_TO,
  PICKER_NEXT_ACCOUNT,
  PICKER_PREV_ACCOUNT,
  SHORTCUTS_HELP,
  COMMAND_PALETTE,
  LIST_TOGGLE_READ,
}

// matchesAny is a small helper for cases where several predicates should be
// treated as the same logical action.
export function matchesAny(e: KeyboardEvent, defs: Array<(e: KeyboardEvent) => boolean>): boolean {
  return defs.some(def => def(e))
}
