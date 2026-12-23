<script lang="ts" module>
  // Session-only memory of how far the user paginated ("Load more"), where
  // they scrolled, and which thread was selected (the keyboard-nav anchor),
  // per folder view. Module scope so it survives folder switches and
  // component remounts for the life of the app session; gone on quit.
  // Keyed "accountId:folderId" ("unified:inbox" for the unified view).
  const sessionListState = new Map<
    string,
    { loadedCount: number; scrollTop: number; selectedThreadId: string | null; focusedRowIdentity: string | null; conversations: unknown[]; totalCount: number; filter: string }
  >()
  const MAX_CACHED_FOLDER_LISTS = 8
  const MAX_CACHED_FOLDER_ROWS = 50
  const partialActionNotices = new Set<string>()
</script>

<script lang="ts">
  import { getThreadSnapshot, loadThread } from '../viewer/threadSnapshotCache'
  import { isTransientLoadError, MAX_TRANSIENT_LOAD_RETRIES, TRANSIENT_LOAD_RETRY_DELAY_MS, loadFailureKind, autoRetryDelaySeconds, type LoadFailureKind } from '$lib/list/loadFailure'
  import { ARCHIVE_DISPLAY_EVENT, type ArchiveDisplayDetail } from './mutationInFlight'
  import { refreshVirtualView, isExpectedSearchCancellation } from './virtualFolderRefresh'
  import ListLoadError from './ListLoadError.svelte'
  import { freezeOrder, updateFrozenOrder, frozenRows, appendFrozenRows, dropFrozenRows, restoreFrozenRows, type FrozenOrder, type FrozenRules } from './frozenOrder'
  import { focusedRowKey, findFocusedRow } from './focusedRow'
  import { selectionAfterFolderSwitch, selectionSurvivesRefresh } from './selectionReconcile'
  import { mailRowKey, captureScrollAnchor, anchoredScrollTop, newRowsBeforeAnchor, extendAnchorWindow } from './scrollAnchor'
  import { folderDependencies } from '$lib/sidebar/folderVisibility'
  import { dayGroupFor } from '$lib/components/list/dayGroup'
  import { app as searchModels, mailservice } from '../../../../wailsjs/go/models'

  import { onMount, onDestroy, tick, untrack } from 'svelte'
  import OnlineViewCount from './OnlineViewCount.svelte'
  import Icon from '@iconify/svelte'
  import ConversationRow from './ConversationRow.svelte'
  import SelectionObject from './SelectionObject.svelte'
  import ReplyLaterUnavailable from './ReplyLaterUnavailable.svelte'
  import ActionBar from '../kit/ActionBar.svelte'
  import SearchOperators from '../common/SearchOperators.svelte'
  import { ContextMenu, DropdownMenu } from 'bits-ui'
  import TriageScopeMenu from './TriageScopeMenu.svelte'
  import { isTriageScopeId, type TriageScope } from '$lib/list/triageScope'
  import { nextGroupingMode } from '$lib/list/grouping'
  import { cn } from '$lib/utils'
  import { Button } from '$lib/components/ui/button'
  // @ts-ignore - wailsjs bindings
  import { GetMessage, GetPersonThreads, RefreshViewHeaders, SearchMail, CancelMailSearch, MoveToInboxWithUndo, GetConversations, GetConversationCount, SyncFolder, ForceSyncFolder, CancelFolderSync, SetMessageListSortOrder, GetUnifiedFolderConversations, GetUnifiedFolderCount, SearchConversations, SearchUnifiedFolder, GetSearchCount, GetSearchCountUnifiedFolder, SyncUnifiedFolder, SyncVirtualFolder, EmptyUnifiedTrash, GetFTSIndexStatus, IsFTSIndexing, TrashWithUndo, DeletePermanently, EmptyTrash, UndoOperation, IMAPSearchFolder, IMAPSearchUnifiedInbox, FetchServerMessage, GetVirtualFolderConversations, GetVirtualFolderCount, GetVirtualFolderCachedView, PrefetchMessageBodies, GetConversation } from '../../../../wailsjs/go/app/App'
  import { toasts } from '$lib/stores/toast'
  import { snoozeDialog } from '$lib/stores/snoozeDialog.svelte'
  import { withShortcut, ariaKeyshortcuts, formatShortcut } from '$lib/keyboard/format'
  import { nextTriageView, type TriageView } from '$lib/list/triageCycle'
  import { _ } from '$lib/i18n'
  import { ConfirmDialog } from '$lib/components/ui/confirm-dialog'
  // @ts-ignore - wailsjs path
  import { folder, message } from '../../../../wailsjs/go/models'
  // @ts-ignore - wailsjs runtime
  import { EventsOn, EventsOff } from '../../../../wailsjs/runtime/runtime'
  import { getLanguage, getMessageListDensity, getMessageListSortOrder, setMessageListSortOrder, getShowMessageListProfilePics } from '$lib/stores/settings.svelte'
  import { getInboxDisplayMode, setInboxDisplayMode as setInboxDisplayPreference, initializeInboxDisplayPreferences, getInboxCardGrouping, getInboxCardVisibleCount, isInboxCardAccountVisible, type InboxDisplayMode } from '$lib/stores/inboxDisplay.svelte'
  import { contactPhotos } from '$lib/stores/contactPhotos.svelte'
  import { domainFromEmail, senderLogos } from '$lib/stores/senderLogos.svelte'
  import { accountStore } from '$lib/stores/accounts.svelte'
  import Avatar from '$lib/components/kit/Avatar.svelte'
  import PersonAttachments from './PersonAttachments.svelte'
  import { personRows, type Person } from './personRows'
  import { virtualFoldersStore } from '$lib/stores/virtualFolders.svelte'
  import { laterQueue as replyLaterQueue } from '$lib/stores/later.svelte'
  import { laterQueue as readLaterQueue, undoLaterChange } from '$lib/stores/later.svelte'
  import { getLayoutMode, hideViewer } from '$lib/stores/layout.svelte'
  import { isDialogGuardActive, onDialogGuardChange } from '$lib/stores/dialogGuard'
  import { captureAutoSelectNext, findAutoSelectNext, flattenVisibleInboxGroups, openConversationAffected, threadIdsForMessageIds } from './autoSelectNext'
  import { applyReadDelta } from './readCounts'
  import { removeServerSearchResults, restoreSearchResults, serverSearchResultIdentity, ServerSearchRequestState, updateServerSearchCounts } from './serverSearchResults'
  import { publishUndoOperationCompleted, publishUndoOperationCreated, UNDO_OPERATION_COMPLETED_EVENT, UNDO_OPERATION_CREATED_EVENT, type UndoOperationCreatedDetail } from './undoMutationEvents'
  import { runMessageMutation } from './mutationInFlight'
  import { openCommandPalette } from '$lib/stores/commandPalette.svelte'
  import { messageAnimations, MESSAGE_EXIT_ANIM_DURATION_MS, type RemovalPhase } from '$lib/stores/messageAnimations.svelte'

  interface Props {
    accountId?: string | null
    folderId?: string | null
    folderName?: string
    folderType?: string
    readerSelection?: { threadId: string; accountId: string; folderId: string } | null
    onConversationSelect?: (threadId: string, folderId: string, accountId: string, subject?: string) => void
    onOpenInTab?: (accountId: string, folderId: string, threadId: string, folderType: string, subject: string) => void
    /** Opens a conversation at one of its messages. */
    onOpenMessage?: (item: { threadId: string; folderId: string; accountId: string; messageId: string; subject: string }) => void
    onReply?: (mode: 'reply' | 'reply-all' | 'forward', messageId: string) => void
    onRowActionComplete?: (autoSelectNext: boolean, openAffected?: boolean) => void
    onBulkMarkRead?: (messageIds: string[]) => void
    onBulkAction?: (actionId: string, options?: { permanent?: boolean }) => unknown
    enableCommandPalette?: boolean
    onAllMailSearchChange?: (active: boolean) => void
    onWidenSearch?: (query: string) => void
    onSearchQueryChange?: (query: string) => void
    isFocused?: boolean
    isFlashing?: boolean
    showFolderToggle?: boolean
    onToggleSidebar?: () => void
    triageFilter?: '' | 'unread' | 'needsMe' | 'readLater' | 'replyLater'
    onFilterChange?: (mode: string) => void
    // Triage views (Kaikki, Lukemattomat, Vaatii minua) are kept by the parent
    // across folders and scopes (#448); other filters stay local to this list.
    onTriageSelect?: (mode: '' | 'unread' | 'readLater') => void
    // All folders scope (#448): shown as a token when the list is All folders.
    triageScope?: TriageScope
    onTriageScopeChange?: (scope: TriageScope) => void
  }

  let {
    accountId = null,
    folderId = null,
    folderName = 'Inbox',
    folderType = 'inbox',
    readerSelection = null,
    onConversationSelect,
    onOpenInTab,
    onOpenMessage,
    onReply,
    onRowActionComplete,
    onBulkMarkRead,
    onBulkAction,
    enableCommandPalette = true,
    onAllMailSearchChange,
    onWidenSearch,
    onSearchQueryChange,
    isFocused: _isFocused = false,
    isFlashing = false,
    showFolderToggle = false,
    onToggleSidebar,
    triageFilter,
    onFilterChange,
    onTriageSelect,
    triageScope,
    onTriageScopeChange,
  }: Props = $props()

  // State
  let conversations = $state<message.Conversation[]>([])
  let laterQueueMutationInFlight = $state(false)
  let totalCount = $state(0)
  let virtualCursor = $state('')
  let onlineCountRevision = $state(0)
  let virtualIssues = $state('')
  let virtualWarnings = $state('')
  const hiddenVirtualSource = $derived.by(() => {
    if (!isVirtualFolderView) return false
    const view = virtualFoldersStore.folders.find(item => item.id === folderId)
    const hidden = Object.values(accountStore.folderCatalog).flat().filter(item => item.hidden).map(item => item.id)
    return !!view && folderDependencies(hidden, [view], []).views.length > 0
  })
  let virtualCacheRefreshedAt = $state<Date | null>(null)
  let virtualQueryCursor = $state('')
  const virtualSearchSession = crypto.randomUUID()
  let loading = $state(false)
  let moveMutationInFlight = $state(false)
  // Each visible list owns its error. A background inbox reload must never
  // replace an active search with an unrelated failure panel.
  let listError = $state<string | null>(null)
  let localSearchError = $state<string | null>(null)
  let serverSearchError = $state<string | null>(null)
  let listErrorKind = $state<LoadFailureKind>('other')
  let searchErrorKind = $state<LoadFailureKind>('other')
  // Automatic retry after a failed list load: counts down in the fail state.
  let autoRetryIn = $state<number | null>(null)
  let autoRetryAttempt = 0
  let autoRetryTimer: ReturnType<typeof setInterval> | undefined
  // Immediate UI lock for manual syncs. Backend progress events may arrive
  // slightly later, especially for unified folders.
  let manualSyncing = $state(false)
  let selectedThreadId = $state<string | null>(null)
  let focusedRowIdentity = $state<string | null>(null)

  function focusConversation(row: any | undefined) {
    selectedThreadId = row?.threadId || null
    focusedRowIdentity = row ? focusedRowKey(row, accountId || '', folderId || '') : null
  }
  // The row the reading pane shows. It differs from the active row
  // (selectedThreadId) while the mouse or arrow keys move the active row.
  function isOpenRow(row: any): boolean {
    const reader = readerSelection
    if (!reader || !row) return false
    return (row._canonicalConversationId || row.threadId) === reader.threadId &&
      (row.accountId || accountId) === reader.accountId &&
      (row.folderId || folderId) === reader.folderId
  }
  function openRowThreadId(): string | null {
    return activeList.find(row => isOpenRow(row))?.threadId ?? null
  }
  // Reader/history restoration must also move the list's keyboard-action target.
  // Reapply after a folder load, which itself leaves nothing selected.
  function serverRowForReaderSelection(rows: any[], selection: { accountId: string; folderId: string; threadId: string }, currentRowId: string | null) {
    const matches = (row: any) => row.accountId === selection.accountId && row.folderId === selection.folderId && row._canonicalConversationId === selection.threadId
    return rows.find(row => row.threadId === currentRowId && matches(row)) || rows.find(matches)
  }

  // Reapply only when the open message changes or nothing is active (a folder
  // load clears it). A list reload must not pull the active row back to the
  // open message after the mouse or arrow keys moved it elsewhere.
  let appliedReaderKey = ''
  $effect(() => {
    const selection = readerSelection
    if (!loading && selection) {
      const key = JSON.stringify([selection.accountId, selection.folderId, selection.threadId])
      if (key === appliedReaderKey && untrack(() => selectedThreadId) !== null) return
      // Focus-only moves must not reapply the old reader selection. Keep the
      // opened UID when multiple messages share one canonical conversation.
      const serverRow = serverRowForReaderSelection(serverSearchResults, selection, untrack(() => selectedThreadId))
      const rows = showSearch ? (searchSource === 'server' ? serverSearchResults : searchResults) : conversations
      const readerRow = serverRow && showSearch && searchSource === 'server' ? serverRow : rows.find((row: any) =>
        (row._canonicalConversationId || row.threadId) === selection.threadId &&
        (row.accountId || accountId) === selection.accountId &&
        (row.folderId || folderId) === selection.folderId)
      if (readerRow) {
        appliedReaderKey = key
        focusConversation(readerRow)
        // History/back restoration lands here: bring the restored row into
        // view too, or the list focus moves to a message off-screen.
        const rowKey = JSON.stringify([readerRow.accountId || accountId || '', readerRow._canonicalConversationId || readerRow.threadId])
        const el = listContainerRef?.querySelectorAll('[data-mail-row-key]')
        el?.forEach(node => { if (node.getAttribute('data-mail-row-key') === rowKey) (node as HTMLElement).scrollIntoView({ block: 'nearest', behavior: 'smooth' }) })
      }
    }
  })
  let lastLoadedFolderId = $state<string | null>(null) // Track folder changes
  let loadGeneration = $state(0) // Invalidates stale async results when folder changes mid-load (#200)
  let countRequestSequence = 0

  // Derived: check if this folder is currently syncing (from account store's progress tracking)
  const syncing = $derived(
    !!(accountId && folderId && accountStore.syncProgress[accountId]?.[folderId] !== undefined)
  )

  // Derived: get sync progress for this folder (if syncing)
  const syncProgress = $derived(
    accountId && folderId
      ? accountStore.syncProgress[accountId]?.[folderId]
      : null
  )

  // Multi-select state
  let checkedThreadIds = $state<Set<string>>(new Set())
  let lastClickedIndex = $state<number | null>(null)

  // Pagination
  const PAGE_SIZE = 50
  let offset = $state(0)

  // Debounce timer for reloading after flag changes
  let reloadTimer: ReturnType<typeof setTimeout> | null = null

  // Debounce timer for coalescing sync event reloads (fixes event flooding with 3+ accounts)
  let syncReloadTimer: ReturnType<typeof setTimeout> | null = null

  // Deferred reload: when a dialog (e.g. folder picker) is open, defer the reload
  // so the component tree isn't destroyed mid-interaction
  let pendingReload = false

  // Buffer for flag changes that arrive while loadConversations() is in-flight.
  // On notification click, loadConversations (folder change) and MarkAsRead race —
  // the flagsChanged event may fire before the new conversations array is ready.
  let pendingFlagChanges: Array<{messageIds: string[], isRead: boolean}> = []

  // Search state
  let allMailSearch = $state(false)
  $effect(() => { onAllMailSearchChange?.(allMailSearch) })
  let searchAccountScope = $state('')
  // Mail with one person (owner 2026-12-23, sketch A): the list shows it in
  // place, over the same result rows as a search, and goes back on closing.
  let person = $state<Person | null>(null)
  let personTab = $state<'threads' | 'files'>('threads')
  let personFiles = $state<PersonAttachments | undefined>()
  let personFileMessage = $state('')
  let beforePerson: { row: string | null; thread: string | null; scrollTop: number } | null = null
  let searchSort = $state('newest')
  let searchTypedAt = 0
  let searchLatencyMs = $state<number | null>(null)
  let showSearch = $state(false)
  let searchQuery = $state('')
  let searchResults = $state<any[]>([])  // ConversationSearchResult from backend
  let searchTotalCount = $state(0)
  let searchOffset = $state(0)
  let isSearching = $state(false)
  let localSearchGeneration = 0
  let searchDebounceTimer: ReturnType<typeof setTimeout> | null = null

  // Filter state
  let filterMode = $state<string>('')  // '' | 'unread' | 'needsMe' | 'readLater' | 'replyLater' | 'starred' | 'attachments'

  // The top triage tab already displays Unread. List-local filters still
  // need their removable chip because they have no selected top tab.
  let filterViaTriage = $state(false)

  type InboxDisplayGroup = {
    id: string
    label: string
    icon: string
    category: string
    recipient?: string
    conversations: message.Conversation[]
  }

  let inboxDisplayMode = $state<InboxDisplayMode>(getInboxDisplayMode())
  let collapsedInboxGroups = $state<Set<string>>(new Set())
  let expandedInboxGroups = $state<Set<string>>(new Set())
  let inboxCardPreferencesVersion = $state(0)
  let frozen = $state<FrozenOrder<message.Conversation> | null>(null)
  const rowKey = (row: message.Conversation) => mailRowKey(row, accountId)
  // Snapshot only header fields. Never recursively copy any hydrated message bodies.
  const cloneHeader = (row: message.Conversation): message.Conversation => new message.Conversation({
    ...row, messages: undefined, messageIds: [...(row.messageIds ?? [])],
    participants: (row.participants ?? []).map(person => ({ ...person })),
  })
  const frozenRules: FrozenRules<message.Conversation> = {
    // Cards by sender keep read mail apart, so there reading does move a row.
    place: row => JSON.stringify([row.latestDate, inboxDisplayMode === 'categories' && (row.unreadCount || 0) > 0]),
    newer: (row, before) => Date.parse(String(row.latestDate)) > Date.parse(String(before.latestDate)),
    expected: row => removals.some(item => item.keys.has(rowKey(row))) || (filterMode === 'unread' || filterMode === 'needsMe') && (row.unreadCount || 0) === 0,
    clone: cloneHeader,
  }
  type LoadMode = 'passive' | 'replace' | 'append'
  let deferredLoad: { limit?: number; mode: LoadMode } | null = null
  const frozenGroupBasis = $derived(new Map((frozen?.baseline ?? []).map(row => [rowKey(row), row])))
  const newMailCount = $derived(frozen?.fresh.length ?? 0)
  const orderChanged = $derived((frozen?.changed.length ?? 0) > 0)

  // A deliberate mutation/context action releases the whole view, never merely
  // the selected thread. Reading and j/k navigation do not call this.
  export function releaseFrozenOrder() {
    if (frozen) conversations = frozen.latest
    frozen = freezeOrder(conversations, cloneHeader)
    newAboveKeys = new Set()
  }

  // Rows the user removed (archive, bin, move, spam) leave at once; the server's
  // answer takes up to seconds. Until it is in, results that still hold them are
  // out of date. A failure, or a view the message stays in, brings them back.
  interface Removal {
    ids: Set<string>
    view: string
    rows: { row: message.Conversation; index: number }[]
    keys: Set<string> // rows of the folder's list
    threads: Set<string> // every removed row, also of search results
    search: string // the search the rows were removed from, if any
    started: number
    settled: boolean
    reconciled: boolean // the provider has the change
    operation: string
    timer: ReturnType<typeof setTimeout> | null
    drop: () => void
  }
  // A virtual folder asks the provider, which can go on returning a removed row
  // after the action. Such an answer counts only when this has passed.
  const REMOVAL_EXPIRY_MS = 30_000
  let removals: Removal[] = []
  let settledRemovals: Removal[] = [] // those the running load can already know about
  const folderView = () => `${accountId}:${folderId}:${filterMode}`
  const searchView = () => isSearchMode ? `${searchSource}:${searchQuery}` : ''
  // The rows of virtual folders and searches can name messages the action did not
  // touch, such as the user's own replies, so there one message decides.
  const removedBy = (row: message.Conversation, ids: ReadonlySet<string>, loose = isVirtualFolderView) =>
    !!row.messageIds?.length && (loose ? row.messageIds.some(id => ids.has(id)) : row.messageIds.every(id => ids.has(id)))
  const removalsOf = (ids: readonly string[]) => removals.filter(item => ids.some(id => item.ids.has(id)))

  function handleRemoval(phase: RemovalPhase, ids: string[], delay = MESSAGE_EXIT_ANIM_DURATION_MS) {
    if (phase === 'start') { beginRemoval(new Set(ids), delay); return }
    for (const removal of removalsOf(ids)) {
      if (phase === 'failed') { cancelRemoval(removal); continue }
      if (removal.settled) continue
      removal.settled = true
      scheduleReload()
      if (isVirtualFolderView) setTimeout(() => { if (removals.includes(removal)) scheduleReload() }, Math.max(0, removal.started + REMOVAL_EXPIRY_MS - Date.now()))
    }
  }

  // Archives announce themselves here too, also from places without the exit animation.
  function handleArchiveDisplay(event: CustomEvent<ArchiveDisplayDetail>) {
    handleRemoval(event.detail.phase, event.detail.ids, 0)
  }

  function cancelRemoval(removal: Removal) {
    if (removal.timer) clearTimeout(removal.timer)
    removals = removals.filter(item => item !== removal)
    if (frozen && removal.rows.length && removal.view === folderView()) {
      frozen = restoreFrozenRows(frozen, removal.rows, rowKey, cloneHeader)
      conversations = frozenRows(frozen, rowKey)
      totalCount += removal.rows.length
    }
    if (removal.search) restoreSearchSnapshots(takeSearchSnapshots(removal.ids))
    scheduleReload()
  }

  function rowsWithPlaces(keys: ReadonlySet<string>): Removal['rows'] {
    const shown = new Map(conversations.map(row => [rowKey(row), row]))
    return (frozen?.baseline ?? []).flatMap((row, index) => keys.has(rowKey(row)) ? [{ row: shown.get(rowKey(row)) ?? row, index }] : [])
  }

  function beginRemoval(ids: Set<string>, delay: number) {
    const pending = removals.filter(item => !item.settled)
    if (!frozen && conversations.length) frozen = freezeOrder(conversations, cloneHeader)
    const rows = conversations.filter(row => removedBy(row, ids) && !pending.some(item => item.keys.has(rowKey(row))))
    const search = searchView()
    const found = search ? activeList.filter(row => removedBy(row, ids, true) && !pending.some(item => item.search === search && item.threads.has(row.threadId))) : []
    if (!rows.length && !found.length) return
    const selection = captureAutoSelectNext(activeList, selectedThreadId, checkedThreadIds)
    const removal: Removal = {
      ids, view: folderView(), rows: rowsWithPlaces(new Set(rows.map(rowKey))), keys: new Set(rows.map(rowKey)), threads: new Set([...rows, ...found].map(row => row.threadId)),
      search: found.length ? search : '', started: Date.now(), settled: false, reconciled: false, operation: '', timer: null,
      drop: () => { removal.timer = null; dropRemovedRows(removal, selection) },
    }
    removals = [...removals, removal]
    if (delay) removal.timer = setTimeout(removal.drop, delay)
    else removal.drop()
  }

  /** The action was quicker than the exit animation: what follows needs the rows gone. */
  function finishRemovalAnimation(ids: readonly string[]) {
    for (const removal of removalsOf(ids)) if (removal.timer) { clearTimeout(removal.timer); removal.drop() }
  }

  function dropRemovedRows(removal: Removal, selection: ReturnType<typeof captureAutoSelectNext>) {
    const gone = (row: message.Conversation) => isSearchMode ? removedBy(row, removal.ids, true) : removal.keys.has(rowKey(row))
    const visible = isSearchMode ? removal.search === searchView() : removal.view === folderView()
    const openRow = activeList.find(row => isOpenRow(row))
    const openGone = visible && !!openRow && gone(openRow)
    const activeGone = visible && activeList.some(row => gone(row) && focusedRowIdentity === focusedRowKey(row, accountId || '', folderId || ''))
    if (frozen && removal.view === folderView()) {
      // A load that landed during the animation has left them out already.
      const present = rowsWithPlaces(removal.keys)
      if (present.length) removal.rows = present
      frozen = dropFrozenRows(frozen, removal.keys, rowKey)
      conversations = frozenRows(frozen, rowKey)
      totalCount = Math.max(conversations.length, totalCount - present.length)
    }
    if (!visible) return
    if (isSearchMode) {
      invalidateActiveSearchResults(removal.ids)
      pendingServerActionSelection = null
    }
    if ([...checkedThreadIds].some(id => removal.threads.has(id))) checkedThreadIds = new Set([...checkedThreadIds].filter(id => !removal.threads.has(id)))
    if (!openGone) {
      if (activeGone) activateAutoSelectedConversation(selection)
      return
    }
    const isNarrow = getLayoutMode() === 'narrow'
    const next = findAutoSelectNext(activeList, selection)
    focusConversation(undefined)
    if (!next || isNarrow) onRowActionComplete?.(true, true)
    if (isNarrow) hideViewer()
    if (next) selectAutoSelectedConversation(next, activeIndexOf(next as message.Conversation), isNarrow)
  }

  /** True when the rows of a finished action were already taken off the list. */
  function removalInProgress(affectedThreadIds?: readonly string[]): boolean {
    return removals.some(item => !item.settled && (!affectedThreadIds?.length || affectedThreadIds.some(id => item.threads.has(id))))
  }

  /** A search answered while an action runs can still hold the rows it removes. */
  const withoutRemoved = (rows: any[]) => rows.filter(row => !removals.some(item => !item.settled && removedBy(row, item.ids, true)))

  /** The removals this result settles; the others keep hiding their rows. */
  function answeredRemovals(received: message.Conversation[], mode: LoadMode): Removal[] {
    if (!isVirtualFolderView) return settledRemovals
    return settledRemovals.filter(item => item.view !== folderView() || Date.now() - item.started >= REMOVAL_EXPIRY_MS ||
      (mode !== 'append' && item.reconciled && !received.some(row => removedBy(row, item.ids))))
  }

  function reconcilePassiveRows(received: message.Conversation[], mode: LoadMode): message.Conversation[] {
    // An unchanged row keeps its object, so it is not drawn again.
    const shown = new Map(conversations.map(row => [rowKey(row), row]))
    const answered = answeredRemovals(received, mode)
    const next = received
      .filter(row => !removals.some(item => !answered.includes(item) && removedBy(row, item.ids)))
      .map(row => {
        const same = shown.get(rowKey(row))
        return same && JSON.stringify(same) === JSON.stringify(row) ? same : row
      })
    settledRemovals = []
    // A virtual folder can hold the rest of a conversation whose message left.
    const returning = isVirtualFolderView ? removals : answered
    removals = removals.filter(item => !answered.includes(item))
    if (frozen && mode !== 'replace') {
      // Still here after the action, as archived mail is in All Mail.
      const keys = new Set(next.map(rowKey))
      const staying = returning.filter(item => item.view === folderView()).flatMap(item => item.rows.filter(({ row }) => keys.has(rowKey(row))))
      if (staying.length) frozen = restoreFrozenRows(frozen, staying, rowKey, cloneHeader)
    }
    if (!frozen || mode === 'replace') {
      frozen = freezeOrder(next, cloneHeader)
      return frozenRows(frozen, rowKey)
    }
    frozen = mode === 'append'
      ? appendFrozenRows(frozen, next, rowKey, cloneHeader)
      : updateFrozenOrder(frozen, next, rowKey, frozenRules)
    return frozenRows(frozen, rowKey)
  }

  function flagChangesPending() {
    if (frozen) frozen = updateFrozenOrder(frozen, frozen.latest, rowKey, frozenRules)
  }

  const inboxDisplayOptions = $derived<Array<{ id: InboxDisplayMode; label: string; description: string; icon: string }>>([
    { id: 'categories', label: $_('listHeader.bySender'), description: $_('inbox.categoriesDescription'), icon: 'lucide:users-round' },
    { id: 'chronological', label: $_('listHeader.byDay'), description: $_('inbox.chronologicalDescription'), icon: 'lucide:calendar' },
  ])

  const headerTitle = $derived(folderType === 'inbox' && !folderName ? $_('sidebar.inbox') : folderName)
  const inboxDisplayLabel = $derived(inboxDisplayOptions.find(option => option.id === inboxDisplayMode)?.label ?? $_('inbox.categories'))

  onMount(() => {
    void replyLaterQueue.load().catch(() => {})
    void readLaterQueue.load().catch(() => {})
    initializeInboxDisplayPreferences()
    inboxDisplayMode = getInboxDisplayMode()
    const handleInboxDisplayChange = (event: Event) => {
      const mode = (event as CustomEvent<InboxDisplayMode>).detail
      if (mode !== 'categories' && mode !== 'chronological') return
      inboxDisplayMode = mode
      collapsedInboxGroups = new Set()
      expandedInboxGroups = new Set()
      releaseFrozenOrder()
    }
    const handleInboxCardPreferencesChange = () => {
      // Recreate the category view after an option is changed in Settings.
      // This prevents stale grouped rows when the two panels are open together.
      releaseFrozenOrder()
      inboxCardPreferencesVersion += 1
      collapsedInboxGroups = new Set()
      expandedInboxGroups = new Set()
    }
    window.addEventListener('postilaatikko:inbox-display-change', handleInboxDisplayChange)
    window.addEventListener('postilaatikko:inbox-card-preferences-change', handleInboxCardPreferencesChange)
    return () => {
      window.removeEventListener('postilaatikko:inbox-display-change', handleInboxDisplayChange)
      window.removeEventListener('postilaatikko:inbox-card-preferences-change', handleInboxCardPreferencesChange)
    }
  })

  function setInboxDisplayMode(mode: InboxDisplayMode) {
    releaseFrozenOrder()
    inboxDisplayMode = mode
    setInboxDisplayPreference(mode)
    collapsedInboxGroups = new Set()
    expandedInboxGroups = new Set()
  }

  // ⌘⇧D and the grouping link: by day ⇄ by sender, in every folder and view.
  export function toggleGrouping() {
    setInboxDisplayMode(nextGroupingMode(inboxDisplayMode))
  }

  function toggleInboxGroup(groupID: string) {
    releaseFrozenOrder()
    const next = new Set(collapsedInboxGroups)
    if (next.has(groupID)) next.delete(groupID)
    else next.add(groupID)
    collapsedInboxGroups = next
  }

  function markInboxGroupDone(group: InboxDisplayGroup, event: MouseEvent) {
    event.stopPropagation()
    const messageIds = group.conversations.flatMap((conversation: any) =>
      conversation.messageIds || conversation.messages?.map((item: any) => item.id) || []
    )
    if (messageIds.length) onBulkMarkRead?.(messageIds)
  }

  // "Pessoas" is the only inbox category that is split by destination. This
  // keeps conversations sent to separate accounts visually independent while
  // newsletters, notifications and commercial mail remain compact groups.
  function recipientForConversation(conversation: message.Conversation): string {
    const conversationAccountID = (conversation as any).accountId || accountId
    const account = accountStore.accounts.find(item => item.account.id === conversationAccountID)
    return account?.account.email || conversation.accountName || 'Conta atual'
  }

  function visibleInboxConversations(group: InboxDisplayGroup): message.Conversation[] {
    if (expandedInboxGroups.has(group.id)) return group.conversations
    const limit = getInboxCardVisibleCount(group.category)
    return limit === 0 ? group.conversations : group.conversations.slice(0, limit)
  }

  function showAllInboxConversations(groupID: string) {
    releaseFrozenOrder()
    expandedInboxGroups = new Set([...expandedInboxGroups, groupID])
  }

  // Compiled domain-suffix regexes, cached by suffix name. `categoryForConversation`
  // tests the same ~66 sender-domain suffixes against every conversation on every
  // MessageList render (default inbox mode is `categories`); compiling them once
  // removes thousands of regex allocations per list paint instead of once per
  // conversation per render.
  const domainSuffixRegexCache = new Map<string, RegExp>()

  function categoryForConversation(conversation: message.Conversation): { id: string; label: string; icon: string } {
    // Newly synced messages carry a classification inferred from their real
    // RFC/IMAP headers. Keep the old sender heuristic only as a fallback for
    // messages that were already stored before this feature existed.
    const headerCategory = (conversation as any).inboxCategory as string | undefined
    if (headerCategory === 'news') return { id: 'news', label: $_('inbox.news'), icon: 'lucide:newspaper' }
    if (headerCategory === 'notifications') return { id: 'notifications', label: $_('inbox.notifications'), icon: 'lucide:bell' }
    if (headerCategory === 'commercial') return { id: 'commercial', label: $_('inbox.commercial'), icon: 'lucide:store' }

    const sender = `${conversation.participants?.[0]?.name ?? ''} ${conversation.participants?.[0]?.email ?? ''}`.toLowerCase()
    const senderEmail = `${conversation.participants?.[0]?.email ?? ''}`.toLowerCase()
    const subject = `${conversation.subject ?? ''} ${conversation.snippet ?? ''}`.toLowerCase()
    // Only inspect the mailbox name (the part before @), normalised so
    // doNotReply, do-not-reply and do_not_reply all mean the same thing.
    const mailbox = (senderEmail.split('@')[0] ?? '').replace(/[^a-z0-9]/g, '')
    const domain = senderEmail.split('@')[1] ?? ''
    const domainHas = (names: string[]) => names.some((name) => {
      let re = domainSuffixRegexCache.get(name)
      if (!re) {
        re = new RegExp(`(^|[.-])${name}([.-]|$)`)
        domainSuffixRegexCache.set(name, re)
      }
      return re.test(domain)
    })
    const automatedMailboxNames = [
      // Replies, system mail and mail transport.
      'noreply', 'donotreply', 'notreply', 'autoreply', 'automaticreply',
      'auto', 'automatic', 'automated', 'automacao', 'automatico', 'automatica',
      'system', 'sistema', 'mailer', 'mailbot', 'bot', 'robot', 'daemon',
      'postmaster', 'bounce', 'bounces', 'returnpath',
      // Notifications, lists and editorial/marketing mail.
      'notification', 'notifications', 'notificacao', 'notificacoes', 'alert',
      'alerts', 'aviso', 'avisos', 'update', 'updates', 'newsletter', 'news',
      'digest', 'mailinglist', 'broadcast', 'bulk', 'marketing', 'campaign',
      'campaigns', 'promo', 'promotions', 'offers', 'deals',
      // Commercial and customer-service addresses.
      'sales', 'vendas', 'commercial', 'comercial', 'service', 'services',
      'support', 'suporte', 'help', 'ajuda', 'atendimento', 'sac', 'contact',
      'contato', 'faleconosco', 'info', 'information', 'comunicacao',
      'relacionamento', 'financeiro', 'billing', 'invoice', 'faturamento',
      'cobranca', 'payment', 'payments', 'pagamento', 'orders', 'order',
      'pedido', 'pedidos', 'shipping', 'delivery', 'entrega', 'account',
      'accounts', 'conta', 'security', 'seguranca', 'verify', 'verification',
      'verificacao', 'transaction', 'transactions', 'transacional',
    ]
    const isAutomatedMailbox = automatedMailboxNames.some(name =>
      mailbox === name || mailbox.startsWith(name) || mailbox.endsWith(name)
    )

    // Newsletters are determined from the sender address, not from the
    // subject. A commercial subject such as an offer must not turn an order
    // confirmation into "Notícias". The mailbox rules cover names such as
    // deals@ and contato@; domain rules cover shop/news/comunicacao and their
    // common variations.
    if (/(deal|deals|oferta|ofertas|contato|contact|newsletter|news|boletim|informativo|comunicado|comunicados|novidades|promo|promocao|promocoes|offers|conteudo|editorial|imprensa|press|digest|weekly|daily|semanal|diario|community|comunidade)/.test(mailbox) ||
        /(deal|deals|oferta|ofertas|contato|contact|newsletter|news|boletim|informativo|comunicado|novidades|promo|promocao|offers|conteudo|editorial|imprensa|press|digest|community|comunidade)/.test(sender) ||
        /(^|[.-])(shop|shops|store|stores|news|newsletter|noticias|comunicacao|comunicacoes|comunica|marketing|promo|promos|promocao|promocoes|offers|ofertas|deals|blog|blogs|media|mailing|updates|update|digest|conteudo|content|editorial|press|imprensa|community|comunidade|campaign|campaigns)([.-]|$)/.test(domain)) {
      return { id: 'news', label: $_('inbox.news'), icon: 'lucide:newspaper' }
    }

    // These are messages that usually require attention or report a state
    // change: security, sign-in, payment, support ticket and similar events.
    if (domainHas(['alert', 'alerts', 'notify', 'notification', 'notifications', 'security', 'secure', 'account', 'accounts', 'auth', 'login', 'status', 'support']) ||
        /(google search console|discord|support|mercado pago|google)/.test(sender) ||
        /(alert|security|notification|notifica|confirm|approved|aprovad|cancel|payment|pagamento|pix|login|sign-in|access code|c[oó]digo|ticket|verification|verifica[cç][aã]o)/.test(subject)) {
      return { id: 'notifications', label: $_('inbox.notifications'), icon: 'lucide:bell' }
    }

    // A company address or an automated mailbox is useful to keep separate
    // from actual people, even when its subject is neither a promotion nor an
    // alert. The remaining fallback is intentionally reserved for people.
    if (isAutomatedMailbox ||
        domainHas(['bank', 'banco', 'finance', 'financial', 'financas', 'pay', 'payment', 'payments', 'billing', 'invoice', 'cobranca', 'insurance', 'seguro', 'health', 'saude', 'travel', 'viagens', 'hotel', 'delivery', 'entrega', 'food', 'market', 'marketplace', 'commerce', 'ecommerce', 'business', 'empresa', 'corp', 'corporate', 'service', 'services']) ||
        /(deals|empresa|empresas|tower|comunica[cç][aã]o|academy|academia|platform|shop|store|business|bank|banco|giga|pandap[eé]|livelo|caixa|tns money|smiles|gopro|vivo)/.test(sender)) {
      return { id: 'commercial', label: $_('inbox.commercial'), icon: 'lucide:store' }
    }
    // Common consumer-mail domains are a strong signal that the sender is a
    // person. Unknown domains retain the conservative Pessoas fallback below.
    if (domainHas(['gmail', 'googlemail', 'outlook', 'hotmail', 'live', 'yahoo', 'icloud', 'me', 'mac', 'protonmail', 'proton', 'zoho', 'uol', 'bol', 'terra'])) {
      return { id: 'people', label: $_('inbox.people'), icon: 'lucide:user' }
    }
    return { id: 'people', label: $_('inbox.people'), icon: 'lucide:user' }
  }

  function inboxGroups(): InboxDisplayGroup[] {
    const groups = new Map<string, InboxDisplayGroup>()
    const add = (id: string, label: string, icon: string, category: string, conversation: message.Conversation, recipient?: string) => {
      const existing = groups.get(id)
      if (existing) existing.conversations.push(conversation)
      else groups.set(id, { id, label, icon, category, recipient, conversations: [conversation] })
    }

    for (const conversation of conversations) {
      const basis = frozenGroupBasis.get(rowKey(conversation)) ?? conversation

      if (inboxDisplayMode === 'categories') {
        // Read/priority grouping uses the frozen snapshot. Indicators update
        // live, but reading cannot move a row to another card.
        const isRead = (basis.unreadCount || 0) === 0
        const classified = categoryForConversation(basis)
        const category = isRead
          ? { id: 'read', label: $_('inbox.read'), icon: 'lucide:eye' }
          // Commercial mail is a type of notification in this compact inbox,
          // so the view intentionally has no separate commercial card.
          : classified.id === 'commercial'
            ? { id: 'notifications', label: $_('inbox.notifications'), icon: 'lucide:bell' }
            : classified
        const personAccountID = (conversation as any).accountId || accountId || ''
        if (personAccountID && !isInboxCardAccountVisible(category.id, personAccountID)) continue
        const recipient = getInboxCardGrouping(category.id) === 'per-account'
          ? recipientForConversation(conversation)
          : undefined
        const groupID = recipient ? `${category.id}:${recipient.toLowerCase()}` : category.id
        add(groupID, category.label, category.icon, category.id, conversation, recipient)
      } else {
        const day = dayGroupFor(basis.latestDate, getLanguage() || 'en', { today: $_('inbox.today'), yesterday: $_('inbox.yesterday') })
        add(day.id, day.label, 'lucide:calendar', 'chronological', conversation)
      }
    }

    const order = inboxDisplayMode === 'categories'
      ? ['people', 'notifications', 'news', 'read']
      : []
    return [...groups.values()].sort((a, b) => {
      if (order.length === 0) return 0
      return order.indexOf(a.category) - order.indexOf(b.category)
    })
  }

  const filterLabel = $derived((() => {
    switch (filterMode) {
      case 'unread': return $_('messageList.filterUnread')
      case 'needsMe': return $_('triage.needsMe')
      case 'replyLater': return $_('messageList.filterReplyLater')
      case 'readLater': return $_('messageList.filterNeedsMe')
      case 'starred': return $_('messageList.filterStarred')
      case 'attachments': return $_('messageList.filterAttachments')
      default: return ''
    }
  })())

  let viewCounts = $state<{ unread: number | null; readLater: number | null }>({ unread: null, readLater: null })
  const triageSegments = $derived([
    { value: '', label: $_('triage.all'), shortcut: 'list.filterAll', active: !filterMode || (filterMode !== 'unread' && filterMode !== 'readLater'), count: null as number | null },
    { value: 'unread', label: $_('messageList.filterUnread'), shortcut: 'list.filterUnread', active: filterMode === 'unread', count: viewCounts.unread },
    { value: 'readLater', label: $_('messageList.filterNeedsMe'), shortcut: 'list.filterReadLater', active: filterMode === 'readLater', count: viewCounts.readLater },
  ])
  const extraFilterOptions = $derived([
    { value: 'starred', label: $_('messageList.filterStarred') },
    { value: 'attachments', label: $_('messageList.filterAttachments') },
  ])
  const extraFilterActive = $derived(filterMode === 'starred' || filterMode === 'attachments')

  type SearchSource = 'local' | 'server'

  // The active source is explicit while a query is visible. Results, loading
  // and errors are independent caches for the two sources.
  let searchSource = $state<SearchSource>('local')
  const preferServerSearch = $derived(accountId !== 'unified' && folderType !== 'virtual' && accountStore.accounts.some(item => item.account.id === accountId && item.account.authType === 'oauth2' && item.account.imapHost?.toLowerCase() === 'imap.gmail.com'))
  const serverSearchMode = $derived(searchSource === 'server')
  let serverSearchResults = $state<any[]>([])
  let serverSearchCount = $state(0)
  let serverSearchTotalCount = $state(0)  // Total matching UIDs on server (may exceed serverSearchCount when limited)
  let isServerSearching = $state(false)
  const SERVER_SEARCH_LIMIT = 200
  let pendingServerActionSelection = $state<ReturnType<typeof captureAutoSelectNext> | null>(null)
  type SearchMutationSnapshot = { source: SearchSource; query: string; result: any; index: number }
  const removedSearchSnapshots = new Map<string, SearchMutationSnapshot>()
  const undoSearchSnapshots = new Map<string, SearchMutationSnapshot[]>()
  const undoInFlight = new Set<string>()
  let serverSearchSelectionLocked = $state(false)
  const serverSearchRequestState = new ServerSearchRequestState()
  let serverResultFetchGeneration = 0

  // FTS indexing state
  let indexProgress = $state(0)
  let indexComplete = $state(true)
  let isIndexing = $state(false)
  let searchInputRef = $state<HTMLInputElement | null>(null)

  function isUnifiedSpecialFolder(acctId: string, fldId: string): boolean {
    const acct = accountStore.accounts.find(a => a.account.id === acctId)
    if (!acct) return false
    if (isTriageScopeId(folderId)) return true // aggregate scope reloads after any account folder update
    const configuredPath = (() => {
      const account: any = acct.account
      switch (folderId) {
        case 'archive': return account.archiveFolderPath
        case 'spam': return account.spamFolderPath
        case 'all': return account.allMailFolderPath
        case 'starred': return account.starredFolderPath
        case 'sent': return account.sentFolderPath
        case 'drafts': return account.draftsFolderPath
        case 'trash': return account.trashFolderPath
        default: return undefined
      }
    })()
    const fld = accountStore.folderIndex[fldId]
    if (fld && fld.accountId === acctId) {
      return fld.type === folderId || fld.path === configuredPath
    }
    return false
  }

  // Viewport and hover body prefetch to make conversation opening instant.
  const prefetchedMessages = new Set<string>()
  let hoverPrefetchTimer: ReturnType<typeof setTimeout> | null = null

  function prefetchConversationBodies(conv: any) {
    if (!conv) return
    const targetAccountId = conv.accountId || accountId
    const targetFolderId = conv.folderId || folderId
    if (!targetAccountId || !targetFolderId || targetAccountId === 'virtual') return
    const ids: string[] = (conv.messageIds || conv.messages?.map((m: any) => m.id) || []).filter((id: string) => id && !prefetchedMessages.has(id))
    if (!ids.length) return
    for (const id of ids) prefetchedMessages.add(id)
    void PrefetchMessageBodies(targetAccountId, targetFolderId, ids.slice(0, 10)).catch(() => {})
  }

  // Pointing at a row reads its thread from the helper's own store, so opening
  // it draws at once. Only what is already downloaded: no new texts.
  function prefetchThread(conv: any) {
    const targetAccountId = conv?.accountId || accountId, targetFolderId = conv?.folderId || folderId
    if (!conv?.threadId || !targetFolderId || isSearchMode || getThreadSnapshot(targetAccountId, targetFolderId, conv.threadId)) return
    void loadThread(targetAccountId, targetFolderId, conv.threadId, () => GetConversation(conv.threadId, targetFolderId)).catch(() => {})
  }

  function handleRowHover(conv: any) {
    if (hoverPrefetchTimer) clearTimeout(hoverPrefetchTimer)
    hoverPrefetchTimer = setTimeout(() => {
      hoverPrefetchTimer = null
      prefetchConversationBodies(conv)
      prefetchThread(conv)
    }, 80)
  }

  // Schedule a debounced reload — coalesces rapid sync events from multiple accounts
  // into a single loadConversations() call after they settle (300ms).
  // Defers if a dialog guard is active (e.g. folder picker open).
  function scheduleReload() {
    // Folder sync updates the backing cache, but never replaces an active
    // local or server-search pane.
    if (allMailSearch || isSearchMode) {
      if (person) personReload = true
      return
    }
    if (isDialogGuardActive()) {
      pendingReload = true
      return
    }
    if (syncReloadTimer) clearTimeout(syncReloadTimer)
    syncReloadTimer = setTimeout(() => {
      syncReloadTimer = null
      if (isSearchMode) return
      if (loading) {
        pendingReload = true
        return
      }
      // Preserve the loaded window + scroll position across the sync reload
      // (#348) — same pattern as handleActionComplete. Without this, a sync
      // collapses "Load more" pagination back to the first page and jumps
      // the view to the top.
      const totalLoaded = Math.max(conversations.length, PAGE_SIZE)
      offset = 0
      void loadConversations(totalLoaded)
    }, 300)
  }

  // Listen for folder sync events from backend
  onMount(() => {
    window.addEventListener(ARCHIVE_DISPLAY_EVENT, handleArchiveDisplay as (e: Event) => void)
    const stopRemovalListener = messageAnimations.onRemoval((phase, ids) => handleRemoval(phase, ids))
    onDestroy(() => {
      stopRemovalListener()
      window.removeEventListener(ARCHIVE_DISPLAY_EVENT, handleArchiveDisplay as (e: Event) => void)
    })
    void virtualFoldersStore.load()
    EventsOn('folder:synced', (data: { accountId: string; folderId: string }) => {
      // Reload if this is the current folder, or unified inbox when an inbox folder synced
      if ((isUnifiedView && isUnifiedSpecialFolder(data.accountId, data.folderId)) || (isVirtualFolderView && virtualFolderContains(data.folderId)) || (!isUnifiedView && !isVirtualFolderView && accountId && folderId && data.accountId === accountId && data.folderId === folderId)) {
        scheduleReload()
      }
    })

    EventsOn('mail:reconciled', (data: {
      operationId?: string
      state: string
      partial?: boolean
      undoAvailable?: boolean
      groups?: { state: string }[]
      affected?: { accountId: string; folderId: string; messageId?: string }[]
    }) => {
      if (data.state === 'undone' && data.operationId) undoRemovals(data.operationId)
      if (data.state === 'reset_required') {
        if (isVirtualFolderView) removals.forEach(cancelRemoval)
        scheduleReload()
        return
      }
      if (data.partial && data.operationId && !partialActionNotices.has(data.operationId)) {
        partialActionNotices.add(data.operationId)
        if (partialActionNotices.size > 100) {
          const oldest = partialActionNotices.values().next().value
          if (oldest) partialActionNotices.delete(oldest)
        }
        const confirmed = (data.groups || []).filter(group => group.state === 'confirmed').length
        const uncertain = (data.groups || []).filter(group => group.state !== 'confirmed').length
        let toastId = ''
        toastId = toasts.warning(
          $_('toast.partialActionOutcome', { values: { confirmed, uncertain } }),
          data.undoAvailable ? [{ label: $_('common.undo'), onClick: () => handleUndo(toastId, data.operationId!) }] : []
        )
      }
      if (data.state !== 'sent' && data.state !== 'undone' && data.state !== 'outcome_unknown') return
      for (const removal of removalsOf((data.affected || []).flatMap(ref => ref.messageId ? [ref.messageId] : []))) {
        if (data.state === 'outcome_unknown' && isVirtualFolderView) cancelRemoval(removal)
        else removal.reconciled = true
      }
      for (const ref of data.affected || []) {
        const relevant = (isUnifiedView && isUnifiedSpecialFolder(ref.accountId, ref.folderId)) ||
          (isVirtualFolderView && virtualFolderContains(ref.folderId)) ||
          (!isUnifiedView && !isVirtualFolderView && accountId && folderId && ref.accountId === accountId && ref.folderId === folderId)
        if (relevant) {
          scheduleReload()
          return
        }
      }
    })

    // The backend refreshes cached virtual-folder indexes in the background;
    // reload an open view when its index changes.
    EventsOn('virtualfolder:cacheUpdated', (data: { virtualFolderId: string }) => {
      if (isVirtualFolderView && folderId === data.virtualFolderId) {
        if (!manualSyncing) {
          if (!searchQuery.trim()) scheduleReload()
        }
      }
    })

    EventsOn('virtualfolder:refreshComplete', (data: { virtualFolderId: string }) => {
      if (isVirtualFolderView && folderId === data.virtualFolderId) virtualIssues = ''
    })

    EventsOn('virtualfolder:refreshError', (data: { virtualFolderId: string; error: string }) => {
      if (isVirtualFolderView && folderId === data.virtualFolderId) {
        virtualIssues = data.error
      }
    })

    // Listen for messages:updated events (e.g., from IDLE push notifications)
    EventsOn('messages:updated', (data: { accountId: string; folderId: string }) => {
      // Reload if this is the current folder, or unified inbox when an inbox folder updated
      if ((isUnifiedView && isUnifiedSpecialFolder(data.accountId, data.folderId)) || (isVirtualFolderView && virtualFolderContains(data.folderId)) || (!isUnifiedView && !isVirtualFolderView && accountId && folderId && data.accountId === accountId && data.folderId === folderId)) {
        scheduleReload()
      }
    })

    stopReplyLaterListener = EventsOn('replyLater:changed', () => {
      if (['needsMe', 'readLater', 'replyLater'].includes(filterMode) || (isUnifiedView && ['readLater', 'replyLater'].includes(folderId || ''))) scheduleReload()
    })
    EventsOn('replyLater:refresh', () => {
      if (['needsMe', 'readLater', 'replyLater'].includes(filterMode) || (isUnifiedView && ['readLater', 'replyLater'].includes(folderId || ''))) scheduleReload()
    })

    EventsOn('readLater:changed', () => {
      if (['needsMe', 'readLater', 'replyLater'].includes(filterMode) || (isUnifiedView && ['readLater', 'replyLater'].includes(folderId || ''))) scheduleReload()
    })
    EventsOn('readLater:refresh', () => {
      if (['needsMe', 'readLater', 'replyLater'].includes(filterMode) || (isUnifiedView && ['readLater', 'replyLater'].includes(folderId || ''))) scheduleReload()
    })
    EventsOn('snooze:changed', () => scheduleReload())
    EventsOn('snooze:refresh', () => scheduleReload())
    EventsOn('snooze:expired', () => scheduleReload())

    // Listen for message read-state changes. Star changes ride their own
    // `messages:starredChanged` event and don't affect unread counts here.
    EventsOn('messages:readChanged', (data: { messageIds: string[], isRead: boolean }) => {
      // Update conversations locally instead of reloading from DB
      let anyUpdated: boolean
      // Search rows are separate cached arrays with their own unread counts. Keep them in
      // step, or the unread snapshot taken for archive-and-mark-read (and the unread dots)
      // would use a count that is already out of date.
      const touched = new Set<object>()
      anyUpdated = applyReadDelta(conversations, data.messageIds, data.isRead, touched)
      if (applyReadDelta(searchResults, data.messageIds, data.isRead, touched)) searchResults = searchResults
      if (applyReadDelta(serverSearchResults, data.messageIds, data.isRead, touched)) serverSearchResults = serverSearchResults
      if (anyUpdated) {
        conversations = conversations
        flagChangesPending()
        if (isVirtualFolderView) scheduleReload()
        return
      }
      // loadConversations() is in-flight — the new array isn't ready yet.
      // Buffer this change so we can apply it after the load completes.
      if (loading) {
        pendingFlagChanges.push({ messageIds: data.messageIds, isRead: data.isRead })
      }
    })

    // A server-search result is scoped to its original mailbox. Moving or
    // deleting its local message makes that row invalid immediately; waiting
    // for another IMAP SEARCH leaves a stale, clickable result behind.
    EventsOn('messages:moved', (data: { messageIds: string[] }) => {
      finishRemovalAnimation(data.messageIds)
      invalidateActiveSearchResults(data.messageIds)
    })
    EventsOn('messages:deleted', (messageIds: string[]) => {
      finishRemovalAnimation(messageIds)
      invalidateActiveSearchResults(messageIds)
    })

    window.addEventListener(UNDO_OPERATION_CREATED_EVENT, handleUndoOperationCreated as (e: Event) => void)
    window.addEventListener(UNDO_OPERATION_COMPLETED_EVENT, handleUndoOperationCompleted as (e: Event) => void)

    // Listen for FTS indexing progress
    EventsOn('fts:progress', (data: { folderId: string; indexed: number; total: number; percentage: number }) => {
      if (folderId && data.folderId === folderId) {
        indexProgress = data.percentage
        indexComplete = false
        isIndexing = true
      }
    })

    // Listen for FTS indexing completion
    EventsOn('fts:complete', (data: { folderId: string }) => {
      if (folderId && data.folderId === folderId) {
        indexComplete = true
        isIndexing = false
        indexProgress = 100
      }
    })

    // Listen for FTS indexing status changes
    EventsOn('fts:indexing', (data: { status: string }) => {
      switch (data.status) {
        case 'completed':
          indexComplete = true
          isIndexing = false
          break
        case 'started':
          isIndexing = true
          break
      }
    })

    // Check initial FTS index status for current folder
    checkFTSIndexStatus()

    // Flush deferred reloads as soon as the last blocking dialog closes.
    stopDialogGuardListener = onDialogGuardChange(active => {
      if (!active && pendingReload) {
        pendingReload = false
        scheduleReload()
      }
    })
  })

  let stopDialogGuardListener: (() => void) | null = null
  let stopReplyLaterListener: (() => void) | null = null

  onDestroy(() => {
    stopAutoRetry()
    void CancelMailSearch(virtualSearchSession)
    EventsOff('folder:synced')
    EventsOff('mail:reconciled')
    EventsOff('messages:updated')
    stopReplyLaterListener?.()
    EventsOff('messages:readChanged')
    EventsOff('messages:moved')
    EventsOff('messages:deleted')
    EventsOff('fts:progress')
    EventsOff('fts:complete')
    EventsOff('fts:indexing')
    window.removeEventListener(UNDO_OPERATION_CREATED_EVENT, handleUndoOperationCreated as (e: Event) => void)
    window.removeEventListener(UNDO_OPERATION_COMPLETED_EVENT, handleUndoOperationCompleted as (e: Event) => void)
    if (reloadTimer) clearTimeout(reloadTimer)
    if (syncReloadTimer) clearTimeout(syncReloadTimer)
    if (searchDebounceTimer) clearTimeout(searchDebounceTimer)
    stopDialogGuardListener?.()
  })

  // Check FTS index status for current folder
  async function checkFTSIndexStatus() {
    if (!folderId || isVirtualFolderView) return
    try {
      const status = await GetFTSIndexStatus(folderId)
      if (status) {
        indexComplete = status.isComplete
        if (status.totalCount > 0) {
          indexProgress = Math.round((status.indexedCount / status.totalCount) * 100)
        }
      }
      isIndexing = await IsFTSIndexing()
    } catch (err) {
      console.error('Failed to check FTS index status:', err)
    }
  }

  // Track previous folder to detect actual changes
  let prevAccountId: string | null = null
  let prevFolderId: string | null = null

  // Remember the departing folder's pagination + scroll for the session so
  // returning to it restores the view (follow-up to #348).
  function rememberListState() {
    if (prevAccountId === null || prevFolderId === null) return
    sessionListState.set(`${prevAccountId}:${prevFolderId}`, {
      loadedCount: conversations.length,
      scrollTop: listContainerRef?.scrollTop ?? 0,
      selectedThreadId,
      focusedRowIdentity,
      conversations: conversations.slice(0, MAX_CACHED_FOLDER_ROWS),
      totalCount,
      filter: filterMode,
    })
    while (sessionListState.size > MAX_CACHED_FOLDER_LISTS) {
      const oldestKey = sessionListState.keys().next().value
      if (oldestKey === undefined) break
      sessionListState.delete(oldestKey)
    }
  }

  // Clear selection and search when folder changes
  $effect(() => {
    const currentAccount = isUnifiedView ? 'unified' : accountId
    const currentFolder = isUnifiedView ? folderId : folderId

    if (!isUnifiedView && (!accountId || !folderId)) {
      rememberListState()
      prevAccountId = null
      prevFolderId = null
      conversations = []
      frozen = null
      totalCount = 0
      checkedThreadIds = new Set()
      return
    }

    // Only reset and reload if folder actually changed
    if (currentAccount === prevAccountId && currentFolder === prevFolderId) return

    rememberListState()
    prevAccountId = currentAccount
    prevFolderId = currentFolder
    releaseFrozenOrder()
    filterMode = triageFilter || ''
    filterViaTriage = !!triageFilter
    loadGeneration++ // Invalidate any in-flight loads from the previous folder (#200)
    offset = 0
    virtualWarnings = ''; virtualCursor = ''; virtualIssues = ''; virtualQueryCursor = ''
    virtualCacheRefreshedAt = null
    void CancelMailSearch(virtualSearchSession)
    checkedThreadIds = new Set()
    lastClickedIndex = null
    // Clear search state when folder changes
    allMailSearch = false
    person = null; beforePerson = null
    localSearchGeneration++
    showSearch = false
    searchQuery = ''
    searchResults = []
    searchTotalCount = 0
    searchOffset = 0
    searchSource = preferServerSearch ? 'server' : 'local'
    serverSearchResults = []
    serverSearchCount = 0
    serverSearchTotalCount = 0
    serverSearchSelectionLocked = false
    serverSearchRequestState.cancel()
    // Show only this folder's own small, session-only header cache while its
    // index reloads. Never leave the previous folder's rows under the new name.
    const cached = sessionListState.get(`${currentAccount}:${currentFolder}`)
    const remembered = cached?.filter === filterMode ? cached : undefined
    if (remembered) {
      sessionListState.delete(`${currentAccount}:${currentFolder}`)
      sessionListState.set(`${currentAccount}:${currentFolder}`, remembered)
      conversations = remembered.conversations as message.Conversation[]
      totalCount = remembered.totalCount
      focusConversation(selectionAfterFolderSwitch(conversations, remembered, accountId || '', folderId || ''))
    }
    if (!remembered) {
      conversations = []
      totalCount = 0
      focusConversation(undefined)
    }
    listError = null
    virtualCacheRefreshedAt = null
    // Restore this folder's session state: reload the previously-paginated
    // window and put the scroll back after the matching query completes.
    const restoreCount = remembered && remembered.loadedCount > PAGE_SIZE ? remembered.loadedCount : undefined
    void RefreshViewHeaders(currentAccount!, currentFolder!).catch(err => console.warn('Header refresh failed', err))
    loadConversations(restoreCount, 'replace').then(() => {
      // Guard against rapid folder switches: only restore if we're still on
      // the folder this load was for.
      if (!remembered || prevAccountId !== currentAccount || prevFolderId !== currentFolder) {
        return
      }
      // Restore the selection (keyboard-nav anchor) so j/k continue from
      // where the user left off instead of the auto-selected first row —
      // only if the thread still exists in the reloaded window. A
      // remembered row that vanished is cleared, never left phantom.
      const restored = selectionAfterFolderSwitch(conversations, remembered, accountId || '', folderId || '')
      if (restored) focusConversation(restored)
      if (!restored && remembered.selectedThreadId) focusConversation(undefined)
      if (remembered.scrollTop > 0 && listContainerRef) {
        requestAnimationFrame(() => {
          listContainerRef!.scrollTop = remembered.scrollTop
        })
      }
    })
    checkFTSIndexStatus()
  })

  const filesShown = $derived(!!person && personTab === 'files')
  const isSearchMode = $derived(showSearch && (allMailSearch || searchQuery.trim().length > 0))

  // Compute selected message IDs from all checked conversations (for multi-select context menu)
  // Check normal, local-search and server-search result caches.
  // Use Set to deduplicate in case same conversation appears in both arrays
  const selectedMessageIds = $derived(
    [...new Set(
      [...conversations, ...searchResults, ...serverSearchResults]
        .filter((c) => checkedThreadIds.has(c.threadId))
        .flatMap((c: any) => c.messageIds || c.messages?.map((m: any) => m.id) || [])
    )]
  )

  // Keep account identity attached to list targets. Message IDs are local DB
  // keys, but the explicit operation contract must still prove which account
  // each selected copy belongs to before a mutation runs.
  function refsForConversation(conversation: any): { accountId: string; messageId: string }[] {
    const owningAccountId = conversation.accountId || accountId || ''
    if (!owningAccountId) return []
    const ids: string[] = conversation.messageIds || conversation.messages?.map((message: any) => message.id) || []
    return ids.map((messageId) => ({ accountId: owningAccountId, messageId }))
  }

  const selectedMessageRefs = $derived(
    [...new Map(
      [...conversations, ...searchResults, ...serverSearchResults]
        .filter((conversation: any) => checkedThreadIds.has(conversation.threadId))
        .flatMap((conversation: any) => refsForConversation(conversation))
        .map((ref) => [`${ref.accountId}:${ref.messageId}`, ref] as const)
    ).values()]
  )

  // Queue decisions must use the active source, not hidden search caches that
  // can carry the same message ID with a different canonical-resolution state.
  const selectedQueueRows = $derived(
    (isSearchMode ? (serverSearchMode ? serverSearchResults : searchResults) : conversations)
      .filter((conversation: any) => checkedThreadIds.has(conversation.threadId))
  )
  const selectedQueueReady = $derived(!selectedQueueRows.some(
    (conversation: any) => conversation._queueCanonical === false
  ))

  const selectedQueueRefs = $derived(
    [...new Map(
      selectedQueueRows
        .filter((conversation: any) => conversation._queueCanonical !== false)
        .map((conversation: any) => {
          const owningAccountId = conversation.accountId || accountId || ''
          return owningAccountId && owningAccountId !== 'unified' && owningAccountId !== 'virtual'
            ? [`${owningAccountId}:${conversation._canonicalConversationId || conversation.threadId}`, { accountId: owningAccountId, conversationId: conversation._canonicalConversationId || conversation.threadId }] as const
            : null
        })
        .filter((ref) => ref !== null)
    ).values()]
  )

  const selectedAllReadLater = $derived(
    selectedQueueRefs.length > 0 && selectedQueueRefs.every(ref => readLaterQueue.has(ref.accountId, ref.conversationId))
  )

  // Aggregated star/read state for multi-select context menu
  // Show "Star" if any selected is unstarred, show "Mark as Read" if any selected is unread
  const selectedHasUnstarred = $derived(
    [...conversations, ...searchResults, ...serverSearchResults]
      .filter((c) => checkedThreadIds.has(c.threadId))
      .some((c: any) => !c.isStarred)
  )
  const selectedHasUnread = $derived(
    [...conversations, ...searchResults, ...serverSearchResults]
      .filter((c) => checkedThreadIds.has(c.threadId))
      .some((c: any) => (c.unreadCount || 0) > 0)
  )

  // Clear multi-select (called when right-clicking on unchecked row)
  function clearSelection() {
    checkedThreadIds = new Set()
    lastClickedIndex = null
  }

  // Check if viewing unified inbox
  const isUnifiedView = $derived(accountId === 'unified' && !!folderId)
  const isVirtualFolderView = $derived(folderType === 'virtual' && !!folderId)

  function virtualFolderContains(realFolderId: string): boolean {
    const view = virtualFoldersStore.folders.find((item) => item.id === folderId)
    return !!view && (view.folderMode === 'exclude' ? !view.folderIds.includes(realFolderId) : view.folderIds.includes(realFolderId))
  }

  const folderTypesByID = $derived.by(() => {
    const result: Record<string, string> = {}
    const visit = (trees: folder.FolderTree[]) => {
      for (const tree of trees || []) {
        if (tree.folder) result[tree.folder.id] = tree.folder.type
        if (tree.children?.length) visit(tree.children)
      }
    }
    for (const account of accountStore.accounts) visit(account.folders)
    return result
  })
  let previousVirtualFolderID = ''
  let previousVirtualFolderCriteria = ''
  $effect(() => {
    const current = isVirtualFolderView
      ? virtualFoldersStore.folders.find((item) => item.id === folderId)
      : undefined
    const currentID = current?.id || ''
    const criteriaKey = current ? `${current.folderMode}:${current.readStatus}:${current.replyStatus}:${current.starStatus}:${current.dateWindow}:${current.folderIds.join('\u001f')}` : ''
    if (currentID && currentID === previousVirtualFolderID && criteriaKey !== previousVirtualFolderCriteria) scheduleReload()
    previousVirtualFolderID = currentID
    previousVirtualFolderCriteria = criteriaKey
  })

  // Unified sync fans out to real accounts, so accountStore.isAnySyncing is
  // also part of the busy state. This keeps Sync now disabled until the
  // operation is actually finished.
  const syncBusy = $derived(
    manualSyncing || syncing || (isUnifiedView && accountStore.isAnySyncing)
  )

  // A bound backend call can occasionally stall while SQLite is recovering a
  // lock after a hot reload. Never leave the message pane in a permanent
  // loading state: surface a retryable error instead.
  // Surface the underlying cause next to the generic text: a wedged backend,
  // a timeout and a bad query used to be indistinguishable in the banner.
  // The banner never shows raw internal error chains (#392); the full error is
  // logged to the console by each catch, and the helper logs its own cause.
  const loadFailureText = (_err: unknown) => $_('viewer.failedToLoadMessagesFriendly')
  const searchFailureText = (err: unknown) => {
    searchErrorKind = loadFailureKind(err)
    if (searchErrorKind === 'timeout') return $_('viewer.searchTimedOut')
    if (searchErrorKind === 'unreachable') return $_('viewer.searchHelperUnreachable')
    return loadFailureText(err)
  }

  function stopAutoRetry() {
    if (autoRetryTimer !== undefined) clearInterval(autoRetryTimer)
    autoRetryTimer = undefined
    autoRetryIn = null
  }

  // The list keeps trying on its own after a failure (10 s, 30 s, then every
  // minute). A folder switch, search or manual retry cancels the countdown.
  function scheduleAutoRetry(customLimit: number | undefined, mode: LoadMode) {
    stopAutoRetry()
    const generation = loadGeneration
    autoRetryIn = autoRetryDelaySeconds(autoRetryAttempt)
    autoRetryAttempt += 1
    autoRetryTimer = setInterval(() => {
      if (generation !== loadGeneration || isSearchMode || !listError) {
        stopAutoRetry()
        return
      }
      autoRetryIn = (autoRetryIn ?? 1) - 1
      if (autoRetryIn <= 0) {
        stopAutoRetry()
        void loadConversations(customLimit, mode === 'replace' ? 'passive' : mode)
      }
    }, 1000)
  }

  function retryListNow() {
    stopAutoRetry()
    void loadConversations(undefined, 'replace')
  }
  let transientLoadRetries = 0

  async function withLoadTimeout<T>(operation: Promise<T>, label: string, timeoutMs = 12_000): Promise<T> {
    let timeoutID: ReturnType<typeof setTimeout> | undefined
    try {
      return await Promise.race([
        operation,
        new Promise<T>((_resolve, reject) => {
          timeoutID = setTimeout(() => reject(new Error(`${label} timed out`)), timeoutMs)
        }),
      ])
    } finally {
      if (timeoutID !== undefined) clearTimeout(timeoutID)
    }
  }

  async function loadConversations(customLimit?: number, mode: LoadMode = 'passive', isTransientRetry = false) {
    if (!isTransientRetry) transientLoadRetries = 0
    // For unified view, we don't need accountId/folderId
    if (!isUnifiedView && !isVirtualFolderView && (!accountId || !folderId)) return

    // A normal folder query has no ownership of an active Local or Server
    // Search pane. Suppress it before setting loading or touching SQLite;
    // generation/stale checks below remain as protection for loads that began
    // before Search was activated.
    if (isSearchMode) {
      return
    }

    // Prevent concurrent loads — defer instead of dropping
    if (loading) {
      if (mode !== 'passive') { deferredLoad = { limit: customLimit, mode }; loadGeneration += 1 }
      else pendingReload = true
      return
    }

    loading = true
    listError = null
    settledRemovals = removals.filter(item => item.settled && !item.timer)

    // Capture offset and generation at start — both may change during async operations
    const currentOffset = offset
    const limit = customLimit ?? PAGE_SIZE
    const generation = loadGeneration
    const countRequest = ++countRequestSequence
    // A quiet transient retry keeps the loading state so the list does not flash
    // an empty state while it waits.
    let keepLoadingForRetry = false

    try {

      if (isVirtualFolderView) {
        // Instant first paint from the cached virtual-folder index; the live
        // SearchMail result below replaces it. Only paint an empty list so a
        // background refresh never flickers visible rows backward.
        if (currentOffset === 0 && !filterMode) {
          onlineCountRevision++
          void GetVirtualFolderCachedView(folderId!).then((view: searchModels.VirtualFolderCachedView | null) => {
            if (generation !== loadGeneration || isSearchMode || !view) return
            virtualCacheRefreshedAt = view.refreshedAt ? new Date(view.refreshedAt) : null
            if (conversations.length === 0 && (view.conversations?.length ?? 0) > 0) {
              conversations = withoutRemoved(view.conversations)
              totalCount = conversations.length
            }
          }).catch((cacheError: unknown) => console.warn('Virtual folder cache view failed:', cacheError))
        }
        const response = await SearchMail(new mailservice.MailSearchRequest({sessionId: virtualSearchSession, query: '', accountIds: [], virtualFolderId: folderId!, filter: filterMode, cursor: currentOffset === 0 ? '' : virtualCursor, limit: Math.min(limit, 100)}))
        if (generation !== loadGeneration || isSearchMode) return
        virtualCursor = response.cursor || ''
        virtualWarnings = (response.issues || []).filter(item => item.warning).map(item => `${item.accountName}: ${item.message}`).join(' · ')
        virtualIssues = (response.issues || []).filter(item => !item.warning).map(item => `${item.accountName}: ${item.message}`).join(' · ')
        let items = response.conversations || []
        if (currentOffset === 0 && lastLoadedFolderId === folderId && virtualCursor) {
          items = await extendAnchorWindow(items, viewportAnchorKey(), row => mailRowKey(row, accountId), async () => {
            if (!virtualCursor || generation !== loadGeneration || isSearchMode) return []
            const page = await SearchMail(new mailservice.MailSearchRequest({sessionId: virtualSearchSession, query: '', accountIds: [], virtualFolderId: folderId!, filter: filterMode, cursor: virtualCursor, limit: 100}))
            virtualCursor = page.cursor || ''
            return page.conversations || []
          })
          if (generation !== loadGeneration || isSearchMode) return
        }
        // A page of known mail only would make "load more" do nothing.
        while (currentOffset !== 0 && virtualCursor && items.every(item => frozen?.latest.some(row => rowKey(row) === rowKey(item)))) {
          const page = await SearchMail(new mailservice.MailSearchRequest({sessionId: virtualSearchSession, query: '', accountIds: [], virtualFolderId: folderId!, filter: filterMode, cursor: virtualCursor, limit: 100}))
          if (generation !== loadGeneration || isSearchMode) return
          virtualCursor = page.cursor || ''
          items = page.conversations || []
        }
        // A quiet refresh asks for the first page only. It says nothing about
        // the older mail loaded below it, which stays.
        const oldest = items.at(-1)
        if (currentOffset === 0 && mode === 'passive' && virtualCursor && oldest && frozen && lastLoadedFolderId === folderId) {
          const keys = new Set(items.map(rowKey)), end = Date.parse(String(oldest.latestDate))
          items = [...items, ...frozen.latest.filter(row => !keys.has(rowKey(row)) && Date.parse(String(row.latestDate)) < end)]
        }
        // Keep already visible mail during provider failures; errors are not an
        // empty mailbox. Accounts that returned successfully still contribute.
        const failedAccounts = new Set((response.issues || []).filter(item => !item.warning).map(item => item.accountId))
        if (currentOffset === 0 && failedAccounts.size && lastLoadedFolderId === folderId) {
          const keys = new Set(items.map(item => `${item.accountId}:${item.threadId}`))
          for (const prior of conversations) if (failedAccounts.has(prior.accountId || '') && !keys.has(`${prior.accountId}:${prior.threadId}`)) items.push(prior)
        }
        await replaceConversationRows(currentOffset === 0 ? items : [...new Map([...(frozen?.latest ?? conversations), ...items].map(c => [rowKey(c), c])).values()], currentOffset === 0, mode)

        listError = conversations.length === 0 && virtualIssues ? virtualIssues : null
        totalCount = (frozen?.latest.length ?? conversations.length) + (virtualCursor ? 1 : 0)
        lastLoadedFolderId = folderId
        return
      }
      let resolvedCount: number | null = null
      let listRendered = false
      const countPromise = withLoadTimeout(
        isVirtualFolderView
          ? GetVirtualFolderCount(folderId!)
          : isUnifiedView
            ? GetUnifiedFolderCount(folderId!, filterMode)
            : GetConversationCount(accountId!, folderId!, filterMode),
        'conversation count',
        4_000,
      ).catch((countError) => {
        console.warn('Failed to count conversations; rendering loaded results:', countError)
        return null
      })
      void countPromise.then((count) => {
        if (count === null || generation !== loadGeneration || countRequest !== countRequestSequence) return
        resolvedCount = count
        if (listRendered) {
          totalCount = count
        }
      })
      let convList = await withLoadTimeout(
        isVirtualFolderView
          ? GetVirtualFolderConversations(folderId!, currentOffset, limit, getMessageListSortOrder())
          : isUnifiedView
            ? GetUnifiedFolderConversations(folderId!, currentOffset, limit, getMessageListSortOrder(), filterMode)
            : GetConversations(accountId!, folderId!, currentOffset, limit, getMessageListSortOrder(), filterMode),
        'conversation list',
      )
      // Discard stale result — folder was switched while this load was in-flight (#200)
      if (generation !== loadGeneration || isSearchMode) {
        return
      }

      if (currentOffset !== 0) {
        conversations = reconcilePassiveRows(convList || [], 'append')
        totalCount = Math.max(totalCount, currentOffset + (convList?.length ?? 0))
        listRendered = true
        if (resolvedCount !== null) totalCount = resolvedCount
        return
      }

      if (lastLoadedFolderId === folderId && convList?.length) {
        let nextOffset = convList.length
        convList = await extendAnchorWindow(convList, viewportAnchorKey(), row => mailRowKey(row, accountId), async () => {
          if (generation !== loadGeneration || isSearchMode) return []
          const rows = await withLoadTimeout(
            isUnifiedView
              ? GetUnifiedFolderConversations(folderId!, nextOffset, PAGE_SIZE, getMessageListSortOrder(), filterMode)
              : GetConversations(accountId!, folderId!, nextOffset, PAGE_SIZE, getMessageListSortOrder(), filterMode),
            'scroll anchor headers',
          )
          nextOffset += rows?.length ?? 0
          return rows || []
        })
        if (generation !== loadGeneration || isSearchMode) return
      }
      await replaceConversationRows(convList || [], true, mode)
      totalCount = (frozen?.latest.length ?? conversations.length) + ((convList?.length ?? 0) >= limit ? 1 : 0)
      listRendered = true
      if (resolvedCount !== null) totalCount = resolvedCount

      // Apply any flag changes that arrived while we were loading.
      // This fixes the race where MarkAsRead fires before the new array is ready.
      if (pendingFlagChanges.length > 0) {
        for (const change of pendingFlagChanges) {
          for (const c of conversations) {
            const affectedCount = (c.messageIds || []).filter(
              (id: string) => change.messageIds.includes(id)
            ).length
            if (affectedCount > 0) {
              const delta = change.isRead ? -affectedCount : affectedCount
              c.unreadCount = Math.max(0, (c.unreadCount || 0) + delta)
            }
          }
        }
        pendingFlagChanges = []
        flagChangesPending()
      }

      lastLoadedFolderId = folderId

      // Folder navigation starts with no selection: the reading pane keeps
      // its empty state and no row is highlighted until the user picks a
      // conversation (Down starts at the first row). Returning to a folder
      // visited this session restores its remembered selection after this
      // load resolves; reader/history restore reapplies its own selection.
      if (conversations.length === 0) {
        focusConversation(undefined)
        return
      }
      for (const conv of conversations.slice(0, 5)) {
        prefetchConversationBodies(conv)
      }
    } catch (err) {
      // Discard stale error — folder was switched while this load was in-flight (#200)
      if (generation !== loadGeneration || isSearchMode) {
        return
      }
      if (isExpectedSearchCancellation(err)) return
      console.error('Failed to load messages:', err)
      if (isTransientLoadError(err) && transientLoadRetries < MAX_TRANSIENT_LOAD_RETRIES) {
        // Quiet retry: a brief lock usually clears. Keep showing the loading state.
        transientLoadRetries += 1
        keepLoadingForRetry = true
        const retryGeneration = loadGeneration
        setTimeout(() => {
          loading = false
          if (retryGeneration === loadGeneration && !isSearchMode) void loadConversations(customLimit, mode, true)
        }, TRANSIENT_LOAD_RETRY_DELAY_MS * transientLoadRetries)
      } else {
        listError = loadFailureText(err)
        listErrorKind = loadFailureKind(err)
        scheduleAutoRetry(customLimit, mode)
      }
    } finally {
      if (generation === loadGeneration && listError === null && !keepLoadingForRetry) {
        autoRetryAttempt = 0
        stopAutoRetry()
      }
      if (!keepLoadingForRetry) loading = false
      if (deferredLoad) {
        const request = deferredLoad
        deferredLoad = null
        pendingReload = false
        void loadConversations(request.limit, request.mode)
      }
      // Flush any deferred reload (from sync event during load or dialog guard).
      // Only the latest-generation load should drive the flush — otherwise a
      // stale completion could fire scheduleReload redundantly.
      if (pendingReload && !isDialogGuardActive()) {
        pendingReload = false
        // A newer folder load can be deferred behind this request. Start it
        // against the current view after the older generation has released
        // the loading lock.
        if (generation === loadGeneration) scheduleReload()
        else void loadConversations()
      }
    }
  }

  export async function syncFolder() {
    // Prevent repeated clicks while the Wails/backend progress event catches up.
    if (manualSyncing) return
    releaseFrozenOrder()

    // virtual:archive is derived from All Mail; it is never a valid IMAP
    // folder ID and must not reach SyncFolder.
    if (!isUnifiedView && folderId === 'virtual:archive') {
      await loadConversations(Math.max(conversations.length, PAGE_SIZE), 'replace')
      return
    }

    if (isVirtualFolderView) {
      const view = folderId!
      const generation = loadGeneration
      manualSyncing = true
      listError = null
      try {
        await refreshVirtualView({
          refreshCache: () => SyncVirtualFolder(view),
          isCurrent: () => folderId === view && generation === loadGeneration && !isSearchMode,
          reset: () => {
            offset = 0
            virtualCursor = ''
          },
          reload: () => loadConversations(Math.max(conversations.length, PAGE_SIZE), 'replace'),
        })
        virtualIssues = ''
      } catch (err) {
        if (folderId === view && generation === loadGeneration && !isExpectedSearchCancellation(err)) {
          virtualIssues = String(err)
        }
      } finally {
        manualSyncing = false
      }
      return
    }

    if (!isUnifiedView && (!accountId || !folderId)) return

    manualSyncing = true
    listError = null

    try {
      const totalLoaded = Math.max(conversations.length, PAGE_SIZE)

      if (isUnifiedView) {
        await SyncUnifiedFolder(folderId!)
      } else {
        await SyncFolder(accountId!, folderId!)
      }

      offset = 0
      await loadConversations(totalLoaded, 'replace')


    } catch (err) {
      console.error('Failed to sync folder:', err)
      listError = loadFailureText(err)
    } finally {
      manualSyncing = false
    }
  }

  // Cancel folder sync
  export async function cancelFolderSync() {
    if (isUnifiedView || isVirtualFolderView || !accountId || !folderId) return

    try {
      await CancelFolderSync(accountId, folderId)
    } catch (err) {
      console.error('Failed to cancel folder sync:', err)
    }
  }

  // Toggle folder sync (start if not running, cancel if running) - for keyboard shortcut and UI
  export async function toggleFolderSync() {
    if (syncing) {
      await cancelFolderSync()
      return
    }
    await syncFolder()
  }

  // Force re-sync folder (clears bodies & attachments, then re-fetches)
  async function forceSyncFolder() {
    releaseFrozenOrder()
    if (isUnifiedView || isVirtualFolderView || !accountId || !folderId) return

    listError = null

    try {
      await ForceSyncFolder(accountId, folderId)
      offset = 0
      await loadConversations(undefined, 'replace')
    } catch (err) {
      console.error('Failed to force re-sync folder:', err)
      listError = loadFailureText(err)
    }
  }

  function insertSearchOperator(value: string) {
    const start = searchInputRef?.selectionStart ?? searchQuery.length
    const end = searchInputRef?.selectionEnd ?? searchQuery.length
    const prefix = start > 0 && !/\s/.test(searchQuery[start - 1]) ? ' ' : ''
    const suffix = end < searchQuery.length && !/\s/.test(searchQuery[end]) ? ' ' : ''
    searchQuery = searchQuery.slice(0, start) + prefix + value + suffix + searchQuery.slice(end)
    handleSearchInput()
    requestAnimationFrame(() => {
      searchInputRef?.focus()
      const position = start + prefix.length + value.length
      searchInputRef?.setSelectionRange(position, position)
    })
  }

  // Handle search input with debounce
  function handleSearchInput() {
    releaseFrozenOrder()
    searchTypedAt = performance.now()
    checkedThreadIds = new Set()
    selectedThreadId = null
    localSearchGeneration++
    serverSearchRequestState.cancel()
    void CancelMailSearch(virtualSearchSession)
    onSearchQueryChange?.(searchQuery)
    if (searchDebounceTimer) clearTimeout(searchDebounceTimer)

    if (!searchQuery.trim()) {
      // Clear search immediately if query is empty
      searchResults = []
      searchTotalCount = 0
      serverSearchResults = []
      serverSearchCount = 0
      serverSearchTotalCount = 0
      searchSource = !allMailSearch && preferServerSearch ? 'server' : 'local'
      localSearchGeneration += 1
      isSearching = false
      serverSearchSelectionLocked = false
      localSearchError = null
      serverSearchError = null
      serverSearchRequestState.cancel()
      serverResultFetchGeneration += 1
      return
    }

    if (searchSource === 'server') serverSearchError = null
    else localSearchError = null

    searchDebounceTimer = setTimeout(() => {
      if (searchSource === 'server') {
        void performServerSearch()
      } else {
        void performSearch()
      }
    }, 300)
  }

  // Perform the actual search
  async function performSearch(preserveSelection: boolean = false) {
    const query = searchQuery.trim()
    if (!query) {
      searchResults = []
      searchTotalCount = 0
      searchOffset = 0
      return
    }

    isSearching = true
    localSearchError = null
    searchOffset = 0  // Reset offset for new search
    const generation = ++localSearchGeneration
    const started = performance.now()

    try {
      let results: any[] = []
      let count = 0

      if (person) {
        const page = await GetPersonThreads(person.email, 0, PAGE_SIZE)
        if (generation !== localSearchGeneration || !person) return
        results = personRows(page.conversations || [], person, sentToLabel)
        count = page.total
      } else if (allMailSearch || isVirtualFolderView) {
        const response = await SearchMail(new mailservice.MailSearchRequest({sessionId: virtualSearchSession, query, accountIds: allMailSearch && searchAccountScope ? [searchAccountScope] : [], virtualFolderId: allMailSearch ? '' : folderId!, filter: filterMode, cursor: '', limit: PAGE_SIZE}))
        results = response.conversations || []
        if (generation !== localSearchGeneration || query !== searchQuery.trim()) return
        virtualQueryCursor = response.cursor || ''
        count = results.length + (virtualQueryCursor ? 1 : 0)
        virtualWarnings = (response.issues || []).filter(item => item.warning).map(item => `${item.accountName}: ${item.message}`).join(' · ')
        virtualIssues = (response.issues || []).filter(item => !item.warning).map(item => `${item.accountName}: ${item.message}`).join(' · ')

      } else if (isUnifiedView) {
        ;[results, count] = await Promise.all([
          SearchUnifiedFolder(folderId!, query, 0, PAGE_SIZE, filterMode),
          GetSearchCountUnifiedFolder(folderId!, query, filterMode),
        ])
      } else if (accountId && folderId) {
        ;[results, count] = await Promise.all([
          SearchConversations(accountId, folderId, query, 0, PAGE_SIZE, filterMode),
          GetSearchCount(accountId, folderId, query, filterMode),
        ])
      }

      if (generation !== localSearchGeneration || query !== searchQuery.trim() || searchSource !== 'local') {
        return
      }
      const received = results || []
      results = withoutRemoved(received)
      count = Math.max(results.length, count - (received.length - results.length))
      searchResults = sortSearchRows(results)
      searchLatencyMs = Math.round(performance.now() - started)
      if (import.meta.env.DEV && allMailSearch) console.debug('[search timing]', {phase: 'list-first-page', query, requestMs: searchLatencyMs, inputToResultsMs: Math.round(performance.now() - searchTypedAt), count: searchResults.length})
      searchTotalCount = count
      // A list action chooses its own successor. Ordinary local searches
      // retain the existing keyboard-navigation anchor behavior.
      if (!preserveSelection && !filesShown && searchResults.length > 0) {
        focusConversation((person && searchResults.find(row => isOpenRow(row))) || searchResults[0])
      }
    } catch (err) {
      if (generation !== localSearchGeneration || query !== searchQuery.trim() || searchSource !== 'local') {
        return
      }
      if (isExpectedSearchCancellation(err)) return
      console.error('Search failed:', err)
      localSearchError = searchFailureText(err)
    } finally {
      if (generation === localSearchGeneration) isSearching = false
    }
  }

  // Load more search results (pagination)
  async function loadMoreSearchResults() {
    const query = searchQuery.trim()
    if (!query || isSearching) return

    // Cancel any pending search debounce to prevent race conditions
    if (searchDebounceTimer) {
      clearTimeout(searchDebounceTimer)
      searchDebounceTimer = null
    }

    isSearching = true
    const generation = ++localSearchGeneration
    const newOffset = searchOffset + PAGE_SIZE

    try {
      let results: any[] = []
      if (person) {
        const page = await GetPersonThreads(person.email, newOffset, PAGE_SIZE)
        if (generation !== localSearchGeneration || !person) return
        results = personRows(page.conversations || [], person, sentToLabel)
        // An empty page ends the list even if mail left it meanwhile.
        searchTotalCount = results.length ? page.total : searchResults.length
      } else if (allMailSearch || isVirtualFolderView) {
        if (!virtualQueryCursor) return
        const response = await SearchMail(new mailservice.MailSearchRequest({ sessionId: virtualSearchSession, query, accountIds: allMailSearch && searchAccountScope ? [searchAccountScope] : [], virtualFolderId: allMailSearch ? '' : folderId!, filter: filterMode, cursor: virtualQueryCursor, limit: PAGE_SIZE }))
        if (generation !== localSearchGeneration || query !== searchQuery.trim()) return
        results = response.conversations || []
        virtualQueryCursor = response.cursor || ''
        virtualWarnings = (response.issues || []).filter(item => item.warning).map(item => `${item.accountName}: ${item.message}`).join(' · ')
        virtualIssues = (response.issues || []).filter(item => !item.warning).map(item => `${item.accountName}: ${item.message}`).join(' · ')
      } else if (isUnifiedView) {
        results = await SearchUnifiedFolder(folderId!, query, newOffset, PAGE_SIZE, filterMode)
      } else if (accountId && folderId) {
        results = await SearchConversations(accountId, folderId, query, newOffset, PAGE_SIZE, filterMode)
      }

      if (generation !== localSearchGeneration || query !== searchQuery.trim()) return
      results = withoutRemoved(results || [])
      if (results.length > 0) {
        const seen = new Set(searchResults.map(item => `${item.accountId}:${item.threadId}`))
        searchResults = sortSearchRows([...searchResults, ...results.filter(item => !seen.has(`${item.accountId}:${item.threadId}`))])
        searchOffset = newOffset
      }
      if (!person && (allMailSearch || isVirtualFolderView)) searchTotalCount = searchResults.length + (virtualQueryCursor ? 1 : 0)
    } catch (err) {
      if (generation !== localSearchGeneration || query !== searchQuery.trim()) return
      if (isExpectedSearchCancellation(err)) return
      console.error('Load more search results failed:', err)
      localSearchError = searchFailureText(err)
    } finally {
      if (generation === localSearchGeneration) isSearching = false
    }
  }

  // Clear search and return to normal view
  function clearSearch() {
    releaseFrozenOrder()
    allMailSearch = false
    person = null
    virtualIssues = ''; virtualQueryCursor = ''
    void CancelMailSearch(virtualSearchSession)
    searchQuery = ''
    onSearchQueryChange?.('')
    searchResults = []
    searchTotalCount = 0
    searchOffset = 0
    showSearch = false
    searchSource = preferServerSearch ? 'server' : 'local'
    localSearchGeneration += 1
    isSearching = false
    serverSearchResults = []
    serverSearchCount = 0
    serverSearchTotalCount = 0
    isServerSearching = false
    serverSearchRequestState.cancel()
    serverResultFetchGeneration += 1
    serverSearchSelectionLocked = false
    if (searchDebounceTimer) clearTimeout(searchDebounceTimer)
  }

  // Handle keyboard events in search input
  function handleSearchKeydown(event: KeyboardEvent) {
    switch (true) {
      case event.key === 'Enter' && event.shiftKey:
        event.preventDefault()
        if (isUnifiedView) return
        handleShiftEnter()
        break
      case event.key === 'Enter':
        // Move focus from search input to message list so user can navigate with arrow keys
        event.preventDefault()
        searchInputRef?.blur()
        listContainerRef?.focus()
        break
    }
  }

  // Shift+Enter is an explicit request to search the current query on IMAP.
  function handleShiftEnter() {
    const query = searchQuery.trim()
    if (!query) return
    startServerSearch()
  }

  function startServerSearch() {
    if (allMailSearch) { void performSearch(); return }
    if (!searchQuery.trim()) return
    if (isUnifiedView && folderId !== 'inbox') {
      toasts.error('Server search is currently available for unified Inbox only')
      return
    }
    // An explicit action is never a toggle and never a no-op for a same
    // query. It either shows the current server cache while the request runs
    // or replaces it with the authoritative reply.
    if (searchSource !== 'server') {
      searchSource = 'server'
      localSearchGeneration += 1
      isSearching = false
      loadGeneration += 1
      loading = false
      serverSearchSelectionLocked = false
    }
    void performServerSearch()
  }

  function switchToLocalSearch() {
    searchSource = 'local'
    serverSearchRequestState.cancel()
    serverResultFetchGeneration += 1
    isServerSearching = false
  }

  function refreshActiveSearch() {
    releaseFrozenOrder()
    if (searchSource === 'server') {
      void performServerSearch()
      return
    }
    void performSearch(true)
  }

  // Perform IMAP server-side search. limit=0 means no limit (show all).
  async function performServerSearch(limit: number = SERVER_SEARCH_LIMIT, preserveSelection: boolean = false) {
    const query = searchQuery.trim()
    if (!query || isVirtualFolderView || (!isUnifiedView && (!accountId || !folderId))) return

    // Unified IMAP search is scoped to Inbox; startServerSearch keeps the
    // visible source local for unsupported unified folders.
    if (isUnifiedView && folderId !== 'inbox') {
      toasts.error('Server search is currently available for unified Inbox only')
      return
    }

    isServerSearching = true
    serverSearchError = null
    const requestGeneration = serverSearchRequestState.begin(query)
    try {
      const response = isUnifiedView
        ? await IMAPSearchUnifiedInbox(query, limit)
        : await IMAPSearchFolder(accountId!, folderId!, query, limit)
      if (!serverSearchRequestState.accepts(requestGeneration, query) || searchSource !== 'server') {
        return
      }
      const receivedItems = (response?.results || []).map(adaptServerResult)
      const { results: items, suppressed } = serverSearchRequestState.filter(withoutRemoved(receivedItems))
      serverSearchResults = items
      serverSearchCount = items.length
      serverSearchTotalCount = Math.max(items.length, (response?.totalCount ?? receivedItems.length) - suppressed)
      if (!preserveSelection && !serverSearchSelectionLocked && items.length > 0) {
        focusConversation(items[0])
      }
    } catch (err) {
      if (!serverSearchRequestState.accepts(requestGeneration, query) || searchSource !== 'server') {
        return
      }
      console.error('Server search failed:', err)
      serverSearchError = searchFailureText(err)
    } finally {
      if (serverSearchRequestState.accepts(requestGeneration, query)) isServerSearching = false
    }
  }

  // Map IMAPSearchResult to ConversationRow-compatible shape
  function adaptServerResult(r: any): any {
    return {
      // Stable UI identity never becomes a bare canonical ID: those can match across accounts.
      threadId: `server-${serverSearchResultIdentity({ accountId: r.accountId, folderId: r.folderId, _uid: r.uid, threadId: r.messageId || '' })}`,
      _canonicalConversationId: '',
      subject: r.subject,
      snippet: r.isLocal ? r.snippet : '',
      messageCount: 1,
      unreadCount: r.isRead ? 0 : 1,
      hasAttachments: r.hasAttachments,
      isStarred: r.isStarred,
      latestDate: r.date,
      participants: [{ name: r.fromName, email: r.fromEmail }],
      messageIds: r.messageId ? [r.messageId] : [],
      accountId: r.accountId,
      folderId: r.folderId,
      _isLocal: r.isLocal,
      _queueCanonical: false,
      _uid: r.uid,
    }
  }

  // Toggle search visibility
  function toggleSearch() {
    showSearch = !showSearch
    if (showSearch) {
      if (filterMode) searchSource = 'local'
      // Focus input after it appears
      setTimeout(() => searchInputRef?.focus(), 50)
      return
    }
    clearSearch()
  }

  // Check if we're in search mode with results
  const unavailableReplyLaterRefs = $derived(
    isUnifiedView && (folderId === 'readLater' || folderId === 'replyLater') && !isSearchMode && replyLaterQueue.ready
      ? replyLaterQueue.refs.filter(ref => ref.indexed === false)
      : []
  )
  const visibleError = $derived(
    isSearchMode
      ? (searchSource === 'server' ? serverSearchError : localSearchError)
      : listError
  )
  const visibleErrorKind = $derived(isSearchMode ? searchErrorKind : listErrorKind)
  // Grouping applies in every folder and view (#448); search has its own layout.
  const canUseInboxDisplay = $derived(!isSearchMode)

  // The list shared by rendering, keyboard navigation and action follow-up.
  // Inbox cards deliberately omit collapsed and "Show all" rows, so using the
  // raw backend list here would select a conversation the user cannot see.
  const activeList = $derived(
    isSearchMode
      ? (serverSearchMode ? serverSearchResults : searchResults)
      : canUseInboxDisplay
        ? flattenVisibleInboxGroups(
          inboxGroups(),
          collapsedInboxGroups,
          inboxDisplayMode === 'chronological',
          visibleInboxConversations,
        )
        : conversations
  )
  // What every row shares needs no mark on each (Selkeä, marks on the content).
  // The inboxes of several accounts count as one folder.
  const foldersDiffer = $derived(new Set(activeList.map((row: any) => {
    const type = row.folderType || accountStore.folderIndex[row.folderId]?.type
    return type && type !== 'folder' ? type : row.folderId || ''
  })).size > 1)
  // By identity, not by place, so the rows below a removed one are not drawn
  // again. The same conversation can be listed twice, once per folder.
  const searchRowKeys = $derived.by(() => {
    const seen = new Map<string, number>()
    return (serverSearchMode ? serverSearchResults : searchResults).map(row => {
      const key = rowKey(row), nth = seen.get(key) ?? 0
      seen.set(key, nth + 1)
      return `${key}#${nth}`
    })
  })
  const activeCount = $derived(
    isSearchMode
      ? (serverSearchMode ? serverSearchTotalCount : searchTotalCount)
      : totalCount
  )

  // Resolve every visible sender through the same batch path. Contact photos are
  // optional, but brand-logo lookup must not depend on that display preference.
  $effect(() => {
    const list = activeList
    const configuredAccountEmails = new Set(
      accountStore.accounts.map(item => item.account.email.trim().toLowerCase()).filter(Boolean)
    )
    const t = setTimeout(() => {
      const emails: string[] = []
      for (const c of list) {
        const email = c?.participants?.[0]?.email
        if (email) {
          emails.push(email)
        }
      }
      const accountEmails = emails.filter(email => configuredAccountEmails.has(email.trim().toLowerCase()))
      const ensureLogos = (logoEmails: string[]) => {
        const domains = logoEmails.map(domainFromEmail).filter(Boolean)
        if (!domains.length) return
        void senderLogos.ensure(domains)
      }
      if (!getShowMessageListProfilePics()) {
        void contactPhotos.ensure(accountEmails)
        ensureLogos(emails.filter(email => !configuredAccountEmails.has(email.trim().toLowerCase())))
        return
      }
      void contactPhotos.ensure(emails).then(() => {
        ensureLogos(emails.filter(email => !configuredAccountEmails.has(email.trim().toLowerCase()) && !contactPhotos.get(email)))
      }).catch(() => {
        // A contact lookup must never suppress the independent logo fallback.
        ensureLogos(emails.filter(email => !configuredAccountEmails.has(email.trim().toLowerCase())))
      })
    }, 150)
    return () => clearTimeout(t)
  })

  function toggleSetEntry(set: Set<string>, key: string) {
    if (set.has(key)) {
      set.delete(key)
      return
    }
    set.add(key)
  }

  function selectConversation(threadId: string, index: number, event?: MouseEvent) {
    // Shift+click: range select (preserve anchor)
    if (event?.shiftKey) {
      const start = lastClickedIndex !== null ? Math.min(lastClickedIndex, index) : index
      const end = lastClickedIndex !== null ? Math.max(lastClickedIndex, index) : index
      const newChecked = new Set(checkedThreadIds)
      for (let i = start; i <= end; i++) {
        newChecked.add(activeList[i].threadId)
      }
      checkedThreadIds = newChecked
      return
    }

    // Update anchor for non-shift clicks
    lastClickedIndex = index

    // Ctrl/Cmd+click: toggle single checkbox without changing selection
    if (event?.ctrlKey || event?.metaKey) {
      const newChecked = new Set(checkedThreadIds)
      toggleSetEntry(newChecked, threadId)
      checkedThreadIds = newChecked
      return
    }

    // Normal click - select for viewing, clear checks
    checkedThreadIds = new Set()
    focusConversation(activeList[index])

    openConversation(activeList[index] as any)
  }

  // Opening is shared by mouse and keyboard. Only mouse selection resets checks.
  function openConversation(conversation: any) {
    if (!conversation) return
    if (!isSearchMode && frozen && !frozen.latest.some(row => rowKey(row) === rowKey(conversation))) {
      const view = currentListView()
      const selected = selectedThreadId
      const id = conversation.messageIds?.[0]
      // A retained row may merely be excluded by an unread filter, or it may
      // have been removed elsewhere. Verify before routing it to the reader.
      if (!id) { toasts.error($_('messageList.retainedUnavailable')); return }
      void GetMessage(id).then(message => {
        if (!message?.id) {
          // The backend answers null only when the row is gone (moved or
          // deleted elsewhere): drop it now rather than asking for a re-sort
          // on every click (owner 2026-12-15).
          if (view === currentListView() && frozen) {
            frozen = dropFrozenRows(frozen, new Set([rowKey(conversation)]), rowKey)
            conversations = frozenRows(frozen, rowKey)
          }
          toasts.info($_('messageList.retainedGone'))
          return
        }
        if (view !== currentListView() || selectedThreadId !== selected) return
        openVerifiedConversation(conversation)
      }).catch(() => {
        // A failed lookup proves nothing about the message: keep the row.
        toasts.error($_('messageList.retainedLookupFailed'))
      })
      return
    }
    openVerifiedConversation(conversation)
  }

  function openVerifiedConversation(conversation: any) {
    serverResultFetchGeneration += 1
    const threadId = conversation.threadId
    // For unified view or search, use real folderId and accountId from conversation data
    const realFolderId = (isUnifiedView || isVirtualFolderView || isSearchMode) && conversation.folderId ? conversation.folderId : folderId!
    const realAccountId = (isUnifiedView || isVirtualFolderView || isSearchMode) && conversation.accountId ? conversation.accountId : accountId!

    // If this is a non-local server result, fetch it first
    if (searchSource === 'server' && conversation._isLocal === false && conversation._uid) {
      fetchAndSelectServerResult(conversation, realFolderId, realAccountId)
      return
    }
    if (searchSource === 'server' && conversation._queueCanonical === false && conversation._isLocal) {
      void resolveLocalServerConversation(conversation, realFolderId, realAccountId)
      return
    }
    onConversationSelect?.(conversation._canonicalConversationId || threadId, realFolderId, realAccountId, conversation.subject)
  }

  async function resolveLocalServerConversation(result: any, folder: string, account: string) {
    const generation = ++serverResultFetchGeneration
    const query = searchQuery.trim()
    const selectionAtStart = selectedThreadId
    try {
      const message = await GetMessage(result.messageIds?.[0] || '')
      if (generation !== serverResultFetchGeneration || selectedThreadId !== selectionAtStart || searchSource !== 'server' || query !== searchQuery.trim() || !serverSearchResults.includes(result) || message?.accountId !== account || !message.id) return
      const canonicalId = message.threadId || message.id
      serverSearchResults = serverSearchResults.map(item => item === result ? { ...item, _canonicalConversationId: canonicalId, _queueCanonical: true } : item)
      focusConversation(result)
      onConversationSelect?.(canonicalId, folder, account, result.subject)
    } catch (error) {
      if (generation !== serverResultFetchGeneration || selectedThreadId !== selectionAtStart) return
      toasts.error(String(error))
    }
  }

  // Fetch a non-local server result, save locally, update the result, then select
  async function fetchAndSelectServerResult(conversation: any, realFolderId: string, realAccountId: string) {
    const generation = ++serverResultFetchGeneration
    const query = searchQuery.trim()
    const selectionAtStart = selectedThreadId
    const identity = serverSearchResultIdentity(conversation)
    try {
      const msg = await FetchServerMessage(realAccountId, realFolderId, conversation._uid)
      if (generation !== serverResultFetchGeneration || selectedThreadId !== selectionAtStart || searchSource !== 'server' || query !== searchQuery.trim() || !serverSearchResults.some(result => serverSearchResultIdentity(result) === identity)) {
        return
      }
      if (msg?.accountId === realAccountId && msg.id) {
        // Update the server result to be local
        const idx = serverSearchResults.findIndex(result => serverSearchResultIdentity(result) === identity)
        if (idx >= 0) {
          serverSearchResults[idx] = {
            ...serverSearchResults[idx],
            _canonicalConversationId: msg.threadId || msg.id,
            messageIds: [msg.id],
            snippet: msg.snippet || '',
            _isLocal: true,
            _queueCanonical: !!(msg.threadId || msg.id),
            _uid: conversation._uid,
          }
          serverSearchResults = serverSearchResults
          focusConversation(serverSearchResults[idx])
        }
        onConversationSelect?.(msg.threadId || msg.id, realFolderId, realAccountId, msg.subject)
      }
    } catch (err) {
      if (generation !== serverResultFetchGeneration || selectedThreadId !== selectionAtStart || searchSource !== 'server' || query !== searchQuery.trim()) {
        return
      }
      if (isMissingServerSearchResult(err)) {
        invalidateServerSearchResults([], [serverSearchResultIdentity(conversation)])
        return
      }
      console.error('Failed to fetch server message:', err)
      serverSearchError = loadFailureText(err)
    }
  }

  function isMissingServerSearchResult(err: unknown): boolean {
    return /message not found on server|folder not found/i.test(String(err))
  }

  function invalidateServerSearchResults(messageIds: Iterable<string>, identities: Iterable<string> = []) {
    const affectedMessageIds = new Set(messageIds)
    const affectedIdentities = new Set(identities)
    const invalidatedIdentities = new Set(affectedIdentities)
    for (const result of serverSearchResults) {
      if (result.messageIds?.some((id: string) => affectedMessageIds.has(id))) {
        invalidatedIdentities.add(serverSearchResultIdentity(result))
      }
    }
    const selected = selectedThreadId
    const selectedResult = selected
      ? serverSearchResults.find(result => result.threadId === selected)
      : undefined
    if (selectedResult && (selectedResult.messageIds?.some((id: string) => affectedMessageIds.has(id)) || affectedIdentities.has(serverSearchResultIdentity(selectedResult)))) {
      // Events are emitted during the backend action, before its promise and
      // handleActionComplete resolve. Preserve the visual origin for the
      // shared auto-select rule before removing the row.
      pendingServerActionSelection ??= captureAutoSelectNext(activeList, selectedThreadId, checkedThreadIds)
    }
    const updated = removeServerSearchResults(serverSearchResults, affectedMessageIds, affectedIdentities)
    for (let index = 0; index < serverSearchResults.length; index += 1) {
      const result = serverSearchResults[index]
      if (result.messageIds?.some((id: string) => affectedMessageIds.has(id)) || affectedIdentities.has(serverSearchResultIdentity(result))) {
        for (const messageID of result.messageIds || []) removedSearchSnapshots.set(messageID, { source: 'server', query: searchQuery, result, index })
      }
    }
    serverSearchRequestState.invalidate(invalidatedIdentities)
    if (invalidatedIdentities.size > 0) serverResultFetchGeneration += 1
    // A superseded request no longer owns this UI state. Its finally block is
    // intentionally ignored by the generation guard, so clear its spinner now.
    isServerSearching = false
    serverSearchSelectionLocked = true
    if (!updated.removed) return
    serverSearchResults = updated.results as any[]
    const counts = updateServerSearchCounts(serverSearchCount, serverSearchTotalCount, updated.removed)
    serverSearchCount = counts.count
    serverSearchTotalCount = counts.totalCount
  }

  function invalidateLocalSearchResults(messageIds: Iterable<string>, identities: Iterable<string> = []) {
    const affectedMessageIds = new Set(messageIds)
    const affectedIdentities = new Set(identities)
    const selection = selectedThreadId
      ? searchResults.find(result => result.threadId === selectedThreadId)
      : undefined
    if (selection && (selection.messageIds?.some((id: string) => affectedMessageIds.has(id)) || affectedIdentities.has(serverSearchResultIdentity(selection)))) {
      pendingServerActionSelection ??= captureAutoSelectNext(activeList, selectedThreadId, checkedThreadIds)
    }
    const updated = removeServerSearchResults(searchResults, affectedMessageIds, affectedIdentities)
    for (let index = 0; index < searchResults.length; index += 1) {
      const result = searchResults[index]
      if (result.messageIds?.some((id: string) => affectedMessageIds.has(id)) || affectedIdentities.has(serverSearchResultIdentity(result))) {
        for (const messageID of result.messageIds || []) removedSearchSnapshots.set(messageID, { source: 'local', query: searchQuery, result, index })
      }
    }
    if (!updated.removed) return
    searchResults = updated.results as any[]
    searchTotalCount = Math.max(searchResults.length, searchTotalCount - updated.removed)
  }

  function invalidateActiveSearchResults(messageIds: Iterable<string>, identities: Iterable<string> = []) {
    if (!isSearchMode) return
    if (searchSource === 'server') {
      invalidateServerSearchResults(messageIds, identities)
      return
    }
    invalidateLocalSearchResults(messageIds, identities)
  }

  function handleCheck(threadId: string, isChecked: boolean, index: number, event?: MouseEvent) {
    if (event?.shiftKey && lastClickedIndex !== null) {
      const start = Math.min(lastClickedIndex, index)
      const end = Math.max(lastClickedIndex, index)
      const newChecked = new Set(checkedThreadIds)
      for (let i = start; i <= end; i++) {
        newChecked.add(activeList[i].threadId)
      }
      checkedThreadIds = newChecked
      return
    }

    lastClickedIndex = index
    const newChecked = new Set(checkedThreadIds)
    if (isChecked) newChecked.add(threadId)
    if (!isChecked) newChecked.delete(threadId)
    checkedThreadIds = newChecked
  }

  /** Thread ids of the rendered rows containing the given message ids. */
  export function threadIdsForMessages(messageIds: string[]): string[] {
    return threadIdsForMessageIds(isVirtualFolderView ? conversations : activeList, messageIds)
  }

  export function handleActionComplete(autoSelectNext: boolean = false, affectedThreadIds?: readonly string[], affectedMessageIds?: readonly string[]) {
    if (person) personReload = true // the list behind it changed too
    // The list and the reader moved on when the action started; the answer only
    // needs a quiet comparison, which `settled` starts.
    if (autoSelectNext && removalInProgress(affectedThreadIds)) return
    if (messageAnimations.isAnyAnimating()) {
      // Allow the exit animation to visibly conclude before the backend reload
      // removes the elements from the DOM.
      const release = messageAnimations.holdActive()
      setTimeout(() => {
        // Keep removed rows hidden until the replacement data has arrived.
        void doHandleActionComplete(autoSelectNext, affectedThreadIds, affectedMessageIds).finally(release)
      }, MESSAGE_EXIT_ANIM_DURATION_MS)
      return
    }
    doHandleActionComplete(autoSelectNext, affectedThreadIds, affectedMessageIds)
  }

  async function doHandleActionComplete(autoSelectNext: boolean = false, affectedThreadIds?: readonly string[], affectedMessageIds?: readonly string[]) {
    // The viewer closes only when the action removed the conversation it is
    // showing; actions on other rows leave the open conversation alone.
    // Callers holding backend message ids (the context menu) get them mapped
    // to the rendered rows' thread ids here.
    const affected = affectedThreadIds ?? (affectedMessageIds ? threadIdsForMessageIds(activeList, affectedMessageIds) : undefined)
    // The open message (reading pane) and the active row (list keys) can
    // differ. The viewer closes only when the open one was removed; the active
    // row moves to the next row down when it was removed.
    const openAffected = autoSelectNext && openConversationAffected(openRowThreadId(), affected)
    const activeAffected = autoSelectNext && openConversationAffected(selectedThreadId, affected)
    // Capture before clearing the viewer: pendingReadOnLeave may immediately
    // change the origin to read while this action reloads the list.
    const selection = openAffected || activeAffected
      ? pendingServerActionSelection ?? captureAutoSelectNext(activeList, selectedThreadId, checkedThreadIds)
      : null
    pendingServerActionSelection = null
    releaseFrozenOrder()
    // The backend action has completed. Invalidate the current result before
    // the viewer is cleared, even if runtime event delivery is delayed.
    if (openAffected && isSearchMode && selection?.originThreadId) {
      const results = searchSource === 'server' ? serverSearchResults : searchResults
      const origin = results.find(result => result.threadId === selection.originThreadId)
      if (origin) invalidateActiveSearchResults([], [serverSearchResultIdentity(origin)])
    }
    onRowActionComplete?.(autoSelectNext, openAffected)
    const scrollTop = listContainerRef?.scrollTop ?? 0

    // If in search mode, refresh search results instead of conversations
    if (isSearchMode) {
      // Mutations update the active result cache directly. They never issue a
      // visible local or IMAP search; explicit Refresh owns reconciliation.
      finishAutoSelectAfterSearchAction(selection, openAffected, scrollTop, activeAffected)
      return
    }

    // Preserve loaded messages: reload all messages that were loaded
    // Use conversations.length to track actual loaded count (offset gets reset after first action)
    const totalLoaded = Math.max(conversations.length, PAGE_SIZE)
    offset = 0

    try {
      await loadConversations(totalLoaded, 'replace')
    } catch (err) {
      // The action succeeded but the reload failed. Without this catch the
      // rejection went unhandled and the viewer stayed on the empty state
      // with no feedback and no successor selection.
      console.error('Post-action list reload failed:', err)
      toasts.error($_('toast.failedToRefreshList'))
      return
    }
    // Restore scroll position
    if (listContainerRef) {
      requestAnimationFrame(() => {
        listContainerRef!.scrollTop = scrollTop
      })
    }

    // Auto-select next message when the action closed the open conversation.
    // After reload, the same index now points to what was the "next" message
    if (openAffected) {
      const isNarrow = getLayoutMode() === 'narrow'
      // The previous thread was removed. Keep the list anchor and viewer
      // in agreement when there is no eligible visible successor.
      focusConversation(undefined)
      if (isNarrow) {
        hideViewer()
      }
      const conv = selection && findAutoSelectNext(activeList, selection)
      if (conv) {
        const newIndex = activeList.findIndex(item => item.threadId === conv.threadId)
        if (newIndex >= 0) selectAutoSelectedConversation(conv as any, newIndex, isNarrow)
      }
    } else if (activeAffected) {
      activateAutoSelectedConversation(selection)
    }
  }

  // The last message the reading pane showed, kept after the reader closes so
  // E can return the active row to it (owner 2026-12-17).
  let lastReaderSelection: { accountId: string; folderId: string; threadId: string } | null = null
  $effect(() => {
    const reader = readerSelection
    if (reader) lastReaderSelection = { accountId: reader.accountId, folderId: reader.folderId, threadId: reader.threadId }
  })
  function lastOpenRow(): any | undefined {
    const last = lastReaderSelection
    if (!last) return undefined
    return activeList.find(row => (row._canonicalConversationId || row.threadId) === last.threadId &&
      (row.accountId || accountId) === last.accountId &&
      (row.folderId || folderId) === last.folderId)
  }
  // The active row was removed: it returns to the last message open in this
  // view (owner 2026-12-17); only when that is gone does the next row down
  // become active. Nothing opens.
  function activateAutoSelectedConversation(selection: ReturnType<typeof captureAutoSelectNext> | null) {
    const conv = lastOpenRow() ?? (selection && findAutoSelectNext(activeList, selection))
    focusConversation(conv ?? undefined)
    if (!conv) return
    const index = activeList.findIndex(item => item.threadId === conv.threadId)
    if (index >= 0) scrollToIndex(index)
  }

  function finishAutoSelectAfterSearchAction(
    selection: ReturnType<typeof captureAutoSelectNext> | null,
    autoSelectNext: boolean,
    scrollTop: number,
    activeAffected = false,
  ) {
    if (listContainerRef) {
      requestAnimationFrame(() => {
        listContainerRef!.scrollTop = scrollTop
      })
    }
    if (!autoSelectNext) {
      if (activeAffected) activateAutoSelectedConversation(selection)
      return
    }
    const isNarrow = getLayoutMode() === 'narrow'
    focusConversation(undefined)
    if (isNarrow) hideViewer()
    const conversation = selection && findAutoSelectNext(activeList, selection)
    if (!conversation) return
    const index = activeList.findIndex(item => item.threadId === conversation.threadId)
    if (index >= 0) selectAutoSelectedConversation(conversation as any, index, isNarrow)
  }

  function selectAutoSelectedConversation(conversation: any, index: number, isNarrow: boolean) {
    focusConversation(conversation)
    scrollToIndex(index)
    if (!isNarrow) selectConversation(conversation.threadId, index)
  }

  // Toggle sort order and persist to backend
  async function toggleSortOrder() {
    releaseFrozenOrder()
    const newOrder = getMessageListSortOrder() === 'newest' ? 'oldest' : 'newest'
    try {
      await SetMessageListSortOrder(newOrder)
      setMessageListSortOrder(newOrder)
      offset = 0
      loadConversations(undefined, 'replace')
    } catch (err) {
      console.error('Failed to save sort order:', err)
    }
  }

  // Set filter mode and reload
  // Apply a quick filter from the keyboard (Mod+Alt+1..4): pressing the active
  // filter's key again toggles it off, and the All key always clears.
  export function applyQuickFilter(mode: string) {
    setFilter(mode === '' || filterMode === mode ? '' : mode)
  }

  function setFilter(mode: string) {
    releaseFrozenOrder()
    filterMode = mode
    onFilterChange?.(mode)
    filterViaTriage = false
    loadGeneration++
    virtualCursor = ''; virtualQueryCursor = ''; virtualIssues = ''
    conversations = []
    totalCount = 0
    checkedThreadIds = new Set()
    offset = 0
    void CancelMailSearch(virtualSearchSession)
    if (isSearchMode) {
      // App-local queue membership cannot be expressed in IMAP SEARCH. Use the
      // local, filter-aware search path while a quick filter is active.
      if (mode && searchSource === 'server') searchSource = 'local'
      searchOffset = 0
      refreshActiveSearch()
      return
    }
    loadConversations(undefined, 'replace')
  }

  // Triage views go through the parent so they persist; other filters are local.
  function chooseView(mode: string) {
    if (onTriageSelect && (mode === '' || mode === 'unread' || mode === 'readLater')) {
      onTriageSelect(mode)
      return
    }
    setFilter(mode)
  }

  // ⌘D (#448): Kaikki → Lukemattomat → Vaatii minua → Kaikki.
  export function cycleTriageFilter() {
    const current = (filterMode || 'all') as TriageView
    const next = nextTriageView(current)
    chooseView(next === 'all' ? '' : next)
  }

  export function setQuickFilter(mode: '' | 'unread' | 'needsMe' | 'readLater' | 'replyLater') {
    setFilter(mode)
    filterViaTriage = mode !== ''
  }

  $effect(() => {
    const mode = triageFilter
    if (mode !== undefined) untrack(() => { if (filterMode !== mode || !filterViaTriage) setQuickFilter(mode) })
  })

  // Calculate total unread count

  // Exact per-view counts for the view bar (#448): Lukemattomat and Vaatii
  // minua show how much is waiting in this folder or scope. Kaikki has none.
  let viewCountsKey = ''
  let viewCountsTimer: ReturnType<typeof setTimeout> | undefined
  async function loadViewCounts() {
    if (!folderId || isVirtualFolderView || allMailSearch) { viewCounts = { unread: null, readLater: null }; return }
    const key = `${accountId}:${folderId}`
    viewCountsKey = key
    const count = (filter: string) => (isUnifiedView ? GetUnifiedFolderCount(folderId!, filter) : GetConversationCount(accountId!, folderId!, filter))
      .then(value => (typeof value === 'number' ? value : null))
      .catch(() => null)
    const [unread, readLater] = await Promise.all([count('unread'), count('readLater')])
    if (viewCountsKey === key) viewCounts = { unread, readLater }
  }
  $effect(() => {
    // Recount after the list changes (load, sync, read/Later changes), debounced.
    void conversations; void accountId; void folderId
    clearTimeout(viewCountsTimer)
    viewCountsTimer = setTimeout(() => void loadViewCounts(), 300)
    return () => clearTimeout(viewCountsTimer)
  })

  // Unread rows in a group; "+" while more rows can still load into it.
  function groupUnreadLabel(group: { conversations: message.Conversation[] }): string {
    const unread = group.conversations.filter(conversation => (conversation.unreadCount || 0) > 0).length
    if (unread === 0) return ''
    return conversations.length < totalCount ? `${unread}+` : String(unread)
  }

  // Reference to the list container for scrolling
  let listContainerRef = $state<HTMLDivElement | null>(null)


  let newAboveKeys = $state<Set<string>>(new Set())
  let newAboveView = ''
  const currentListView = () => `${accountId}:${folderId}:${filterMode}:${isSearchMode}`
  $effect(() => {
    const view = `${accountId}:${folderId}:${filterMode}:${isSearchMode}`
    if (view !== newAboveView) { newAboveKeys = new Set(); newAboveView = view }
  })

  function viewportAnchorKey(): string | null {
    if (!listContainerRef) return null
    const top = listContainerRef.getBoundingClientRect().top
    return [...listContainerRef.querySelectorAll<HTMLElement>('[data-mail-row-key]')].find(row => row.getBoundingClientRect().bottom > top)?.dataset.mailRowKey ?? null
  }

  async function replaceConversationRows(next: message.Conversation[], refresh: boolean, mode: LoadMode) {
    const container = listContainerRef
    const view = currentListView()
    const rows = container ? [...container.querySelectorAll<HTMLElement>('[data-mail-row-key]')] : []
    const viewportTop = container?.getBoundingClientRect().top ?? 0
    const anchor = refresh && lastLoadedFolderId === folderId && !isSearchMode && container
      ? captureScrollAnchor(rows.map(row => ({ key: row.dataset.mailRowKey!, top: row.getBoundingClientRect().top, bottom: row.getBoundingClientRect().bottom })), viewportTop, container.scrollTop)
      : null
    const previousKeys = conversations.map(row => mailRowKey(row, accountId))
    conversations = reconcilePassiveRows(next, mode)
    // A same-folder refresh can drop the selected conversation (snoozed or
    // moved from another client): clear the phantom so Space can't open a
    // bulk action on a row that no longer exists. Never auto-select a
    // replacement here — folder loads own the selection policy.
    if (refresh && lastLoadedFolderId === folderId && selectedThreadId && !selectionSurvivesRefresh(conversations, focusedRowIdentity, selectedThreadId, accountId || '', folderId || '')) {
      focusConversation(undefined)
    }
    if (!anchor || !container) return
    await tick()
    if (view !== currentListView() || container !== listContainerRef) return
    const currentRows = [...container.querySelectorAll<HTMLElement>('[data-mail-row-key]')]
    const row = currentRows.find(row => row.dataset.mailRowKey === anchor.key)
    if (!row) return // Deleted/moved anchor: do not jump to an unrelated message.
    const target = anchoredScrollTop(anchor, row.getBoundingClientRect().top, container.getBoundingClientRect().top, container.scrollTop)
    if (target === null) return
    container.scrollTop = target
    const nextKeys = next.map(row => mailRowKey(row, accountId))
    const validKeys = new Set(nextKeys)
    newAboveKeys = new Set([...newAboveKeys].filter(key => validKeys.has(key)))
    if (container.scrollTop > 1) {
      for (const key of newRowsBeforeAnchor(previousKeys, nextKeys, anchor.key)) newAboveKeys.add(key)
      newAboveKeys = new Set(newAboveKeys)
    }
  }

  function showNewestMail() {
    releaseFrozenOrder()
    offset = 0
    void loadConversations(Math.max(conversations.length, PAGE_SIZE), 'replace')
    // Navigation only: never change the selected/open message or mark anything read.
    listContainerRef?.scrollTo({ top: 0, behavior: 'instant' })
    newAboveKeys = new Set()
    listContainerRef?.focus({ preventScroll: true })
  }

  function loadNextPage() {
    const loaded = frozen?.latest.length ?? conversations.length
    if (loading || loaded >= totalCount) return
    // Fetch a complete header prefix again: retained rows are not backend
    // offsets, and arrivals/removals can shift even the last known window.
    // Virtual views keep their provider cursor, independent of display rows.
    offset = isVirtualFolderView ? Math.max(1, loaded) : 0
    void loadConversations(isVirtualFolderView ? undefined : loaded + PAGE_SIZE, 'append')
  }

  // The open message's chevron: the list pane's edge bulges toward the reading
  // pane at that row. It crosses the pane edge, so it is drawn fixed on top of
  // both panes and follows the row on scroll, resize and list changes.
  const OPEN_MARKER_DEPTH = 18
  let rootRef = $state<HTMLDivElement | null>(null)
  let openMarker = $state<{ left: number, base: number, top: number, height: number, fill: string, tip: string, highlight: boolean, rowFill: string, rowStroke: string, pinned: '' | 'top' | 'bottom', clipTop: number, clipBottom: number } | null>(null)

  function paneBackground(node: HTMLElement | null): string {
    for (let element = node; element; element = element.parentElement) {
      const color = getComputedStyle(element).backgroundColor
      if (color && color !== 'transparent' && !/rgba\([^)]*,\s*0\)$/.test(color)) return color
    }
    return 'var(--background)'
  }

  // The reading pane's colour, lifted a little toward the text colour: in the
  // dark theme the list and the reading pane share one background, so the pure
  // colour would not show (owner picked the sketch's lifted tip, 2026-12-14).
  const OPEN_MARKER_LIFT = 0.06
  function readingPaneColor(): string | null {
    const viewer = document.querySelector<HTMLElement>('.spark-viewer-scroll')
    if (!viewer) return null
    const base = paneBackground(viewer).match(/[\d.]+/g)?.map(Number)
    const text = getComputedStyle(viewer).color.match(/[\d.]+/g)?.map(Number)
    if (!base || base.length < 3 || !text || text.length < 3) return paneBackground(viewer)
    const mix = [0, 1, 2].map(i => Math.round(base[i] + (text[i] - base[i]) * OPEN_MARKER_LIFT))
    return `rgb(${mix.join(', ')})`
  }

  function updateOpenMarker() {
    const container = listContainerRef
    const row = container?.querySelector<HTMLElement>('[data-conversation-row][data-open="true"]')
    if (!container || !row || !rootRef) { openMarker = null; return }
    const rowRect = row.getBoundingClientRect()
    const box = container.getBoundingClientRect()
    const middle = (rowRect.top + rowRect.bottom) / 2
    if (rowRect.height === 0) { openMarker = null; return }
    // Scrolled out of view: the chevron stays at that edge, half height and
    // dimmed, with an arrow toward the message (owner 2026-12-14, sketch B).
    const pinned = middle < box.top ? 'top' : middle > box.bottom ? 'bottom' : ''
    const pane = (rootRef.closest('.spark-mail-list-pane') as HTMLElement | null) ?? rootRef
    const height = pinned ? rowRect.height / 2 : rowRect.height
    const edge = pane.getBoundingClientRect().right
    // The scrollbar lane runs along the edge; the chevron starts at its left
    // side and covers it at the open row (owner 2026-12-14), so the bulge does
    // not look fused to the scrollbar.
    const laneLeft = Math.min(edge, box.left + container.clientLeft + container.clientWidth)
    // Open and active: the row's highlight runs into the chevron as one shape
    // (owner 2026-12-14). The row's right end is square then (sidebar-polish
    // CSS); the point starts on its right border and takes its fill and outline.
    const highlight = !pinned && row.dataset.active === 'true'
    const rowStyle = getComputedStyle(row)
    // Open but not active: the row's right end fades into the reading pane's
    // colour (sidebar-polish CSS) and the point carries it on (owner 2026-12-14).
    const tip = readingPaneColor() ?? paneBackground(pane)
    container.style.setProperty('--open-marker-fade', `linear-gradient(to right, transparent calc(100% - 28px), ${tip})`)
    const left = pinned ? laneLeft : Math.min(laneLeft, rowRect.right - 1)
    const top = pinned === 'top' ? box.top : pinned === 'bottom' ? box.bottom - height : middle - height / 2
    openMarker = { left, base: edge - left, top, height, fill: paneBackground(pane), tip, highlight, rowFill: rowStyle.backgroundColor, rowStroke: rowStyle.borderTopColor, pinned,
      // A row partly under the list header: clip the chevron to the scroll
      // area so it never covers the header (owner 2026-12-15).
      clipTop: Math.max(0, box.top - top), clipBottom: Math.max(0, top + height - box.bottom) }
  }

  function scrollToOpenRow() {
    listContainerRef?.querySelector<HTMLElement>('[data-conversation-row][data-open="true"]')?.scrollIntoView({ block: 'nearest', behavior: 'smooth' })
  }

  $effect(() => {
    const container = listContainerRef
    if (!container) return
    let frame = 0
    const schedule = () => { cancelAnimationFrame(frame); frame = requestAnimationFrame(updateOpenMarker) }
    const mutations = new MutationObserver(schedule)
    mutations.observe(container, { subtree: true, childList: true, attributes: true, attributeFilter: ['data-open', 'data-active'] })
    // The row highlight fades in; read its colours once the fade ends.
    container.addEventListener('transitionend', schedule)
    const sizes = new ResizeObserver(schedule)
    sizes.observe(container)
    container.addEventListener('scroll', schedule, { passive: true })
    window.addEventListener('resize', schedule)
    schedule()
    return () => {
      cancelAnimationFrame(frame)
      mutations.disconnect()
      sizes.disconnect()
      container.removeEventListener('scroll', schedule)
      container.removeEventListener('transitionend', schedule)
      window.removeEventListener('resize', schedule)
    }
  })

  function handleListScroll(event: Event) {
    const container = event.currentTarget as HTMLDivElement
    if (container.scrollTop <= 1) newAboveKeys = new Set()
    else if (newAboveKeys.size) {
      const top = container.getBoundingClientRect().top
      const above = new Set([...container.querySelectorAll<HTMLElement>('[data-mail-row-key]')].filter(row => row.getBoundingClientRect().bottom <= top).map(row => row.dataset.mailRowKey!))
      newAboveKeys = new Set([...newAboveKeys].filter(key => above.has(key)))
    }
    // Start loading shortly before the user reaches the end so scrolling is
    // continuous rather than stopping at a manual "Load more" control.
    if (container.scrollHeight - container.scrollTop - container.clientHeight < 180) {
      loadNextPage()
    }
  }

  // Reference to the "Load more" button for keyboard navigation
  let loadMoreButtonRef = $state<HTMLButtonElement | null>(null)

  // Get current selected index
  function activeIndexOf(row: message.Conversation): number {
    return activeList.findIndex(item => rowKey(item as message.Conversation) === rowKey(row))
  }

  function getSelectedIndex(): number {
    if (!selectedThreadId) return -1
    const row = findFocusedRow(activeList, focusedRowIdentity, selectedThreadId, accountId || '', folderId || '')
    return row ? activeList.indexOf(row) : -1
  }

  // Select previous message (exposed for keyboard navigation)
  // Just moves focus, doesn't clear checkboxes or open in viewer
  export function selectPrevious() {
    if (filesShown) { void personFiles?.move(-1); return }
    if (activeList.length === 0) return

    const currentIndex = getSelectedIndex()
    const newIndex = currentIndex <= 0 ? 0 : currentIndex - 1

    const conv = activeList[newIndex]
    if (conv) {
      focusConversation(conv)
      scrollToIndex(newIndex)
      // Blur any focused element so Enter key triggers openSelected() instead of the button
      ;(document.activeElement as HTMLElement)?.blur?.()
    }
  }

  // Select next message (exposed for keyboard navigation)
  // Just moves focus, doesn't clear checkboxes or open in viewer
  export function selectNext() {
    if (filesShown) { void personFiles?.move(1); return }
    if (activeList.length === 0) return

    const currentIndex = getSelectedIndex()

    // If at last message and more are available, focus the "Load more" button
    if (currentIndex >= activeList.length - 1 && activeList.length < activeCount) {
      loadMoreButtonRef?.focus()
      return
    }

    const newIndex = currentIndex >= activeList.length - 1 ? activeList.length - 1 : currentIndex + 1

    const conv = activeList[newIndex]
    if (conv) {
      focusConversation(conv)
      scrollToIndex(newIndex)
      // Blur any focused element so Enter key triggers openSelected() instead of the button
      ;(document.activeElement as HTMLElement)?.blur?.()
    }
  }

  // Select + scroll to the first message (g)
  export function selectFirst() {
    if (filesShown) { void personFiles?.move(-Infinity); return }
    if (activeList.length === 0) return
    focusConversation(activeList[0])
    scrollToIndex(0)
    // Blur any focused element so Enter key triggers openSelected() instead of the button
    ;(document.activeElement as HTMLElement)?.blur?.()
  }

  // Select + scroll to the last LOADED message (G) — does not paginate,
  // consistent with j/k stopping at the loaded window
  export function selectLast() {
    if (filesShown) { void personFiles?.move(Infinity); return }
    if (activeList.length === 0) return
    const last = activeList.length - 1
    focusConversation(activeList[last])
    scrollToIndex(last)
    // Blur any focused element so Enter key triggers openSelected() instead of the button
    ;(document.activeElement as HTMLElement)?.blur?.()
  }

  // Open the currently selected conversation (exposed for keyboard navigation)
  export function openSelected() {
    if (filesShown) { personFiles?.openActive(); return }
    if (!selectedThreadId) return

    const index = getSelectedIndex()
    if (index >= 0) {
      openConversation(activeList[index] as any)
    }
  }

  // Select a specific thread by ID (exposed for notification clicks)
  export function selectThread(threadId: string) {
    const matches = activeList.filter(c => c.threadId === threadId)
    // A thread-only notification cannot disambiguate a unified account.
    focusConversation(matches.length === 1 ? matches[0] : undefined)
    const index = getSelectedIndex()
    if (index >= 0) {
      scrollToIndex(index)
    }
  }

  // Toggle search focus (exposed for keyboard navigation via Ctrl+S)
  // Three-state: closed → open, open but unfocused → focus, open and focused → close
  export function toggleSearchFocus() {
    switch (true) {
      case !showSearch:
        showSearch = true
        setTimeout(() => searchInputRef?.focus(), 50)
        break
      case document.activeElement !== searchInputRef:
        searchInputRef?.focus()
        break
      default:
        clearSearch()
    }
  }

  // latestDate is an ISO-8601 string from Go's time.Time JSON, which drops
  // the fraction when it is zero, so "...:05Z" and "...:05.123Z" both occur
  // and do NOT sort chronologically as plain strings ('.' < 'Z'). Parse each
  // row's date once (decorate-sort-undecorate) instead of per comparison -
  // O(n) parses instead of O(n log n) on every search reload / sort toggle.
  // Date.parse returns NaN on a malformed date; NaN breaks a numeric
  // comparator, so unparseable rows are pinned last in both directions.
  function sortSearchRows(rows: any[]) {
    const direction = searchSort === 'oldest' ? 1 : -1
    return rows
      .map((row) => ({ row, ts: Date.parse(row.latestDate) }))
      .sort((a, b) => {
        const aBad = Number.isNaN(a.ts)
        const bBad = Number.isNaN(b.ts)
        if (aBad || bBad) return aBad === bBad ? 0 : aBad ? 1 : -1
        return direction * (a.ts - b.ts)
      })
      .map(({ row }) => row)
  }

  export function startAllMailSearch(query: string, withPerson: Person | null = null) {
    person = withPerson
    personTab = 'threads'
    personFileMessage = ''
    if (!withPerson) beforePerson = null
    releaseFrozenOrder()
    loadGeneration++
    loading = false
    allMailSearch = true
    searchAccountScope = ''
    serverSearchRequestState.cancel(); isServerSearching = false
    showSearch = true
    searchSource = 'local' // SearchMail owns provider selection, not the legacy folder IMAP path.
    searchQuery = query
    filterMode = ''
    checkedThreadIds = new Set()
    selectedThreadId = null
    searchResults = []; searchTotalCount = 0; virtualQueryCursor = ''
    handleSearchInput()
    if (searchDebounceTimer) clearTimeout(searchDebounceTimer)
    void performSearch()
    if (!withPerson) setTimeout(() => searchInputRef?.focus(), 0)
  }

  const sentToLabel = (name: string) => $_('person.sentTo', { values: { name } })

  /** Shows the mail between the user and one person in place of the list. */
  export function openPerson(next: Person) {
    if (!beforePerson) beforePerson = { row: focusedRowIdentity, thread: selectedThreadId, scrollTop: listContainerRef?.scrollTop ?? 0 }
    const back = beforePerson
    const wasLoading = loading
    if (showSearch) clearSearch()
    beforePerson = back
    personReload = personReload || wasLoading
    searchSort = 'newest'
    startAllMailSearch(next.email, next)
    if (listContainerRef) listContainerRef.scrollTop = 0
  }

  // The folder was still loading, or changed, while the person covered it.
  let personReload = false

  /** Goes back to the list as it was. False when no person was open. */
  export function closePerson(): boolean {
    if (!person) return false
    const back = beforePerson
    beforePerson = null
    clearSearch()
    const row = conversations.find(item => focusedRowKey(item, accountId || '', folderId || '') === back?.row)
    focusConversation(row)
    void tick().then(() => { if (listContainerRef && back) listContainerRef.scrollTop = back.scrollTop })
    if (personReload || pendingReload) { personReload = false; pendingReload = false; scheduleReload() }
    return true
  }

  function openPersonFile(item: message.PersonAttachment) {
    personFileMessage = item.messageId
    onOpenMessage?.(item)
  }

  function setPersonTab(tab: 'threads' | 'files') {
    personTab = tab
    clearChecked()
    // Commands act on the active row, so a hidden row must not stay active.
    focusConversation(tab === 'files' ? undefined : searchResults.find(row => isOpenRow(row)) || searchResults[0])
    if (listContainerRef) listContainerRef.scrollTop = 0
  }

  export function getSearchQuery(): string {
    return searchQuery
  }

  export function setSearchQuery(query: string) {
    searchQuery = query
    if (query.trim()) showSearch = true
    handleSearchInput()
  }

  // Get the currently selected thread ID (exposed for parent access)
  export function getSelectedThreadId(): string | null {
    const conversation = findFocusedRow(activeList, focusedRowIdentity, selectedThreadId, accountId || '', folderId || '') as any
    return conversation?._canonicalConversationId || (conversation?._queueCanonical === false ? null : conversation?.threadId || null)
  }

  // Get message IDs for the keyboard-focused thread (for delete without checking)
  export function getSelectedMessageIds(): string[] {
    if (!selectedThreadId) return []
    const conv = findFocusedRow(activeList, focusedRowIdentity, selectedThreadId, accountId || '', folderId || '') as any
    if (!conv) return []
    return conv.messageIds || conv.messages?.map((m: any) => m.id) || []
  }

  // Which of these messages are unread, from the rows already loaded (works without a
  // local store). Returns undefined when a row is mixed read/unread, since the row only
  // carries a count: the caller then asks the backend per message.
  export function getUnreadSnapshot(ids: string[]): string[] | undefined {
    const wanted = new Set(ids)
    const unread: string[] = []
    const covered = new Set<string>()
    for (const conv of activeList as any[]) {
      const msgIds: string[] = conv.messageIds || conv.messages?.map((m: any) => m.id) || []
      if (msgIds.length === 0 || !msgIds.every(id => wanted.has(id))) continue
      const count = conv.unreadCount || 0
      if (count === 0) {
        msgIds.forEach(id => covered.add(id))
      } else if (count >= msgIds.length) {
        msgIds.forEach(id => { covered.add(id); unread.push(id) })
      } else {
        return undefined
      }
    }
    return ids.every(id => covered.has(id)) ? unread : undefined
  }

  export function getSelectedMessageRefs(): { accountId: string; messageId: string }[] {
    if (!selectedThreadId) return []
    const conversation = findFocusedRow(activeList, focusedRowIdentity, selectedThreadId, accountId || '', folderId || '') as any
    return conversation ? refsForConversation(conversation) : []
  }

  export function getCheckedMessageRefs(): { accountId: string; messageId: string }[] {
    return selectedMessageRefs
  }

  // Get account and folder info for the keyboard-focused thread (for unified inbox)
  export function getSelectedConversationInfo(): { accountId: string; folderId: string } | null {
    if (!selectedThreadId) return null
    const conv = findFocusedRow(activeList, focusedRowIdentity, selectedThreadId, accountId || '', folderId || '') as any
    if (!conv) return null

    const realAccountId = (isUnifiedView || isSearchMode) && conv.accountId ? conv.accountId : accountId
    const realFolderId = (isUnifiedView || isSearchMode) && conv.folderId ? conv.folderId : folderId

    if (!realAccountId || !realFolderId) return null
    return { accountId: realAccountId, folderId: realFolderId }
  }

  // Check if the keyboard-focused thread is starred
  export function isSelectedStarred(): boolean {
    if (!selectedThreadId) return false
    const conv = findFocusedRow(activeList, focusedRowIdentity, selectedThreadId, accountId || '', folderId || '') as any
    return conv?.isStarred ?? false
  }

  // True when the keyboard-focused conversation has unread messages
  export function isSelectedUnread(): boolean {
    if (!selectedThreadId) return false
    const conv = findFocusedRow(activeList, focusedRowIdentity, selectedThreadId, accountId || '', folderId || '')
    return (conv?.unreadCount ?? 0) > 0
  }

  // Toggle checkbox for focused message (Space key)
  export function toggleCheck() {
    if (!selectedThreadId) return
    const newChecked = new Set(checkedThreadIds)
    toggleSetEntry(newChecked, selectedThreadId)
    checkedThreadIds = newChecked
    lastClickedIndex = getSelectedIndex()
  }

  // Select previous message AND check both current and previous (Shift+Up/k)
  export function selectPreviousWithCheck() {
    if (activeList.length === 0) return

    const currentIndex = getSelectedIndex()
    if (currentIndex <= 0) return  // Already at top or no selection

    const newIndex = currentIndex - 1
    const conv = activeList[newIndex]
    if (!conv) return

    // Check both current and new message
    const newChecked = new Set(checkedThreadIds)
    newChecked.add(activeList[currentIndex].threadId)
    newChecked.add(conv.threadId)
    checkedThreadIds = newChecked

    // Move focus (but don't open in viewer)
    focusConversation(conv)
    scrollToIndex(newIndex)
    // Blur any focused element so Enter key triggers openSelected() instead of the button
    ;(document.activeElement as HTMLElement)?.blur?.()
  }

  // Select next message AND check both current and next (Shift+Down/j)
  export function selectNextWithCheck() {
    if (activeList.length === 0) return

    const currentIndex = getSelectedIndex()
    if (currentIndex < 0 || currentIndex >= activeList.length - 1) return  // No selection or already at bottom

    const newIndex = currentIndex + 1
    const conv = activeList[newIndex]
    if (!conv) return

    // Check both current and new message
    const newChecked = new Set(checkedThreadIds)
    newChecked.add(activeList[currentIndex].threadId)
    newChecked.add(conv.threadId)
    checkedThreadIds = newChecked

    // Move focus (but don't open in viewer)
    focusConversation(conv)
    scrollToIndex(newIndex)
    // Blur any focused element so Enter key triggers openSelected() instead of the button
    ;(document.activeElement as HTMLElement)?.blur?.()
  }

  const selectionFooterThread = $derived(activeList.filter(row => checkedThreadIds.has(row.threadId)).at(-1)?.threadId)

  // Get all checked message IDs for bulk operations
  export function getCheckedMessageIds(): string[] {
    return selectedMessageIds
  }

  // Check if any messages are checked
  export function hasCheckedMessages(): boolean {
    return checkedThreadIds.size > 0
  }

  // Get aggregated star state (true if any unstarred)
  export function getCheckedHasUnstarred(): boolean {
    return selectedHasUnstarred
  }

  // Get aggregated read state (true if any unread)
  export function getCheckedHasUnread(): boolean {
    return selectedHasUnread
  }

  // Clear all checkboxes
  export function clearChecked() {
    checkedThreadIds = new Set()
    lastClickedIndex = null
  }

  export function selectAll() {
    // Ctrl/Cmd+A toggles the complete selection so it can also dismiss it.
    if (checkedThreadIds.size > 0) {
      clearSelection()
      return
    }
    checkedThreadIds = new Set(activeList.map(c => c.threadId))
  }

  // Open context menu for the currently selected conversation row
  export function openContextMenu() {
    if (!selectedThreadId || !listContainerRef) return
    const index = getSelectedIndex()
    if (index < 0) return
    const rows = listContainerRef.querySelectorAll('[data-conversation-row]')
    const row = rows[index] as HTMLElement | undefined
    if (!row) return
    const rect = row.getBoundingClientRect()
    row.dispatchEvent(new MouseEvent('contextmenu', {
      bubbles: true,
      clientX: rect.right,
      clientY: rect.top + rect.height / 2,
    }))
  }

  // Row component refs keyed by threadId — lets keyboard shortcuts reach the
  // focused row's context-menu folder picker (Alt+M / Alt+C)
  let rowRefs: Record<string, ConversationRow | null> = {}

  function getFocusedRowRef(): ConversationRow | null {
    if (!selectedThreadId) return null
    return rowRefs[selectedThreadId] ?? null
  }

  function getMoveTargetRowRef(): ConversationRow | null {
    if (selectedThreadId && checkedThreadIds.has(selectedThreadId) && rowRefs[selectedThreadId]) {
      return rowRefs[selectedThreadId]
    }
    const firstCheckedThread = checkedThreadIds.values().next().value
    if (firstCheckedThread) return rowRefs[firstCheckedThread] ?? null
    return getFocusedRowRef()
  }

  export function isFolderPickerOpen(): boolean {
    return getFocusedRowRef()?.isFolderPickerOpen() ?? false
  }

  /** Opens the Snooze dialog for the checked conversations, else the focused one. Returns false when nothing is targetable. */
  export function snoozeSelection(): boolean {
    // Checked rows own the action. A mixed selection with an unresolved server
    // result does nothing rather than snoozing a partial subset, and never
    // falls through to the reader's conversation.
    if (checkedThreadIds.size > 0) {
      if (selectedQueueReady) snoozeDialog.show(selectedQueueRefs)
      return true
    }
    const activeRows: any[] = isSearchMode ? (serverSearchMode ? serverSearchResults : searchResults) : conversations
    const focused = findFocusedRow(activeRows, focusedRowIdentity, selectedThreadId, accountId || '', folderId || '')
    if (!focused) return true
    // Same guard as queue actions: an unresolved row has no canonical conversation yet.
    if (focused._queueCanonical === false) return true
    const owningAccountId = focused.accountId || accountId || ''
    snoozeDialog.show([{ accountId: owningAccountId, conversationId: focused._canonicalConversationId || focused.threadId }])
    return true
  }

  export function toggleMoveToDialog() {
    getMoveTargetRowRef()?.toggleFolderPicker('move')
  }

  export function openCreateFilter() { getMoveTargetRowRef()?.openCreateFilter() }

  export function toggleCopyToDialog() {
    getMoveTargetRowRef()?.toggleFolderPicker('copy')
  }

  // Permanent delete confirmation state
  let showDeleteConfirm = $state(false)
  let pendingDeleteIds = $state<string[]>([])

  // Empty trash confirmation state
  let showEmptyTrashConfirm = $state(false)

  async function handleMoveToInbox() {
    const messageIds = [...selectedMessageIds]
    try {
      await runMessageMutation(messageIds, async () => {
        moveMutationInFlight = true
        try {
          const result = await MoveToInboxWithUndo(messageIds)
          if (result.coalesced) return
          const operationID = result.operationId
          publishUndoOperationCreated(operationID, messageIds, 'move-to-inbox')
          let toastId = ''
          toastId = toasts.success($_('toast.movedTo', { values: { folder: $_('sidebar.inbox') } }), operationID ? [{ label: $_('common.undo'), onClick: () => handleUndo(toastId, operationID) }] : [])
          const affected = threadIdsForMessageIds(activeList, messageIds)
          clearChecked()
          handleActionComplete(true, affected)
        } finally {
          moveMutationInFlight = false
          messageAnimations.settleRemoval(messageIds)
        }
      })
    } catch (err) {
      console.error('Move to inbox failed:', err)
      toasts.error(`${$_('toast.failedToMove')}: ${String(err)}`)
    }
  }

  function takeSearchSnapshots(messageIds: Iterable<string>): SearchMutationSnapshot[] {
    const snapshots: SearchMutationSnapshot[] = []
    for (const messageID of messageIds) {
      const snapshot = removedSearchSnapshots.get(messageID)
      removedSearchSnapshots.delete(messageID)
      if (snapshot) snapshots.push(snapshot)
    }
    return snapshots
  }

  function associateSearchSnapshot(operationID: string, messageIds: string[]) {
    if (!operationID) return
    const snapshots = takeSearchSnapshots(messageIds)
    if (snapshots.length > 0) undoSearchSnapshots.set(operationID, snapshots)
  }

  function handleUndoOperationCreated(event: CustomEvent<UndoOperationCreatedDetail>) {
    finishRemovalAnimation(event.detail.messageIds)
    for (const removal of removalsOf(event.detail.messageIds)) removal.operation = event.detail.operationId
    associateSearchSnapshot(event.detail.operationId, event.detail.messageIds)
  }

  function handleUndoOperationCompleted(event: CustomEvent<string>) {
    releaseFrozenOrder()
    undoRemovals(event.detail)
    restoreSearchSnapshot(event.detail)
    // The undone rows come back to their places, not as new mail to fetch.
    if (!isSearchMode) { offset = 0; void loadConversations(Math.max(conversations.length, PAGE_SIZE), 'replace') }
  }

  function undoRemovals(operationID: string) {
    for (const removal of removals.filter(item => item.operation === operationID)) cancelRemoval(removal)
  }

  function restoreSearchSnapshot(operationID: string) {
    const snapshots = undoSearchSnapshots.get(operationID) || []
    undoSearchSnapshots.delete(operationID)
    restoreSearchSnapshots(snapshots)
  }

  function restoreSearchSnapshots(snapshots: SearchMutationSnapshot[]) {
    const eligible = snapshots.filter(snapshot => snapshot.source === searchSource && snapshot.query === searchQuery)
    if (eligible.length === 0) return
    if (searchSource === 'server') {
      const restored = restoreSearchResults(serverSearchResults, eligible)
      serverSearchRequestState.restore(eligible.map(snapshot => serverSearchResultIdentity(snapshot.result)))
      serverSearchResults = restored.results
      serverSearchCount += restored.restored
      serverSearchTotalCount += restored.restored
    } else {
      const restored = restoreSearchResults(searchResults, eligible)
      searchResults = restored.results
      searchTotalCount += restored.restored
    }
  }

  async function handleUndo(toastId: string, operationID: string) {
    releaseFrozenOrder()
    if (undoInFlight.has(operationID)) return
    undoInFlight.add(operationID)
    if (toastId) toasts.replace(toastId, { actions: [], duration: 20_000 })
    try {
      const description = await UndoOperation(operationID)
      publishUndoOperationCompleted(operationID)
      const message = $_('toast.undone', { values: { description } })
      toasts.replace(toastId, { message, type: 'success', actions: [], duration: 4000 })
    } catch (err) {
      console.error('Undo failed:', err)
      toasts.replace(toastId, { message: $_('toast.undoFailed'), type: 'error', actions: [], duration: 6000 })
    } finally {
      undoInFlight.delete(operationID)
    }
  }

  async function handleConfirmPermanentDelete() {
    const messageIds = [...pendingDeleteIds]
    try {
      const execution = await runMessageMutation(messageIds, async () => {
        await DeletePermanently(messageIds)
        toasts.success($_('toast.permanentlyDeleted'))
        handleActionComplete(true, threadIdsForMessageIds(activeList, messageIds))
        clearChecked()
      })
      if (!execution.started) return
    } catch (err) {
      console.error('Permanent delete failed:', err)
      toasts.error($_('toast.failedToDelete'))
    }
    showDeleteConfirm = false
    pendingDeleteIds = []
  }

  async function handleEmptyTrash() {
    try {
      if (isUnifiedView) {
        await EmptyUnifiedTrash()
      } else {
        if (!accountId || !folderId) return
        await EmptyTrash(accountId, folderId)
      }
      toasts.success($_('toast.trashEmptied'))
      handleActionComplete(true, activeList.map(row => row.threadId))
      clearChecked()
    } catch (err) {
      console.error('Empty trash failed:', err)
      toasts.error($_('toast.failedToEmptyTrash'))
    }
    showEmptyTrashConfirm = false
  }

  // Shared delete handler — same flow as context menu "Delete" action
  // Set permanent=true to force permanent delete (e.g. Shift+Delete)
  export function requestDelete(messageIds: string[], permanent: boolean = false) {
    if (permanent || (!allMailSearch && folderType === 'trash')) {
      pendingDeleteIds = messageIds
      showDeleteConfirm = true
      return
    }
    messageAnimations.startRemoval(messageIds, 'trash')
    void runMessageMutation(messageIds, async () => {
      moveMutationInFlight = true
      try {
        const result = await TrashWithUndo(messageIds)
        if (result.coalesced) return
        const toastMsg = result.movedToTrash ? $_('toast.movedToTrash') : $_('toast.deletedFromFolder')
        const operationID = result.operationId
        publishUndoOperationCreated(operationID, messageIds, 'trash')
        let toastId = ''
        const actions = operationID ? [{ label: $_('common.undo'), onClick: () => handleUndo(toastId, operationID) }] : []
        toastId = toasts.success(toastMsg, actions)
        handleActionComplete(true, threadIdsForMessageIds(activeList, messageIds))
        clearChecked()
      } finally {
        moveMutationInFlight = false
        messageAnimations.settleRemoval(messageIds)
      }
    }).catch((err) => {
      messageAnimations.finishRemoval(messageIds)
      console.error('Delete failed:', err)
      toasts.error($_('toast.failedToDelete'))
    })
  }

  function runSelectedAction(actionId: string) {
    if (actionId === 'mail.readLater' || actionId === 'mail.replyLater') {
      void toggleSelectedLaterQueue(actionId === 'mail.readLater' ? 'readLater' : 'replyLater')
      return
    }
    if (actionId === 'mail.snooze') {
      snoozeSelection()
      return
    }
    if (actionId === 'mail.moveToInbox') {
      void handleMoveToInbox()
      return
    }
    if (actionId === 'mail.spam') {
      void onBulkAction?.(actionId)
      return
    }
    void onBulkAction?.(actionId, { permanent: (!allMailSearch && folderType === 'trash') })
  }

  async function toggleSelectedLaterQueue(kind: 'readLater' | 'replyLater') {
    if (!selectedQueueReady || laterQueueMutationInFlight || selectedQueueRefs.length === 0) return
    laterQueueMutationInFlight = true
    try {
      const queue = readLaterQueue
      await queue.load()
      const inQueue = !selectedQueueRefs.every(ref => queue.has(ref.accountId, ref.conversationId))
      let changed = 0
      let failed = 0
      for (const ref of selectedQueueRefs) {
        try {
          const result = await readLaterQueue.setWithUndo(ref.accountId, ref.conversationId, inQueue)
          if (!result?.changed) continue
          changed += 1
          const operationId = result.operationId
          toasts.success($_(inQueue ? `${kind}.added` : `${kind}.removed`), operationId ? [{
            label: $_('common.undo'),
            onClick: () => { void undoLaterChange(result).then(() => handleActionComplete(false)).catch(() => toasts.error($_('toast.undoFailed'))) },
          }] : undefined)
        } catch (err) {
          failed += 1
          console.error(`Failed to update ${kind} queue for selected conversation:`, err)
        }
      }
      if (changed > 0) handleActionComplete(false)
      if (changed === 0 || failed > 0) toasts.error($_(`${kind}.failed`))
    } catch (err) {
      console.error(`Failed to load ${kind} queue:`, err)
      toasts.error($_(`${kind}.failed`))
    } finally {
      laterQueueMutationInFlight = false
    }
  }

  const selectionActions = $derived.by(() => {
    const actions = [
      {
        id: selectedHasUnread ? 'mail.markRead' : 'mail.markUnread',
        label: $_(selectedHasUnread ? 'shortcuts.action.markRead' : 'shortcuts.action.markUnread'),
        icon: selectedHasUnread ? 'lucide:mail-open' : 'lucide:mail',
        shortcut: selectedHasUnread ? 'mail.markRead' : 'mail.markUnread',
      },
      {
        id: 'mail.readLater',
        label: $_(selectedAllReadLater ? 'readLater.remove' : 'shortcuts.action.readLater'),
        icon: 'lucide:bookmark',
        shortcut: 'mail.readLater',
        disabled: !selectedQueueReady,
      },
      {
        id: 'mail.snooze',
        label: $_('snooze.title'),
        icon: 'lucide:clock',
        shortcut: 'mail.snooze',
        disabled: selectedQueueRefs.length === 0 || folderType === 'snoozed' || !selectedQueueReady,
      },
      {
        id: 'mail.star',
        label: $_(selectedHasUnstarred ? 'viewer.star' : 'viewer.removeStar'),
        icon: selectedHasUnstarred ? 'lucide:star' : 'lucide:star-off',
        shortcut: 'mail.star',
      },
      { id: 'mail.moveTo', label: $_('shortcuts.action.moveTo'), icon: 'lucide:folder-input', shortcut: 'mail.moveTo' },
    ]
    if (folderType !== 'trash') {
      actions.push({ id: 'mail.archiveAndMarkRead', label: $_('shortcuts.action.archiveAndMarkRead'), icon: 'lucide:package-check', shortcut: 'mail.archiveAndMarkRead' })
      actions.push({
        id: 'mail.spam',
        label: $_(!allMailSearch && folderType === 'spam' ? 'contextMenu.markAsNotSpam' : 'shortcuts.action.spam'),
        icon: !allMailSearch && folderType === 'spam' ? 'lucide:shield-check' : 'lucide:octagon-alert',
        shortcut: 'mail.spam',
      })
    }
    actions.push({
      id: 'mail.trash',
      label: $_((!allMailSearch && folderType === 'trash') ? 'shortcuts.action.deletePermanently' : 'viewer.delete'),
      icon: (!allMailSearch && folderType === 'trash') ? 'lucide:trash' : 'lucide:trash-2',
      shortcut: (!allMailSearch && folderType === 'trash') ? 'mail.deletePermanently' : 'mail.trash',
    })
    return actions
  })

  // Scroll to a specific index in the list
  function scrollToIndex(index: number) {
    if (!listContainerRef) return

    const rows = listContainerRef.querySelectorAll('[data-conversation-row]')
    const row = rows[index] as HTMLElement | undefined
    if (row) {
      row.scrollIntoView({ block: 'nearest', behavior: 'smooth' })
    }
  }
</script>

<div bind:this={rootRef} data-native-context={JSON.stringify([accountId,folderId,selectedThreadId,[...checkedThreadIds]])} class="spark-message-list relative flex flex-col h-full {isFlashing ? 'pane-focus-flash' : ''}">
  {#if person}
    <section class="shrink-0 space-y-2 border-b border-border p-3" aria-label={$_('person.mailWith', { values: { name: person.name || person.email } })}>
      <div class="flex min-w-0 items-center gap-3">
        <Avatar email={person.email} name={person.name} size={32} />
        <div class="min-w-0 flex-1">
          <h2 class="truncate text-sm font-semibold">{person.name || person.email}</h2>
          <p class="truncate text-xs text-muted-foreground"><span title={person.email}>{person.email}</span> · <span role="status">{isSearching && !searchResults.length ? $_('searchUI.searching') : $_('person.threadCount', { values: { count: searchTotalCount } })}</span></p>
        </div>
        <button type="button" class="shrink-0 rounded-md p-2 text-muted-foreground hover:bg-muted focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring" aria-label={$_('person.close')} title={$_('person.close')} onclick={closePerson}><Icon icon="lucide:x" class="h-4 w-4" /></button>
      </div>
      <div class="flex gap-1 rounded-lg bg-muted/40 p-1" role="group" aria-label={$_('person.show')}>
        {#each [['threads', 'person.threads'], ['files', 'person.files']] as const as [tab, label] (tab)}
          <button type="button" aria-pressed={personTab === tab} class="flex-1 rounded-md px-2 py-1 text-sm focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring {personTab === tab ? 'bg-background font-medium text-foreground shadow-sm' : 'text-muted-foreground hover:text-foreground'}" onclick={() => setPersonTab(tab)}>{$_(label)}</button>
        {/each}
      </div>
    </section>
  {:else if showSearch}
    <!-- One search (#448): the scope is the first thing in the field, an active
         filter the second; the local index answers first and the server is one
         link away. -->
    <section class="shrink-0 space-y-2 border-b border-border p-3" aria-label={$_('searchUI.workspace')}>
      <div class="flex min-w-0 items-center gap-1.5 rounded-lg border-2 border-ring/60 bg-muted/30 px-2 py-1 focus-within:border-ring">
        <Icon icon="lucide:search" width="18" class="shrink-0 text-muted-foreground" />
        <DropdownMenu.Root>
          <DropdownMenu.Trigger class="inline-flex max-w-[45%] shrink-0 items-center gap-1 rounded-md bg-primary/15 px-2 py-1 text-xs font-semibold text-primary focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring" aria-label={`${$_('searchUI.scope')}: ${allMailSearch ? (searchAccountScope ? (accountStore.accounts.find(item => item.account.id === searchAccountScope)?.account.name || $_('searchUI.selectedScope')) : $_('searchUI.allMail')) : folderName}`}>
            <span class="truncate">{allMailSearch ? (searchAccountScope ? (accountStore.accounts.find(item => item.account.id === searchAccountScope)?.account.name || $_('searchUI.selectedScope')) : $_('searchUI.allMail')) : folderName}</span>
            <Icon icon="lucide:chevron-down" class="h-3.5 w-3.5 shrink-0" />
          </DropdownMenu.Trigger>
          <DropdownMenu.Portal>
            <DropdownMenu.Content side="bottom" align="start" sideOffset={4} class="z-50 min-w-[200px] rounded-md border bg-popover p-1 text-popover-foreground shadow-md">
              {#if !allMailSearch}
                <DropdownMenu.Item class="relative flex cursor-default select-none items-center rounded-sm px-2 py-1.5 text-sm outline-none focus:bg-accent focus:text-accent-foreground">
                  <Icon icon="lucide:check" class="mr-2 h-4 w-4" />{folderName}
                </DropdownMenu.Item>
                <DropdownMenu.Item onSelect={() => onWidenSearch?.(searchQuery)} class="relative flex cursor-default select-none items-center rounded-sm px-2 py-1.5 text-sm outline-none focus:bg-accent focus:text-accent-foreground">
                  <Icon icon="lucide:check" class="mr-2 h-4 w-4 invisible" />{$_('searchUI.allMail')}
                </DropdownMenu.Item>
              {:else}
                <DropdownMenu.Item onSelect={() => { searchAccountScope = ''; handleSearchInput() }} class="relative flex cursor-default select-none items-center rounded-sm px-2 py-1.5 text-sm outline-none focus:bg-accent focus:text-accent-foreground">
                  <Icon icon="lucide:check" class="mr-2 h-4 w-4 {searchAccountScope ? 'invisible' : ''}" />{$_('searchUI.allMail')}
                </DropdownMenu.Item>
                {#each accountStore.accounts as item (item.account.id)}
                  <DropdownMenu.Item onSelect={() => { searchAccountScope = item.account.id; handleSearchInput() }} class="relative flex cursor-default select-none items-center rounded-sm px-2 py-1.5 text-sm outline-none focus:bg-accent focus:text-accent-foreground">
                    <Icon icon="lucide:check" class="mr-2 h-4 w-4 {searchAccountScope === item.account.id ? '' : 'invisible'}" />{item.account.name || item.account.email}
                  </DropdownMenu.Item>
                {/each}
              {/if}
            </DropdownMenu.Content>
          </DropdownMenu.Portal>
        </DropdownMenu.Root>
        {#if filterMode}
          <span class="inline-flex shrink-0 items-center rounded-md bg-muted px-2 py-1 text-xs text-foreground">
            {filterLabel}
            <button type="button" class="ml-1 rounded p-0.5 hover:bg-background focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring" aria-label={$_('messageList.filterAll')} onclick={() => setFilter('')}><Icon icon="lucide:x" class="h-3 w-3" /></button>
          </span>
        {/if}
        <input bind:this={searchInputRef} bind:value={searchQuery} oninput={handleSearchInput} onkeydown={handleSearchKeydown} type="search" aria-label={$_('searchUI.searchMessages')} placeholder={$_('searchUI.searchMessagesPlaceholder')} class="min-w-[7rem] flex-1 bg-transparent px-1 py-1 text-sm focus:outline-none" />
        <button type="button" class="shrink-0 rounded px-1.5 py-0.5 text-muted-foreground hover:bg-muted focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring" aria-label={$_('searchUI.closeSearch')} onclick={clearSearch}>×</button>
      </div>
      <span role="status" class="text-xs text-muted-foreground" data-search-status>{isSearching || isServerSearching ? $_('searchUI.searching') : !searchQuery.trim() ? '' : allMailSearch && virtualQueryCursor ? `${searchResults.length}+` : $_('searchUI.resultCount', { values: { count: allMailSearch ? searchResults.length : activeCount } })}</span>
      <button type="button" data-native-action="list.refresh" class="sr-only" onclick={refreshActiveSearch}>{$_('searchUI.refresh')}</button>
      {#if allMailSearch || isVirtualFolderView || (searchSource === 'server' && preferServerSearch)}{#if allMailSearch || isVirtualFolderView || (searchSource === 'server' && preferServerSearch)}<SearchOperators compact limited={!allMailSearch} onInsert={insertSearchOperator} />{/if}{/if}
      {#if !allMailSearch && preferServerSearch && !isVirtualFolderView && !(isUnifiedView && folderId !== 'inbox')}
        {#if searchSource === 'server'}
          <button type="button" class="text-xs text-primary hover:underline" onclick={() => { switchToLocalSearch(); void performSearch() }}>{$_('searchUI.searchLocalInstead')}</button>
        {:else}
          <button type="button" class="text-xs text-primary hover:underline" onclick={startServerSearch}>{$_('searchUI.searchServerToo')}</button>
        {/if}
      {/if}
      {#if allMailSearch && searchQuery.trim()}
        <div class="flex flex-wrap items-center gap-2 text-xs">
          <button type="button" data-native-action="list.saveSearch" class="rounded border border-border px-3 py-2 text-sm disabled:opacity-50" disabled={!searchQuery.trim() || !!filterMode} title={filterMode ? $_('searchUI.clearFiltersHint') : $_('searchUI.saveFolder')} onclick={() => virtualFoldersStore.requestSaveSearch(searchQuery.trim(), null, searchAccountScope || null)}>{$_('searchUI.save')}</button>
          <label class="flex items-center gap-1 text-muted-foreground">{$_('searchUI.sortLoaded')} <select bind:value={searchSort} onchange={() => searchResults = sortSearchRows(searchResults)} class="rounded border border-border bg-background p-1"><option value="newest">{$_('searchUI.newest')}</option><option value="oldest">{$_('searchUI.oldestLoaded')}</option></select></label>
        </div>
      {/if}
    </section>
  {/if}
  {#if !showSearch}
  <!-- Header -->
  <div class="spark-list-header flex flex-wrap items-center justify-between gap-y-1 px-4 py-3 border-b border-border">
    <div class="flex min-w-0 flex-1 items-center gap-2 overflow-hidden" class:basis-full={isTriageScopeId(folderId)}>
      {#if showFolderToggle}
        <button
          class="p-1.5 -ml-1 rounded-md hover:bg-muted transition-colors"
          title={withShortcut($_('responsive.folders'), 'app.folders')}
          aria-label={$_('aria.toggleSidebar')}
          onclick={onToggleSidebar}
        >
          <Icon icon="lucide:panel-left" class="w-5 h-5 text-muted-foreground" />
        </button>
      {/if}
        <div class="min-w-0">
          <h2 class="truncate font-semibold text-foreground" title={headerTitle}>{headerTitle}</h2>
        </div>
        {#if isTriageScopeId(folderId) && triageScope && onTriageScopeChange}
          <TriageScopeMenu scope={triageScope} onChange={onTriageScopeChange} onFoldersSaved={() => void loadConversations(undefined, 'replace')} />
        {/if}
    </div>
    <div class="-mr-2 flex shrink-0 items-center gap-1">
      {#if isVirtualFolderView && !isSearchMode}
        <button
          class="p-2 rounded-md hover:bg-muted transition-colors disabled:opacity-50"
          data-native-action="list.refresh" title={withShortcut($_('messageList.refreshVirtualFolder'), 'app.syncFolder')}
          aria-label={$_('messageList.refreshVirtualFolder')}
          aria-busy={manualSyncing}
          disabled={manualSyncing || loading}
          onclick={syncFolder}
        >
          <Icon icon="lucide:refresh-cw" class={manualSyncing ? 'w-5 h-5 text-muted-foreground animate-spin' : 'w-5 h-5 text-muted-foreground'} />
        </button>
      {:else if !isVirtualFolderView && !isSearchMode && (syncing || manualSyncing)}
        <!-- While syncing, show spinning icon that cancels on click -->
        <button
          class="p-2 rounded-md hover:bg-muted transition-colors"
          title={syncProgress ? `${$_('sidebar.syncing')} ${syncProgress.phase}: ${syncProgress.percentage}% - ${$_('sidebar.clickToCancel')}` : `${$_('sidebar.syncing')} ${$_('sidebar.clickToCancel')}`}
          aria-label={syncProgress ? `${$_('sidebar.syncing')} ${syncProgress.phase}: ${syncProgress.percentage}% - ${$_('sidebar.clickToCancel')}` : `${$_('sidebar.syncing')} ${$_('sidebar.clickToCancel')}`}
          onclick={cancelFolderSync}
        >
          <Icon
            icon="lucide:refresh-cw"
            class="w-5 h-5 text-muted-foreground animate-spin"
          />
        </button>
      {:else if !isVirtualFolderView && !isSearchMode}
        <!-- One click syncs this folder; the rare force resync is on right-click. -->
        <ContextMenu.Root>
          <ContextMenu.Trigger>
            <button
              class="p-2 rounded-md hover:bg-muted transition-colors disabled:opacity-50"
              title={withShortcut($_('shortcuts.action.syncFolder'), 'app.syncFolder')}
              aria-label={$_('shortcuts.action.syncFolder')}
              disabled={loading}
              onclick={syncFolder}
            >
              <Icon icon="lucide:refresh-cw" class="w-5 h-5 text-muted-foreground" />
            </button>
          </ContextMenu.Trigger>
          <ContextMenu.Portal>
            <ContextMenu.Content
              class="z-50 min-w-[180px] rounded-md border bg-popover p-1 text-popover-foreground shadow-md"
            >
              <ContextMenu.Item
                onSelect={forceSyncFolder}
                class="relative flex cursor-default select-none items-center rounded-sm px-2 py-1.5 text-sm outline-none focus:bg-accent focus:text-accent-foreground"
              >
                <Icon icon="lucide:refresh-ccw-dot" class="w-4 h-4 mr-2" />
                {$_('messageList.forceResync')}
              </ContextMenu.Item>
            </ContextMenu.Content>
          </ContextMenu.Portal>
        </ContextMenu.Root>
      {/if}
      <button
        class="p-2 rounded-md hover:bg-muted transition-colors {showSearch ? 'bg-muted' : ''}"
        title={showSearch ? $_('common.close') : withShortcut($_('common.search'), 'app.search')}
        aria-keyshortcuts={ariaKeyshortcuts('app.search')}
        aria-label={showSearch ? $_('messageList.clearSearch') : $_('common.search')}
        onclick={toggleSearch}
      >
        <Icon icon={showSearch ? 'lucide:x' : 'lucide:search'} class="w-5 h-5 text-muted-foreground" />
      </button>
      <button
        class="p-2 rounded-md hover:bg-muted transition-colors"
        data-native-action="list.sort" title={getMessageListSortOrder() === 'newest' ? $_('messageList.showingNewest') : $_('messageList.showingOldest')}
        aria-label={getMessageListSortOrder() === 'newest' ? $_('messageList.showingNewest') : $_('messageList.showingOldest')}
        onclick={toggleSortOrder}
      >
        <Icon
          icon={getMessageListSortOrder() === 'newest' ? 'lucide:arrow-down-wide-narrow' : 'lucide:arrow-up-narrow-wide'}
          class="w-5 h-5 text-muted-foreground"
        />
      </button>
    </div>
  </div>
  {/if}


  {#if folderId && !allMailSearch && !isVirtualFolderView}
    <!-- #448 header: which messages (⌘D, the main control), then how they are
         grouped (⌘⇧D, a quiet link). Extra filters and the help card follow. -->
    <div class="border-b border-border px-4 pb-2 pt-3" aria-label={$_('messageList.quickFilters')}>
      <div class="flex gap-1 rounded-[10px] p-0.5 ring-1 ring-inset ring-border" role="group" aria-label={withShortcut($_('listHeader.show'), 'list.triageCycle')} data-list-view-bar>
        {#each triageSegments as segment (segment.value)}
          <button
            type="button"
            class="min-w-0 flex-auto truncate rounded-[7px] px-1.5 py-1.5 text-[13px] transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring {segment.active ? 'bg-foreground/10 font-semibold text-foreground' : 'text-muted-foreground hover:bg-muted hover:text-foreground'}"
            aria-pressed={segment.active}
            title={withShortcut(segment.count ? `${segment.label} · ${segment.count}` : segment.label, segment.shortcut)}
            aria-label={segment.count ? `${segment.label}, ${segment.count}` : segment.label}
            onclick={() => chooseView(segment.value)}
          >{segment.label}{#if segment.count}<span class="ml-1.5 text-[11px] font-normal tabular-nums opacity-75" data-view-count={segment.value} aria-hidden="true">{segment.count}</span>{/if}</button>
        {/each}
      </div>
      <div class="mt-1.5 flex h-6 min-w-0 items-center gap-2">
        <button
          type="button"
          class="inline-flex min-w-0 items-center gap-1.5 rounded text-xs text-muted-foreground hover:text-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
          data-list-grouping
          data-native-action="list.group"
          title={withShortcut($_('listHeader.groupingHint'), 'list.groupToggle')}
          aria-label={`${$_('listHeader.grouping')}: ${inboxDisplayLabel}`}
          onclick={toggleGrouping}
        >
          <Icon icon={inboxDisplayMode === 'categories' ? 'lucide:users-round' : 'lucide:calendar'} class="h-3.5 w-3.5 shrink-0" />
          <span class="truncate">{inboxDisplayLabel}</span>
          <Icon icon="lucide:chevron-down" class="h-3.5 w-3.5 shrink-0" />
        </button>
        {#if extraFilterActive}
          <span class="inline-flex h-6 items-center rounded-md bg-primary/15 pl-2 text-xs text-primary">
            {filterLabel}
            <button
              type="button"
              class="rounded-md p-0.5 hover:bg-muted/60 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
              aria-label={$_('messageList.clearFilter')}
              title={$_('messageList.clearFilter')}
              onclick={() => setFilter('')}
            ><Icon icon="lucide:x" class="h-3.5 w-3.5" /></button>
          </span>
        {/if}
        <div class="-mr-1 ml-auto flex shrink-0 items-center gap-0.5">
          <DropdownMenu.Root>
            <DropdownMenu.Trigger
              class="rounded p-1 text-muted-foreground hover:bg-muted hover:text-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring {extraFilterActive ? 'text-primary' : ''}"
              data-native-action="list.filters"
              aria-label={$_('listHeader.moreFilters')}
              title={$_('listHeader.moreFilters')}
            ><Icon icon="lucide:list-filter" class="h-4 w-4" /></DropdownMenu.Trigger>
            <DropdownMenu.Portal>
              <DropdownMenu.Content side="bottom" align="end" sideOffset={4} class="z-50 min-w-[180px] rounded-md border bg-popover p-1 text-popover-foreground shadow-md">
                {#each extraFilterOptions as opt (opt.value)}
                  <DropdownMenu.Item
                    onSelect={() => setFilter(filterMode === opt.value ? '' : opt.value)}
                    class="relative flex cursor-default select-none items-center rounded-sm px-2 py-1.5 text-sm outline-none focus:bg-accent focus:text-accent-foreground"
                  >
                    <Icon icon="lucide:check" class="mr-2 h-4 w-4 {filterMode === opt.value ? '' : 'invisible'}" />
                    {opt.label}
                  </DropdownMenu.Item>
                {/each}
              </DropdownMenu.Content>
            </DropdownMenu.Portal>
          </DropdownMenu.Root>
          <DropdownMenu.Root>
            <DropdownMenu.Trigger
              class="rounded p-1 text-muted-foreground hover:bg-muted hover:text-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
              aria-label={$_('listHeader.help')}
              title={$_('listHeader.help')}
            ><Icon icon="lucide:info" class="h-4 w-4" /></DropdownMenu.Trigger>
            <DropdownMenu.Portal>
              <DropdownMenu.Content side="bottom" align="end" sideOffset={4} class="z-50 w-[300px] space-y-2 rounded-md border bg-popover p-3 text-xs text-popover-foreground shadow-md">
                <p class="text-sm font-semibold">{$_('listHeader.show')}</p>
                {#each triageSegments as segment (segment.value)}
                  <p class="flex justify-between gap-2"><span>{segment.label}</span><kbd class="text-muted-foreground">{formatShortcut(segment.shortcut)}</kbd></p>
                {/each}
                <p class="flex justify-between gap-2 text-muted-foreground"><span>{$_('listHeader.cycle')}</span><kbd>{formatShortcut('list.triageCycle')}</kbd></p>
                <div class="h-px bg-border"></div>
                <p class="text-sm font-semibold">{$_('listHeader.grouping')}</p>
                {#each inboxDisplayOptions as option (option.id)}
                  <p><span class="font-medium">{option.label}</span> – <span class="text-muted-foreground">{option.description}</span></p>
                {/each}
                <p class="flex justify-between gap-2 text-muted-foreground"><span>{$_('listHeader.switch')}</span><kbd>{formatShortcut('list.groupToggle')}</kbd></p>
                <div class="h-px bg-border"></div>
                <p class="text-muted-foreground">{$_('listHeader.appliesEverywhere')}</p>
              </DropdownMenu.Content>
            </DropdownMenu.Portal>
          </DropdownMenu.Root>
        </div>
      </div>
    </div>
  {/if}


  <!-- Active filter chip (top-tab Unread already has a selected tab) -->

  <!-- Empty Trash bar (only shown when viewing trash folder with messages, not in search mode) -->
  {#if (!allMailSearch && folderType === 'trash') && totalCount > 0 && !isSearchMode}
    <div class="flex items-center justify-end px-4 py-2 bg-muted/50 border-b border-border">
      <Button
        size="sm"
        variant="outline"
        class="text-destructive hover:text-destructive hover:bg-destructive/10 border-destructive/50 bg-muted/50"
        data-native-action="folder.emptyTrash" onclick={() => { showEmptyTrashConfirm = true }}
      >
        <Icon icon="lucide:trash" class="w-4 h-4 mr-1.5" />
        {$_('messageList.emptyTrash')}
      </Button>
    </div>
  {/if}

  <!-- FTS Indexing indicator (only shown when searching and index is incomplete) -->
  {#if showSearch && !indexComplete && isIndexing}
    <div class="px-4 py-2 bg-muted/50 border-b border-border">
      <div class="flex items-center gap-2 text-sm text-muted-foreground">
        <Icon icon="lucide:database" class="w-4 h-4 animate-pulse" />
        <span>{$_('messageList.ftsBuilding', { values: { percentage: indexProgress } })}</span>
      </div>
      <div class="h-1 bg-muted rounded-full mt-1.5 overflow-hidden">
        <div
          class="h-full bg-primary transition-all duration-300"
          style="width: {indexProgress}%"
        ></div>
      </div>
    </div>
  {/if}

  {#if isVirtualFolderView && folderId && !isSearchMode && !filterMode}<OnlineViewCount {folderId} revision={onlineCountRevision} />{/if}
  {#if virtualWarnings}<p class="px-3 py-2 text-xs text-amber-500" role="status">{virtualWarnings}</p>{:else if hiddenVirtualSource}<p class="px-3 py-2 text-xs text-amber-500" role="status">{$_('folderVisibility.viewsWarning')}</p>{/if}
  {#if virtualIssues}<p class="px-3 py-2 text-xs text-destructive" role="status">{virtualIssues}</p>{/if}
  {#if isVirtualFolderView && virtualCacheRefreshedAt && !isSearchMode}
    <p class="px-3 pb-1 text-[10px] text-muted-foreground" role="status">{$_('search.virtualFolderCacheUpdated', { values: { time: virtualCacheRefreshedAt.toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' }) } })}</p>
  {/if}
  {#if isVirtualFolderView && virtualCursor && !loading && !isSearchMode && !virtualIssues}<button type="button" class="px-3 py-2 text-sm text-primary" onclick={loadNextPage}>{$_('search.loadMore')}</button>{/if}
  <div class="relative flex flex-col flex-1 min-h-0">
  {#if orderChanged && !isSearchMode}
    <div class="shrink-0 px-2 py-1.5" role="status">
      <button type="button" class="w-full rounded-full border px-3 py-1.5 text-xs font-medium leading-snug {newMailCount ? 'border-primary bg-primary text-primary-foreground' : 'border-border bg-background text-foreground hover:bg-muted'} focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2" onclick={showNewestMail}>
        {newMailCount ? $_('messageList.newMail', { values: { count: newMailCount } }) : $_('messageList.orderChanged')}
      </button>
    </div>
  {/if}
  {#if checkedThreadIds.size > 0}
    <SelectionObject container={listContainerRef} count={checkedThreadIds.size}>
    <ActionBar
      attached
      count={checkedThreadIds.size}
      actions={(!allMailSearch && folderType === 'trash')
        ? [{ id: 'mail.moveToInbox', label: $_('viewer.moveToInbox'), icon: 'lucide:inbox' }, ...selectionActions]
        : selectionActions}
      disabled={moveMutationInFlight || laterQueueMutationInFlight}
      onAction={runSelectedAction}
      onMove={toggleMoveToDialog}
      onMore={enableCommandPalette ? openCommandPalette : undefined}
      onClear={clearSelection}
    />
    </SelectionObject>
  {/if}


  <!-- Conversation List -->
  {#if openMarker}
    {@const base = openMarker.base}
    {@const h = openMarker.height}
    {@const shape = `M0 0 L${base + 1} 0 L${base + OPEN_MARKER_DEPTH + 1} ${h / 2} L${base + 1} ${h} L0 ${h} Z`}
    {#if openMarker.pinned}
      {@const up = openMarker.pinned === 'top'}
      {@const ax = base + OPEN_MARKER_DEPTH * 0.4}
      {@const ay = h / 2}
      <button type="button" data-open-marker data-pinned={openMarker.pinned} aria-label={$_('messageList.showOpenMessage')} title={$_('messageList.showOpenMessage')} class="fixed z-30 cursor-pointer border-0 bg-transparent p-0 opacity-60 transition-opacity hover:opacity-100" style:left="{openMarker.left - 1}px" style:top="{openMarker.top}px" style:width="{base + OPEN_MARKER_DEPTH + 2}px" style:height="{h}px" onclick={scrollToOpenRow}>
        <svg aria-hidden="true" class="block" width={base + OPEN_MARKER_DEPTH + 2} height={h} viewBox="0 0 {base + OPEN_MARKER_DEPTH + 2} {h}">
          <path d={shape} fill={openMarker.tip} />
          <path d="M{base + 1} 0 L{base + OPEN_MARKER_DEPTH + 1} {h / 2} L{base + 1} {h}" fill="none" stroke="var(--border)" stroke-width="1" stroke-linejoin="round" />
          <path data-marker-arrow={up ? 'up' : 'down'} d={up ? `M${ax - 3} ${ay + 1.5} L${ax} ${ay - 1.5} L${ax + 3} ${ay + 1.5}` : `M${ax - 3} ${ay - 1.5} L${ax} ${ay + 1.5} L${ax + 3} ${ay - 1.5}`} fill="none" stroke="var(--muted-foreground)" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round" />
        </svg>
      </button>
    {:else}
    <svg data-open-marker data-highlight={openMarker.highlight} aria-hidden="true" class="pointer-events-none fixed z-30" style:left="{openMarker.left - 1}px" style:top="{openMarker.top}px" style:clip-path="inset({openMarker.clipTop}px 0 {openMarker.clipBottom}px 0)" width={base + OPEN_MARKER_DEPTH + 2} height={h} viewBox="0 0 {base + OPEN_MARKER_DEPTH + 2} {h}">
      <path d={shape} fill={openMarker.fill} />
      {#if openMarker.highlight}
        <path d={shape} fill={openMarker.rowFill} />
        <path data-marker-outline d="M0 0.5 L{base + 1} 0.5 L{base + OPEN_MARKER_DEPTH + 0.5} {h / 2} L{base + 1} {h - 0.5} L0 {h - 0.5}" fill="none" stroke={openMarker.rowStroke} stroke-width="1" stroke-linejoin="round" />
      {:else}
        <path data-marker-tip d={shape} fill={openMarker.tip} />
        <path data-marker-outline d="M{base + 1} 0 L{base + OPEN_MARKER_DEPTH + 1} {h / 2} L{base + 1} {h}" fill="none" stroke="var(--border)" stroke-width="1" stroke-linejoin="round" />
      {/if}
    </svg>
    {/if}
  {/if}
  <div bind:this={listContainerRef} tabindex="-1" style="overflow-anchor: none" class="message-list-scroll flex-1 min-h-0 overflow-y-auto scrollbar-thin" onscroll={handleListScroll}>
    <div
      class={cn(
        'message-list-card',
        !loading && !visibleError && !isSearchMode && conversations.length === 0 &&
          unavailableReplyLaterRefs.length === 0 &&
          'flex items-center justify-center'
      )}
      class:inbox-category-list={canUseInboxDisplay && conversations.length > 0 && inboxDisplayMode === 'categories'}
      class:inbox-chronological-list={canUseInboxDisplay && conversations.length > 0 && inboxDisplayMode === 'chronological'}
    >
    {#if visibleError && !isSearchMode && activeList.length > 0}
      <ListLoadError
        compact
        kind={visibleErrorKind}
        retryInSeconds={autoRetryIn}
        retrying={loading}
        onRetry={retryListNow}
      />
    {/if}
    {#if unavailableReplyLaterRefs.length > 0}
      <section class="py-1" aria-label={$_('replyLater.unavailable')}>
        {#each unavailableReplyLaterRefs as entry (`${entry.accountId}:${entry.conversationId}`)}
          <ReplyLaterUnavailable {entry} />
        {/each}
      </section>
    {/if}
    {#if loading && conversations.length === 0 && !isSearchMode}
      <div class="flex items-center justify-center h-32">
        <Icon icon="lucide:loader-circle" class="w-6 h-6 animate-spin text-muted-foreground" />
      </div>
    {:else if visibleError && activeList.length === 0 && !filesShown}
      <ListLoadError
        kind={visibleErrorKind}
        context={isSearchMode ? 'search' : 'list'}
        retryInSeconds={isSearchMode ? null : autoRetryIn}
        retrying={loading || isSearching || isServerSearching}
        onRetry={() => isSearchMode ? refreshActiveSearch() : retryListNow()}
      />
    {:else if !allMailSearch && !isUnifiedView && !isVirtualFolderView && (!accountId || !folderId)}
      <div class="flex flex-col items-center justify-center h-full text-muted-foreground">
        <Icon icon="lucide:mail" class="w-12 h-12 mb-2" />
        <p>{$_('messageList.selectFolder')}</p>
      </div>
    {:else if person && filesShown}
      <PersonAttachments bind:this={personFiles} email={person.email} openMessageId={personFileMessage} onOpen={openPersonFile} />
    {:else if isSearchMode}
      <!-- Search Results -->
      {#if (isSearching || isServerSearching) && !(allMailSearch && searchResults.length)}
        <div class="flex flex-col items-center justify-center h-32 gap-2">
          <Icon icon="lucide:loader-circle" class="w-6 h-6 animate-spin text-muted-foreground" />
          {#if isServerSearching}
            <span class="text-xs text-muted-foreground">{$_('search.serverSearching')}</span>
          {/if}
        </div>
      {:else if searchSource === 'server'}
        <!-- Server search results -->
        {#if serverSearchResults.length === 0}
          <div class="flex flex-col items-center justify-center h-full text-muted-foreground">
            <Icon icon="lucide:search" class="w-12 h-12 mb-2" />
            <p>No results found on server for "{searchQuery}"</p>
            <button class="mt-2 text-sm text-primary hover:underline" onclick={switchToLocalSearch}>{$_('search.localSearch')}</button>
          </div>
        {:else}
          <!-- Server results header -->
          <div class="flex items-center justify-between px-4 py-2 bg-muted/30 border-b border-border text-sm text-muted-foreground">
            <span>
              {#if serverSearchCount < serverSearchTotalCount}
                {$_('search.serverResultsCapped', { values: { shown: serverSearchCount, total: serverSearchTotalCount, query: searchQuery } })}
              {:else}
                {$_('search.serverResults', { values: { count: serverSearchCount, query: searchQuery } })}
              {/if}
            </span>
            <span class="text-xs font-medium bg-primary/20 text-primary rounded-full px-1.5 py-0.5">{$_('search.server')}</span>
            <button class="text-xs text-primary hover:underline" onclick={switchToLocalSearch}>
              {$_('search.localSearch')}
            </button>
          </div>
          {#each serverSearchResults as result, index (searchRowKeys[index])}
            {@const resultAccountId = result.accountId || accountId}
            {@const resultFolderId = result.folderId || folderId}
            <ConversationRow
              bind:this={rowRefs[result.threadId]}
              showFolder={foldersDiffer}
              conversation={result}
              density={getMessageListDensity()}
              selected={focusedRowIdentity === focusedRowKey(result, accountId || '', folderId || '')}
                  open={isOpenRow(result)}
                  onPointerActivate={() => focusConversation(result)}
              checked={checkedThreadIds.has(result.threadId)}
              selectionFooter={selectionFooterThread === result.threadId}
              selectionActive={checkedThreadIds.size > 0}
              accountId={resultAccountId}
              folderId={resultFolderId}
              {folderType}
              {selectedMessageIds}
              {selectedQueueRefs}
              {selectedQueueReady}
              selectedIsStarred={!selectedHasUnstarred}
              selectedIsRead={!selectedHasUnread}
              isNonLocal={result._isLocal === false}
              queueActionsEnabled={result._queueCanonical === true}
              backendConversationId={result._canonicalConversationId || ''}
              searchFolderName={result.folderName}
              searchFolderType={result.folderType}
              onOpenInTab={onOpenInTab}
              onSelect={(e) => selectConversation(result.threadId, index, e)}
              onCheck={(checked, e) => handleCheck(result.threadId, checked, index, e)}
              onClearSelection={clearSelection}
              onActionComplete={handleActionComplete}
              {onReply}
              onDelete={(ids) => requestDelete(ids)}
            />
          {/each}

          <!-- Show all results button (when results are capped) -->
          {#if serverSearchCount < serverSearchTotalCount}
            <div class="flex justify-center py-4">
              <button
                bind:this={loadMoreButtonRef}
                class="text-sm text-primary hover:underline focus:outline-none focus:ring-2 focus:ring-primary focus:ring-offset-2 rounded px-2 py-1"
                onclick={() => performServerSearch(0)}
                disabled={isServerSearching}
              >
                {isServerSearching ? $_('common.loading') : $_('search.showAllResults', { values: { total: serverSearchTotalCount } })}
              </button>
            </div>
          {/if}
        {/if}
      {:else if searchResults.length === 0}
        <div class="flex flex-col items-center justify-center h-full text-muted-foreground">
          <Icon icon="lucide:search" class="w-12 h-12 mb-2" />
          {#if !searchQuery.trim()}
            <p>{$_('messageList.searchPrompt')}</p>
          {:else if person}
            <p>{$_('person.noThreads')}</p>
          {:else}
            <p>{$_('messageList.noResults', { values: { query: searchQuery } })}</p>
          {/if}
          {#if virtualQueryCursor}
            <button class="mt-3 rounded px-3 py-2 text-sm text-primary hover:underline" disabled={isSearching} onclick={() => loadMoreSearchResults()}>
              {isSearching ? $_('common.loading') : $_('messageList.loadMore', {values:{remaining:1}})}
            </button>
          {/if}
          {#if !allMailSearch && !indexComplete}
            <p class="text-xs mt-1">{$_('messageList.indexBuilding')}</p>
          {/if}
          {#if !allMailSearch && !isVirtualFolderView && (isUnifiedView || (accountId && folderId))}
            <button
              class="mt-2 text-sm text-primary hover:underline"
              onclick={startServerSearch}
            >
              {$_('search.searchOnServer')}
            </button>
          {/if}
        </div>
      {:else}
        <!-- Local search results header -->
        {#if !allMailSearch}
        <div class="flex items-center justify-between px-4 py-2 bg-muted/30 border-b border-border text-sm text-muted-foreground">
          <span>{$_('messageList.foundResults', { values: { count: searchTotalCount, query: searchQuery } })}</span>
          {#if !allMailSearch && !isVirtualFolderView && (isUnifiedView || (accountId && folderId))}
            <button
              class="text-xs text-primary hover:underline"
              onclick={startServerSearch}
            >
              {$_('search.serverSearch')}
            </button>
          {/if}
        </div>
        {/if}
        {#each searchResults as result, index (searchRowKeys[index])}
          {@const resultAccountId = result.accountId || accountId}
          {@const resultFolderId = result.folderId || folderId}
          <ConversationRow
            bind:this={rowRefs[result.threadId]}
            showFolder={foldersDiffer}
            conversation={result}
            density={getMessageListDensity()}
            selected={focusedRowIdentity === focusedRowKey(result, accountId || '', folderId || '')}
                  open={isOpenRow(result)}
                  onPointerActivate={() => focusConversation(result)}
            checked={checkedThreadIds.has(result.threadId)}
              selectionFooter={selectionFooterThread === result.threadId}
              selectionActive={checkedThreadIds.size > 0}
            accountId={resultAccountId!}
            folderId={resultFolderId!}
            folderType={allMailSearch || isVirtualFolderView ? result.folderType || 'folder' : folderType}
            {selectedMessageIds}
            {selectedQueueRefs}
            {selectedQueueReady}
            selectedIsStarred={!selectedHasUnstarred}
            selectedIsRead={!selectedHasUnread}
            highlightedSubject={result.highlightedSubject}
            highlightedSnippet={result.highlightedSnippet}
            highlightedFromName={result.highlightedFromName}
            searchFolderName={result.folderName}
            searchFolderType={result.folderType}
            onOpenInTab={onOpenInTab}
            onSelect={(e) => selectConversation(result.threadId, index, e)}
            onCheck={(checked, e) => handleCheck(result.threadId, checked, index, e)}
            onClearSelection={clearSelection}
            onActionComplete={handleActionComplete}
            {onReply}
            onDelete={(ids) => requestDelete(ids)}
          />
        {/each}

        <!-- Load more search results -->
        {#if searchResults.length < searchTotalCount}
          <div class="flex justify-center py-4">
            <button
              bind:this={loadMoreButtonRef}
              class="text-sm text-primary hover:underline focus:outline-none focus:ring-2 focus:ring-primary focus:ring-offset-2 rounded px-2 py-1"
              onclick={() => loadMoreSearchResults()}
              disabled={isSearching}
            >
              {isSearching ? $_('common.loading') : $_('messageList.loadMore', { values: { remaining: searchTotalCount - searchResults.length } })}
            </button>
          </div>
        {/if}
      {/if}
    {:else if conversations.length === 0 && unavailableReplyLaterRefs.length === 0 && filterMode}
      <div class="flex flex-col items-center justify-center h-full text-muted-foreground">
        <Icon icon="lucide:funnel-x" class="w-12 h-12 mb-2" />
        <p>{$_('messageList.noFilteredMessages')}</p>
        <button
          class="mt-2 text-sm text-primary hover:underline"
          onclick={() => setFilter('')}
        >
          {$_('messageList.filterAll')}
        </button>
      </div>
    {:else if conversations.length === 0 && unavailableReplyLaterRefs.length === 0}
      <div class="flex flex-col items-center justify-center text-muted-foreground">
        <Icon icon="lucide:inbox" class="w-12 h-12 mb-2" />
        <p>{$_('messageList.noMessages')}</p>
        <button
          class="mt-2 inline-flex items-center gap-2 text-sm text-primary hover:underline disabled:opacity-60 disabled:cursor-wait disabled:no-underline"
          onclick={syncFolder}
          disabled={syncBusy}
          aria-busy={syncBusy}
        >
          {#if syncBusy}
            <Icon icon="lucide:loader-circle" class="w-4 h-4 animate-spin" />
            {$_('sidebar.syncing')}
          {:else}
            {$_('messageList.syncNow')}
          {/if}
        </button>
      </div>
    {:else if canUseInboxDisplay}
      <!-- A keyed branch makes a display-mode change rebuild the group layout
           instead of reusing a previous category card with stale children. -->
      {#key `${inboxDisplayMode}:${inboxCardPreferencesVersion}`}
      {#each inboxGroups() as group (group.id)}
        <section
          class="inbox-display-group"
          class:inbox-display-category={inboxDisplayMode === 'categories'}
          class:inbox-display-chronological={inboxDisplayMode === 'chronological'}
          data-category={group.category}
          aria-label={group.recipient ? `${group.label}: ${group.recipient}` : group.label}
        >
          {#if inboxDisplayMode === 'chronological'}
            <h3 class="inbox-chronological-heading">{group.label}</h3>
          {:else}
            <div class="inbox-category-header">
              <button class="flex min-w-0 flex-1 items-center gap-2 text-left" onclick={() => toggleInboxGroup(group.id)} aria-expanded={!collapsedInboxGroups.has(group.id)}>
                <span class="inbox-category-icon"><Icon icon={group.icon} class="h-4 w-4" /></span>
                <span class="min-w-0 flex-1">
                  <span class="flex items-baseline gap-1.5 text-sm font-semibold text-foreground">{group.label}{#if groupUnreadLabel(group)}<span class="text-xs font-normal tabular-nums text-muted-foreground" data-group-unread title={$_('messageList.unread', { values: { count: groupUnreadLabel(group) } })}>{groupUnreadLabel(group)}</span>{/if}</span>
                  {#if group.recipient}<span class="mt-0.5 block truncate text-xs text-muted-foreground">{group.recipient}</span>{/if}
                </span>
              </button>
              {#if group.conversations.some((conversation: any) => (conversation.unreadCount || 0) > 0)}
                <!-- Says what it does and to how much (#448), instead of a bare ✓. -->
                <button type="button" class="shrink-0 rounded px-1.5 py-0.5 text-xs text-primary hover:underline focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring" aria-label={$_('messageList.markSectionReadNamed', { values: { section: group.label } })} onclick={(event) => markInboxGroupDone(group, event)}>
                  {$_('messageList.markSectionRead')}
                </button>
              {/if}
            </div>
          {/if}
          {#if inboxDisplayMode === 'chronological' || !collapsedInboxGroups.has(group.id)}
            <div class="inbox-category-items" class:inbox-chronological-items={inboxDisplayMode === 'chronological'}>
              {#each visibleInboxConversations(group) as conv (conv.threadId + '-' + ((conv as any).accountId || accountId || ''))}
                {@const convAccountId = (conv as any).accountId || accountId}
                {@const convFolderId = (conv as any).folderId || folderId}
                <ConversationRow
                  bind:this={rowRefs[conv.threadId]}
                  showFolder={foldersDiffer}
                  conversation={conv}
                  density={getMessageListDensity()}
                  selected={focusedRowIdentity === focusedRowKey(conv, accountId || '', folderId || '')}
                  open={isOpenRow(conv)}
                  onPointerActivate={() => focusConversation(conv)}
                  checked={checkedThreadIds.has(conv.threadId)}
              selectionFooter={selectionFooterThread === conv.threadId}
              selectionActive={checkedThreadIds.size > 0}
                  accountId={isUnifiedView || isVirtualFolderView ? convAccountId : accountId!}
                  folderId={isUnifiedView || isVirtualFolderView ? convFolderId : folderId!}
                  folderType={isVirtualFolderView ? folderTypesByID[convFolderId] || 'folder' : folderType}
                  onOpenInTab={onOpenInTab}
                  {selectedMessageIds}
                  {selectedQueueRefs}
                  {selectedQueueReady}
                  selectedIsStarred={!selectedHasUnstarred}
                  selectedIsRead={!selectedHasUnread}
                  onSelect={(e) => selectConversation(conv.threadId, activeIndexOf(conv), e)}
                  onCheck={(checked, e) => handleCheck(conv.threadId, checked, activeIndexOf(conv), e)}
                  onClearSelection={clearSelection}
                  onActionComplete={handleActionComplete}
                  {onReply}
                  onDelete={(ids) => requestDelete(ids)}
                  onHover={() => handleRowHover(conv)}
                />
              {/each}
              {#if !expandedInboxGroups.has(group.id) && getInboxCardVisibleCount(group.category) > 0 && group.conversations.length > getInboxCardVisibleCount(group.category)}
                <button
                  type="button"
                  class="inbox-category-show-all"
                  onclick={() => showAllInboxConversations(group.id)}
                >
                  {$_('inbox.showAll', { values: { count: group.conversations.length } })}
                </button>
              {/if}
            </div>
          {/if}
        </section>
      {/each}
      {/key}

      {#if (frozen?.latest.length ?? conversations.length) < totalCount}
        {#if loading}<div class="flex justify-center py-4 text-sm text-muted-foreground"><Icon icon="lucide:loader-circle" class="mr-2 h-4 w-4 animate-spin" />{$_('common.loading')}</div>{/if}
      {/if}
    {:else}
      {#each conversations as conv, index (conv.threadId + '-' + (conv.accountId || accountId || ''))}
        {@const convAccountId = (conv as any).accountId || accountId}
        {@const convFolderId = (conv as any).folderId || folderId}
        <ConversationRow
          bind:this={rowRefs[conv.threadId]}
          showFolder={foldersDiffer}
          conversation={conv}
          density={getMessageListDensity()}
          selected={focusedRowIdentity === focusedRowKey(conv, accountId || '', folderId || '')}
                  open={isOpenRow(conv)}
                  onPointerActivate={() => focusConversation(conv)}
          checked={checkedThreadIds.has(conv.threadId)}
              selectionFooter={selectionFooterThread === conv.threadId}
              selectionActive={checkedThreadIds.size > 0}
          accountId={isUnifiedView || isVirtualFolderView ? convAccountId : accountId!}
          folderId={isUnifiedView || isVirtualFolderView ? convFolderId : folderId!}
          folderType={isVirtualFolderView ? folderTypesByID[convFolderId] || 'folder' : folderType}
          onOpenInTab={onOpenInTab}
          {selectedMessageIds}
          {selectedQueueRefs}
          {selectedQueueReady}
          selectedIsStarred={!selectedHasUnstarred}
          selectedIsRead={!selectedHasUnread}
          onSelect={(e) => selectConversation(conv.threadId, index, e)}
          onCheck={(checked, e) => handleCheck(conv.threadId, checked, index, e)}
          onClearSelection={clearSelection}
          onActionComplete={handleActionComplete}
          {onReply}
          onDelete={(ids) => requestDelete(ids)}
          onHover={() => handleRowHover(conv)}
        />
      {/each}

      <!-- Load more button for pagination -->
      {#if (frozen?.latest.length ?? conversations.length) < totalCount}
        {#if loading}<div class="flex justify-center py-4 text-sm text-muted-foreground"><Icon icon="lucide:loader-circle" class="mr-2 h-4 w-4 animate-spin" />{$_('common.loading')}</div>{/if}
      {/if}
    {/if}
    </div>
  </div>
  </div>
</div>

<!-- Permanent Delete Confirmation Dialog -->
<ConfirmDialog
  bind:open={showDeleteConfirm}
  title={$_('dialog.deletePermanently')}
  description={$_('dialog.deleteDescription')}
  confirmLabel={$_('dialog.confirmDeletePermanently')}
  variant="destructive"
  onConfirm={handleConfirmPermanentDelete}
  onCancel={() => {
    messageAnimations.finishRemoval(pendingDeleteIds)
    showDeleteConfirm = false
    pendingDeleteIds = []
  }}
/>

<!-- Empty Trash Confirmation Dialog -->
<ConfirmDialog
  bind:open={showEmptyTrashConfirm}
  title={$_('dialog.emptyTrash')}
  description={$_('dialog.emptyTrashDescription')}
  confirmLabel={$_('dialog.confirmEmptyTrash')}
  variant="destructive"
  onConfirm={handleEmptyTrash}
  onCancel={() => { showEmptyTrashConfirm = false }}
/>
