// Keyboard shortcut registry — the descriptive half of keyboard handling.
//
// shortcuts.ts answers "does this KeyboardEvent match action X?". This file
// answers "what is action X called, which keys trigger it, and where does it
// apply?". The shortcuts overlay (components/shortcuts/ShortcutsDialog.svelte)
// and the tooltip / menu hint helpers (./format.ts) both read from here, so a
// label or key change shows up everywhere at once.
//
// Drift protection (frontend/tests/shortcutRegistry.test.mjs, run by
// `npm run check`):
//   - `predicates`: every displayed combo is turned into a synthetic event and
//     must satisfy one of the listed predicates (Mod combos are tried with
//     Command on Mac, both Ctrl and Cmd elsewhere); each predicate must
//     accept a displayed combo; every predicate exported from a KEY map must be described here.
//   - `inline`: bindings still written as switch cases inside App.svelte's
//     handleGlobalKeyDown or Composer.svelte's handleKeyDown name the key
//     literals they are bound by. Every listed literal must occur in that
//     handler, and every key literal in the handler must be listed by an
//     entry, so adding or removing a case without updating this file fails.
//   - `external`: bindings owned by a third-party library (TipTap formatting)
//     that the test cannot inspect. Keep these rare.
//
// Reuse by other surfaces: `id` is a stable action id, not a key name, and
// each entry carries the action's i18n label and (where it has one) the icon
// the GUI already uses for it. Menus, tooltips and a future contextual or
// selection toolbar should look actions up here (getShortcut / getShortcuts,
// plus withShortcut / ShortcutHint for the key label) instead of keeping
// their own label + key tables. Adding a toolbar button for an action with a
// shortcut is then one id reference.
//
// Extensions describe their own shortcuts in
// extensions/<name>/frontend/keyboard/registry.ts (default export of type
// ExtensionShortcutRegistry). They are discovered with import.meta.glob, the
// same file-drop convention extension i18n uses.
//
// Combo syntax: modifier tokens joined with '+', key last. Modifiers:
//   Mod   — Ctrl, or Cmd on macOS. Only use when the handler accepts
//           the displayed platform modifier (Command on Mac, Control elsewhere).
//   Ctrl  — Control on every platform (e.g. Ctrl+Tab, which macOS reserves
//           as Cmd+Tab).
//   Meta  — Cmd only (macOS-specific bindings).
//   Alt, Shift.
// Keys: a single character ('r', '?', ',', '`'), or one of ArrowUp,
// ArrowDown, ArrowLeft, ArrowRight, Enter, Space, Escape, Tab, Backspace,
// Delete, ContextMenu, RightAlt, LeftAlt. Letters are written lowercase;
// Shift is spelled out (Shift+g).

import { KEY } from './shortcuts'

export type ShortcutPredicate = (e: KeyboardEvent) => boolean

/** Rail panes. 'mail' is the host; others are extension ids. */
export type ShortcutPane = string

export interface ShortcutInlineBinding {
  file: 'App.svelte' | 'Composer.svelte'
  /** Key literals exactly as they appear in the handler (case 'x': / === 'x'). */
  keys: string[]
}

export interface ShortcutDef {
  /** Stable id, used by hint helpers: e.g. 'mail.reply'. */
  id: string
  /** i18n key of the action's name: the one text every button, menu, tab
   * and toast uses for this command (owner 2026-12-11: no other key may
   * name the same command). */
  label: string
  /** i18n key of extra detail shown only where there is room for it (the
   * command palette and shortcut help), e.g. "again to cancel". */
  hint?: string
  /** Group id (see ShortcutGroupDef). */
  group: string
  /** Alternative combos; the first is the one shown in tooltips. */
  combos: string[]
  /** Iconify icon the GUI uses for this action (for toolbars / menus). */
  icon?: string
  /** Rail panes where the binding is active; omit for every pane. */
  panes?: ShortcutPane[]
  /** Only exists on macOS (e.g. Cmd+, for Preferences). */
  macOnly?: boolean
  predicates?: ShortcutPredicate[]
  inline?: ShortcutInlineBinding
  /** Key is matched by resolveShortcut() (dispatch.ts); the host runs the handler for this id. */
  dispatch?: boolean
  /** Menu the command appears in (app menu and context menu are generated from this). Mandatory; see commandMenuCoverage test. */
  menu?: 'File' | 'Edit' | 'View' | 'Mailbox' | 'Message' | 'Go' | 'Window' | 'Help'
  /** A viewer-group dispatch entry that also applies while the list or sidebar has focus (reader commands that never depended on pane focus). */
  anyFocus?: boolean
  /** Combos of a dispatch entry that host code still handles directly (migration pending); resolveShortcut ignores them. */
  legacy?: string[]
  /** Name of the library that owns the binding, when neither of the above. */
  external?: string
}

export interface ShortcutGroupDef {
  id: string
  /** i18n key of the group heading. */
  label: string
}

export interface ExtensionShortcutRegistry {
  /** Extension id as used by the rail (getActiveExtension()). */
  extensionId: string
  groups: ShortcutGroupDef[]
  shortcuts: ShortcutDef[]
  /** Predicate map the extension registers, checked for coverage. */
  predicates: Record<string, ShortcutPredicate>
}

export type CommandCategory =
  | 'commandPalette.categories.mail'
  | 'commandPalette.categories.view'
  | 'commandPalette.categories.settings'
  | 'commandPalette.categories.general'
  | 'commandPalette.categories.navigation'

export interface CommandDefinition {
  id: string
  category?: CommandCategory
  palette?: boolean
  /** Shortcut registry supplies the localized title, icon, and displayed key. */
  shortcutId?: string
  /** Commands without a shortcut carry their own presentation. */
  titleKey?: string
  icon?: string
  dynamicTitle?: 'activeView' | 'theme'
  dynamicIcon?: 'theme'
  /** Repeatable command: the palette stays open after it runs. */
  keepOpen?: boolean
}

const MAIL: ShortcutPane[] = ['mail']

export const CORE_GROUPS: ShortcutGroupDef[] = [
  { id: 'general', label: 'shortcuts.group.general' },
  { id: 'navigation', label: 'shortcuts.group.navigation' },
  { id: 'sidebar', label: 'shortcuts.group.sidebar' },
  { id: 'messageList', label: 'shortcuts.group.messageList' },
  { id: 'messageActions', label: 'shortcuts.group.messageActions' },
  { id: 'viewer', label: 'shortcuts.group.viewer' },
  { id: 'composer', label: 'shortcuts.group.composer' },
  { id: 'lists', label: 'shortcuts.group.lists' },
]

// Core commands use the same stable IDs as shortcuts and action definitions.
// The palette derives labels/icons/keys from ShortcutDef when shortcutId is set.
export const CORE_COMMANDS = [
  { id: 'app.compose', category: 'commandPalette.categories.mail', shortcutId: 'app.compose' },
  { id: 'app.find', category: 'commandPalette.categories.mail', shortcutId: 'app.find' },
  { id: 'app.search', category: 'commandPalette.categories.mail', shortcutId: 'app.search' },
  { id: 'app.folders', category: 'commandPalette.categories.mail', shortcutId: 'app.folders' },
  { id: 'app.syncAll', category: 'commandPalette.categories.mail', shortcutId: 'app.syncAll' },
  { id: 'app.syncFolder', category: 'commandPalette.categories.mail', shortcutId: 'app.syncFolder' },
  { id: 'view.mail', category: 'commandPalette.categories.view', titleKey: 'commandPalette.categories.mail', icon: 'lucide:mail', dynamicTitle: 'activeView' },
  { id: 'view.calendar', category: 'commandPalette.categories.view', titleKey: 'commandPalette.categories.calendar', icon: 'lucide:calendar', dynamicTitle: 'activeView' },
  { id: 'view.contacts', category: 'commandPalette.categories.view', titleKey: 'commandPalette.categories.contacts', icon: 'lucide:contact', dynamicTitle: 'activeView' },
  { id: 'app.preferences', category: 'commandPalette.categories.settings', shortcutId: 'app.preferences' },
  { id: 'app.shortcuts', category: 'commandPalette.categories.general', shortcutId: 'app.shortcuts' },
  { id: 'app.about', category: 'commandPalette.categories.general', titleKey: 'menu.system_about', icon: 'lucide:info' },
  { id: 'theme.toggle', category: 'commandPalette.categories.view', icon: 'lucide:moon', dynamicTitle: 'theme', dynamicIcon: 'theme', keepOpen: true },
  { id: 'mail.reply', category: 'commandPalette.categories.mail', shortcutId: 'mail.reply' },
  { id: 'mail.replyAll', category: 'commandPalette.categories.mail', shortcutId: 'mail.replyAll' },
  { id: 'mail.forward', category: 'commandPalette.categories.mail', shortcutId: 'mail.forward' },
  { id: 'mail.archive', palette: false },
  { id: 'mail.archiveAndMarkRead', category: 'commandPalette.categories.mail', shortcutId: 'mail.archiveAndMarkRead' },
  { id: 'mail.spam', category: 'commandPalette.categories.mail', shortcutId: 'mail.spam' },
  { id: 'mail.trash', category: 'commandPalette.categories.mail', shortcutId: 'mail.trash' },
  { id: 'mail.markRead', category: 'commandPalette.categories.mail', shortcutId: 'mail.markRead', keepOpen: true },
  { id: 'mail.markUnread', category: 'commandPalette.categories.mail', shortcutId: 'mail.markUnread', keepOpen: true },
  { id: 'mail.star', category: 'commandPalette.categories.mail', shortcutId: 'mail.star', keepOpen: true },
  { id: 'app.undo', category: 'commandPalette.categories.general', shortcutId: 'app.undo', keepOpen: true },
  { id: 'focus.messageList', category: 'commandPalette.categories.navigation', titleKey: 'shortcuts.action.paneNext', icon: 'lucide:list' },
  { id: 'focus.viewer', category: 'commandPalette.categories.navigation', titleKey: 'shortcuts.action.threadFocus', icon: 'lucide:eye' },
  { id: 'focus.sidebar', category: 'commandPalette.categories.navigation', titleKey: 'shortcuts.action.folderNext', icon: 'lucide:panel-left' },
  { id: 'app.quit', category: 'commandPalette.categories.general', shortcutId: 'app.quit' },
  { id: 'mail.toggleRead', category: 'commandPalette.categories.mail', shortcutId: 'mail.toggleRead' },
  { id: 'mail.readLater', category: 'commandPalette.categories.mail', shortcutId: 'mail.readLater' },
  { id: 'mail.snooze', category: 'commandPalette.categories.mail', shortcutId: 'mail.snooze' },
  { id: 'mail.moveTo', category: 'commandPalette.categories.mail', shortcutId: 'mail.moveTo' },
  { id: 'mail.createFilter', category: 'commandPalette.categories.mail', titleKey: 'filters.createMenu', icon: 'lucide:funnel' },
  { id: 'mail.copyTo', category: 'commandPalette.categories.mail', shortcutId: 'mail.copyTo' },
  { id: 'mail.deletePermanently', palette: false, shortcutId: 'mail.deletePermanently' },
] as const satisfies readonly CommandDefinition[]

export type CoreCommandId = typeof CORE_COMMANDS[number]['id']
export type CommandId = CoreCommandId | `extension.${string}`
const commandById = new Map<string, CommandDefinition>(CORE_COMMANDS.map(command => [command.id, command] as const))

/** Look up a core command by its stable action id. */
export function getCommand(id: string): CommandDefinition | undefined {
  return commandById.get(id)
}

const app = (...keys: string[]): ShortcutInlineBinding => ({ file: 'App.svelte', keys })
const composer = (...keys: string[]): ShortcutInlineBinding => ({ file: 'Composer.svelte', keys })

export const CORE_SHORTCUTS: ShortcutDef[] = [
  // General
  { id: 'app.commandPalette', icon: 'lucide:terminal', label: 'shortcuts.action.commandPalette', group: 'general', combos: ['Mod+k'], predicates: [KEY.COMMAND_PALETTE] },
  { id: 'app.shortcuts', icon: 'lucide:keyboard', label: 'shortcuts.action.showShortcuts', group: 'general', combos: ['?', 'Mod+/'], predicates: [KEY.SHORTCUTS_HELP] },
  { id: 'app.preferences', label: 'shortcuts.action.preferences', group: 'general', combos: ['Meta+,'], macOnly: true, inline: app('Comma') },
  { id: 'app.compose', icon: 'lucide:square-pen', label: 'shortcuts.action.compose', group: 'general', combos: ['c', 'Mod+n'], panes: MAIL, dispatch: true },
  { id: 'app.search', icon: 'lucide:search', label: 'shortcuts.action.search', group: 'general', combos: ['/', 'Mod+s', 'Mod+Shift+f'], dispatch: true, inline: app('s'), legacy: ['Mod+s'] },
  { id: 'app.find', icon: 'lucide:scan-search', label: 'search.findInMessage', group: 'general', combos: ['Mod+f'], dispatch: true, menu: 'Edit', inline: app('f') },
  { id: 'app.folders', icon: 'lucide:folders', label: 'shortcuts.action.folders', group: 'general', combos: ['Mod+§'], panes: MAIL, dispatch: true },
  { id: 'app.undo', icon: 'lucide:undo-2', label: 'shortcuts.action.undo', group: 'general', combos: ['z', 'Mod+z'], panes: MAIL, dispatch: true, inline: app('z') },
  { id: 'app.syncAll', icon: 'lucide:refresh-cw', label: 'shortcuts.action.syncAll', hint: 'shortcuts.hint.syncAll', group: 'general', combos: ['Mod+Shift+a'], panes: MAIL, dispatch: true },
  { id: 'app.syncFolder', icon: 'lucide:refresh-cw', label: 'shortcuts.action.syncFolder', hint: 'shortcuts.hint.syncFolder', group: 'general', combos: ['Mod+Shift+s'], panes: MAIL, dispatch: true },
  { id: 'app.nextRail', label: 'shortcuts.action.nextRail', group: 'general', combos: ['Ctrl+Tab'], inline: app('tab') },
  { id: 'app.prevRail', label: 'shortcuts.action.prevRail', group: 'general', combos: ['Ctrl+`'], inline: app('`') },
  { id: 'app.closeTab', icon: 'lucide:x', label: 'shortcuts.action.closeTab', group: 'general', combos: ['Mod+w'], panes: MAIL, inline: app('w') },
  { id: 'app.quit', label: 'shortcuts.action.quit', group: 'general', combos: ['Mod+q'], inline: app('q') },

  { id: 'nav.historyBack', icon: 'lucide:arrow-left', label: 'messageHistory.back', group: 'navigation', combos: ['Meta+ArrowLeft'], panes: MAIL, macOnly: true, predicates: [KEY.HISTORY_BACK] },
  { id: 'nav.historyForward', icon: 'lucide:arrow-right', label: 'messageHistory.forward', group: 'navigation', combos: ['Meta+ArrowRight'], panes: MAIL, macOnly: true, predicates: [KEY.HISTORY_FORWARD] },

  // Pane and folder navigation (Alt chords work from any pane)
  { id: 'nav.paneNext', label: 'shortcuts.action.paneNext', group: 'navigation', combos: ['Alt+ArrowRight', 'Alt+l', 'F6'], predicates: [KEY.PANE_FOCUS_NEXT] },
  { id: 'nav.panePrev', label: 'shortcuts.action.panePrev', group: 'navigation', combos: ['Alt+ArrowLeft', 'Alt+h', 'Shift+F6'], predicates: [KEY.PANE_FOCUS_PREV] },
  { id: 'nav.folderNext', label: 'shortcuts.action.folderNext', group: 'navigation', combos: ['Alt+ArrowDown', 'Alt+j'], predicates: [KEY.SIDEBAR_NEXT] },
  { id: 'nav.folderPrev', label: 'shortcuts.action.folderPrev', group: 'navigation', combos: ['Alt+ArrowUp', 'Alt+k'], predicates: [KEY.SIDEBAR_PREV] },
  { id: 'nav.folderFirst', label: 'shortcuts.action.folderFirst', group: 'navigation', combos: ['Alt+g'], predicates: [KEY.SIDEBAR_FIRST] },
  { id: 'nav.folderLast', label: 'shortcuts.action.folderLast', group: 'navigation', combos: ['Alt+Shift+g'], predicates: [KEY.SIDEBAR_LAST] },
  { id: 'nav.toggleAccount', label: 'shortcuts.action.toggleAccount', group: 'navigation', combos: ['Alt+Enter'], panes: MAIL, inline: app('Enter') },
  { id: 'nav.accountPrev', label: 'shortcuts.action.accountPrev', group: 'navigation', combos: ['Mod+Alt+ArrowLeft'], panes: MAIL, dispatch: true },
  { id: 'nav.accountNext', label: 'shortcuts.action.accountNext', group: 'navigation', combos: ['Mod+Alt+ArrowRight'], panes: MAIL, dispatch: true },
  { id: 'nav.folderMenu', label: 'shortcuts.action.folderMenu', group: 'navigation', combos: ['LeftAlt+RightAlt'], panes: MAIL, inline: app('AltLeft') },

  // Sidebar (folder list focused)
  { id: 'sidebar.next', label: 'shortcuts.action.sidebarNext', group: 'sidebar', combos: ['ArrowDown', 'j'], panes: MAIL, predicates: [KEY.LIST_NEXT] },
  { id: 'sidebar.prev', label: 'shortcuts.action.sidebarPrev', group: 'sidebar', combos: ['ArrowUp', 'k'], panes: MAIL, predicates: [KEY.LIST_PREV] },
  { id: 'sidebar.toggle', label: 'shortcuts.action.sidebarToggle', group: 'sidebar', combos: ['Enter', 'Space'], panes: MAIL, inline: app('Enter', ' ') },

  // Message list (list focused)
  { id: 'list.next', label: 'shortcuts.action.listNext', group: 'messageList', combos: ['ArrowDown', 'j', 'Mod+Shift+]'], panes: MAIL, predicates: [KEY.LIST_NEXT] },
  { id: 'list.prev', label: 'shortcuts.action.listPrev', group: 'messageList', combos: ['ArrowUp', 'k', 'Mod+Shift+['], panes: MAIL, predicates: [KEY.LIST_PREV] },
  { id: 'list.first', label: 'shortcuts.action.listFirst', group: 'messageList', combos: ['g'], panes: MAIL, predicates: [KEY.LIST_FIRST] },
  { id: 'list.last', label: 'shortcuts.action.listLast', group: 'messageList', combos: ['Shift+g'], panes: MAIL, predicates: [KEY.LIST_LAST] },
  { id: 'list.nextCheck', label: 'shortcuts.action.listNextCheck', group: 'messageList', combos: ['Shift+ArrowDown', 'Shift+j'], panes: MAIL, predicates: [KEY.LIST_NEXT_CHECK] },
  { id: 'list.prevCheck', label: 'shortcuts.action.listPrevCheck', group: 'messageList', combos: ['Shift+ArrowUp', 'Shift+k'], panes: MAIL, predicates: [KEY.LIST_PREV_CHECK] },
  { id: 'list.toggleCheck', label: 'shortcuts.action.listToggleCheck', group: 'messageList', combos: ['Space', 't'], panes: MAIL, predicates: [KEY.LIST_TOGGLE_CHECK], inline: app(' ', 't') },
  { id: 'list.open', icon: 'lucide:mail-open', label: 'shortcuts.action.listOpen', group: 'messageList', combos: ['Enter', 'o'], panes: MAIL, predicates: [KEY.LIST_OPEN], inline: app('Enter', 'o') },
  { id: 'list.selectAll', icon: 'lucide:list-checks', label: 'shortcuts.action.listSelectAll', group: 'messageList', combos: ['Mod+a'], panes: MAIL, predicates: [KEY.LIST_SELECT_ALL], dispatch: true },
  { id: 'list.triageCycle', label: 'shortcuts.action.triageCycle', hint: 'shortcuts.hint.triageCycle', group: 'messageList', combos: ['Mod+d'], panes: MAIL, dispatch: true, menu: 'View' },
  { id: 'list.groupToggle', label: 'shortcuts.action.groupToggle', group: 'messageList', combos: ['Mod+Shift+d'], panes: MAIL, dispatch: true, menu: 'View' },
  { id: 'list.filterAll', icon: 'lucide:list-filter', label: 'shortcuts.action.filterAll', group: 'messageList', combos: ['Mod+Alt+1'], panes: MAIL, dispatch: true },
  { id: 'list.filterUnread', icon: 'lucide:mail', label: 'shortcuts.action.filterUnread', group: 'messageList', combos: ['Mod+Alt+2'], panes: MAIL, dispatch: true },
  { id: 'list.filterReadLater', icon: 'lucide:bookmark', label: 'shortcuts.action.filterReadLater', group: 'messageList', combos: ['Mod+Alt+3'], panes: MAIL, dispatch: true },
  { id: 'list.contextMenu', label: 'shortcuts.action.contextMenu', group: 'messageList', combos: ['ContextMenu', 'RightAlt'], panes: MAIL, inline: app('ContextMenu', 'Alt', 'AltRight') },
  { id: 'list.escape', label: 'shortcuts.action.escape', group: 'messageList', combos: ['Escape', 'u'], panes: MAIL, dispatch: true, inline: app('Escape'), legacy: ['Escape'] },

  // Message actions (checked messages, else the open message)
  { id: 'mail.reply', icon: 'lucide:reply', label: 'shortcuts.action.reply', group: 'messageActions', combos: ['Mod+r', 'r'], panes: MAIL, dispatch: true },
  { id: 'mail.replyAll', icon: 'lucide:reply-all', label: 'shortcuts.action.replyAll', group: 'messageActions', combos: ['Mod+Shift+r', 'a'], panes: MAIL, dispatch: true },
  { id: 'mail.forward', icon: 'lucide:forward', label: 'shortcuts.action.forward', group: 'messageActions', combos: ['f', 'Mod+l'], panes: MAIL, dispatch: true },
  { id: 'mail.archiveAndMarkRead', icon: 'lucide:package-check', label: 'shortcuts.action.archiveAndMarkRead', group: 'messageActions', combos: ['e', 'Mod+e'], panes: MAIL, dispatch: true },
  { id: 'mail.readLater', icon: 'lucide:bookmark', label: 'shortcuts.action.readLater', group: 'messageActions', combos: ['l', 'Mod+u', 'Shift+l', 'Mod+i'], panes: MAIL, dispatch: true },
  { id: 'mail.snooze', icon: 'lucide:clock', label: 'shortcuts.action.snooze', group: 'messageActions', combos: ['h'], panes: MAIL, dispatch: true, menu: 'Message' },
  { id: 'mail.spam', icon: 'lucide:octagon-alert', label: 'shortcuts.action.spam', group: 'messageActions', combos: ['!', 'Mod+j'], panes: MAIL, dispatch: true },
  { id: 'mail.trash', icon: 'lucide:trash-2', label: 'shortcuts.action.trash', group: 'messageActions', combos: ['#', 'Delete', 'Backspace', 'd'], panes: MAIL, dispatch: true },
  { id: 'mail.deletePermanently', icon: 'lucide:trash', label: 'shortcuts.action.deletePermanently', group: 'messageActions', combos: ['Shift+Delete', 'Shift+Backspace'], panes: MAIL, dispatch: true },
  { id: 'mail.star', icon: 'lucide:star', label: 'shortcuts.action.star', group: 'messageActions', combos: ['s'], panes: MAIL, dispatch: true },
  { id: 'mail.markRead', icon: 'lucide:mail-open', label: 'shortcuts.action.markRead', group: 'messageActions', combos: ['Shift+i'], panes: MAIL, dispatch: true },
  { id: 'mail.markUnread', icon: 'lucide:mail', label: 'shortcuts.action.markUnread', group: 'messageActions', combos: ['Shift+u', 'Mod+Shift+u'], panes: MAIL, dispatch: true },
  { id: 'mail.toggleRead', icon: 'lucide:refresh-cw', label: 'shortcuts.action.toggleRead', group: 'messageActions', combos: ['m'], panes: MAIL, predicates: [KEY.LIST_TOGGLE_READ], dispatch: true },
  { id: 'mail.moveTo', icon: 'lucide:folder-input', label: 'shortcuts.action.moveTo', group: 'messageActions', combos: ['v', 'Alt+m'], panes: MAIL, predicates: [KEY.LIST_MOVE_TO], dispatch: true, legacy: ['Alt+m'] },
  { id: 'mail.copyTo', icon: 'lucide:copy', label: 'shortcuts.action.copyTo', group: 'messageActions', combos: ['Alt+c'], panes: MAIL, predicates: [KEY.LIST_COPY_TO] },
  { id: 'picker.nextAccount', label: 'shortcuts.action.pickerNextAccount', group: 'messageActions', combos: ['Mod+d'], panes: MAIL, predicates: [KEY.PICKER_NEXT_ACCOUNT] },
  { id: 'picker.prevAccount', label: 'shortcuts.action.pickerPrevAccount', group: 'messageActions', combos: ['Mod+Shift+d'], panes: MAIL, predicates: [KEY.PICKER_PREV_ACCOUNT] },

  // Conversation viewer (viewer focused)
  { id: 'viewer.scrollDown', label: 'shortcuts.action.scrollDown', group: 'viewer', combos: ['ArrowDown', 'j'], panes: MAIL, predicates: [KEY.LIST_NEXT] },
  { id: 'viewer.scrollUp', label: 'shortcuts.action.scrollUp', group: 'viewer', combos: ['ArrowUp', 'k'], panes: MAIL, predicates: [KEY.LIST_PREV] },
  { id: 'viewer.threadFocus', icon: 'lucide:crosshair', label: 'shortcuts.action.threadFocus', group: 'viewer', combos: ['Shift+f'], panes: MAIL, dispatch: true, anyFocus: true },
  { id: 'viewer.messageFocus', label: 'shortcuts.action.messageFocus', group: 'viewer', combos: ['Shift+f'], panes: MAIL, external: 'toggleThreadFocus (same key as viewer.threadFocus)' },
  { id: 'viewer.selectText', icon: 'lucide:text-select', label: 'shortcuts.action.selectText', group: 'viewer', combos: ['Mod+a'], panes: MAIL, dispatch: true },
  { id: 'viewer.print', icon: 'lucide:printer', label: 'viewer.print', group: 'viewer', combos: ['Mod+p'], panes: MAIL, dispatch: true, anyFocus: true, menu: 'File' },
  { id: 'viewer.person', icon: 'lucide:user-round-search', label: 'person.showMail', group: 'viewer', combos: ['Mod+Alt+p'], panes: MAIL, dispatch: true, anyFocus: true, menu: 'Message' },
  { id: 'viewer.source', icon: 'lucide:code', label: 'viewer.viewSource', group: 'viewer', combos: ['Mod+Alt+u'], panes: MAIL, dispatch: true, anyFocus: true, menu: 'Message' },
  { id: 'viewer.loadImages', icon: 'lucide:image', label: 'shortcuts.action.loadImages', group: 'viewer', combos: ['Mod+Alt+l'], panes: MAIL, dispatch: true, anyFocus: true },
  { id: 'viewer.alwaysLoadImages', icon: 'lucide:images', label: 'shortcuts.action.alwaysLoadImages', group: 'viewer', combos: ['Mod+Shift+Alt+l'], panes: MAIL, dispatch: true, anyFocus: true },

  // Composer (only while the composer is open)
  { id: 'composer.send', icon: 'lucide:send', label: 'shortcuts.action.send', group: 'composer', combos: ['Mod+Enter'], panes: MAIL, inline: composer('Enter') },
  { id: 'composer.attach', icon: 'lucide:paperclip', label: 'shortcuts.action.attach', group: 'composer', combos: ['Alt+a'], panes: MAIL, inline: composer('a') },
  { id: 'composer.detach', icon: 'lucide:external-link', label: 'shortcuts.action.detach', group: 'composer', combos: ['Mod+Shift+o'], panes: MAIL, inline: composer('o', 'O') },
  { id: 'composer.toolbar', icon: 'lucide:type', label: 'shortcuts.action.toolbar', group: 'composer', combos: ['Alt+t'], panes: MAIL, inline: composer('t') },
  { id: 'composer.pgp', label: 'shortcuts.action.pgp', hint: 'shortcuts.hint.pgp', group: 'composer', combos: ['Alt+p'], panes: MAIL, inline: composer('p', 's', 'S', 'e', 'E') },
  { id: 'composer.smime', label: 'shortcuts.action.smime', hint: 'shortcuts.hint.smime', group: 'composer', combos: ['Alt+s'], panes: MAIL, inline: composer('s') },
  { id: 'composer.bold', icon: 'lucide:bold', label: 'shortcuts.action.bold', group: 'composer', combos: ['Mod+b'], panes: MAIL, external: 'TipTap' },
  { id: 'composer.italic', icon: 'lucide:italic', label: 'shortcuts.action.italic', group: 'composer', combos: ['Mod+i'], panes: MAIL, external: 'TipTap' },
  { id: 'composer.underline', icon: 'lucide:underline', label: 'shortcuts.action.underline', group: 'composer', combos: ['Mod+u'], panes: MAIL, external: 'TipTap' },
  { id: 'composer.undo', icon: 'lucide:undo-2', label: 'shortcuts.action.undo', group: 'composer', combos: ['Mod+z'], panes: MAIL, inline: composer('z') },
  { id: 'composer.redo', icon: 'lucide:redo-2', label: 'shortcuts.action.redo', group: 'composer', combos: ['Mod+Shift+z'], panes: MAIL, inline: composer('z') },
  { id: 'composer.close', label: 'shortcuts.action.closeComposer', group: 'composer', combos: ['Escape', 'Mod+w'], panes: MAIL, inline: composer('Escape', 'w') },

  // Kit list panes used by extensions (Calendar agenda, Contacts list)
  { id: 'lists.next', label: 'shortcuts.action.listNext', group: 'lists', combos: ['ArrowDown', 'j'], panes: ['calendar', 'contacts'], predicates: [KEY.LIST_NEXT] },
  { id: 'lists.prev', label: 'shortcuts.action.listPrev', group: 'lists', combos: ['ArrowUp', 'k'], panes: ['calendar', 'contacts'], predicates: [KEY.LIST_PREV] },
  { id: 'lists.first', label: 'shortcuts.action.listFirst', group: 'lists', combos: ['g'], panes: ['calendar', 'contacts'], predicates: [KEY.LIST_FIRST] },
  { id: 'lists.last', label: 'shortcuts.action.listLast', group: 'lists', combos: ['Shift+g'], panes: ['calendar', 'contacts'], predicates: [KEY.LIST_LAST] },
  { id: 'lists.open', label: 'shortcuts.action.listOpen', group: 'lists', combos: ['Enter', 'o'], panes: ['calendar', 'contacts'], predicates: [KEY.LIST_OPEN] },
  { id: 'lists.delete', label: 'shortcuts.action.listDelete', group: 'lists', combos: ['Delete', 'Backspace'], panes: ['contacts'], predicates: [KEY.LIST_DELETE] },
]

// Extension registries, discovered by file drop (see header comment).
const extensionModules = import.meta.glob<{ default: ExtensionShortcutRegistry }>(
  '../../../../extensions/*/frontend/keyboard/registry.ts',
  { eager: true },
)

export const EXTENSION_REGISTRIES: ExtensionShortcutRegistry[] = Object.values(extensionModules)
  .map(mod => mod.default)
  .filter((reg): reg is ExtensionShortcutRegistry => !!reg)
  .sort((a, b) => a.extensionId.localeCompare(b.extensionId))

export const SHORTCUT_GROUPS: ShortcutGroupDef[] = [
  ...CORE_GROUPS,
  ...EXTENSION_REGISTRIES.flatMap(reg => reg.groups),
]

export const SHORTCUTS: ShortcutDef[] = [
  ...CORE_SHORTCUTS,
  ...EXTENSION_REGISTRIES.flatMap(reg => reg.shortcuts.map(def => ({
    ...def,
    panes: def.panes ?? [reg.extensionId],
  }))),
]

const byId = new Map<string, ShortcutDef>(SHORTCUTS.map(def => [def.id, def] as const))

/** Look up a shortcut by id; undefined for unknown ids. */
export function getShortcut(id: string): ShortcutDef | undefined {
  return byId.get(id)
}

/** All entries of a group, in registry order (e.g. 'messageActions' for an action toolbar). */
export function getShortcuts(group: string): ShortcutDef[] {
  return SHORTCUTS.filter(def => def.group === group)
}

/** True when the shortcut is live in the given rail pane. */
export function appliesToPane(def: ShortcutDef, pane: string): boolean {
  return !def.panes || def.panes.includes(pane)
}

/** A command's name with its hint, for the palette and shortcut help. */
export function commandText(translate: (key: string) => string, def: Pick<ShortcutDef, 'label' | 'hint'>): string {
  const name = translate(def.label)
  return def.hint ? `${name} — ${translate(def.hint)}` : name
}
