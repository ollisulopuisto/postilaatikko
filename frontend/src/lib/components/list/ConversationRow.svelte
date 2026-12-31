<script lang="ts">
  import { getFocusedPane, setFocusedPane } from '$lib/stores/keyboard.svelte'
  import { swipeableRow, type SwipeKind } from './wheelSwipe'
  import Icon from '@iconify/svelte'
  import { markIn, markOut } from '$lib/markMotion'
  import { formatRelativeDate, formatSpokenDate } from '$lib/utils/date'
  import { decodeHtmlEntities } from '$lib/utils/decodeHtmlEntities'
  import { snippetText } from '$lib/utils/snippetText'
  import { _ } from '$lib/i18n'
  // @ts-ignore - wailsjs path
  import { message, operations } from '../../../../wailsjs/go/models'
  // @ts-ignore - wailsjs path
  import { OpenReaderWindow, MarkAsRead, MarkAsUnread, GetMessage, ResolveMailActionTarget } from '../../../../wailsjs/go/app/App'
  import MarkIcon from '$lib/components/common/MarkIcon.svelte'
  import { rowSentence } from './rowSentence'
  import { mailRefs, type MailRef } from './rowMails'
  import { laterQueue } from '$lib/stores/later.svelte'
  import LaterQueueButton from '$lib/components/common/LaterQueueButton.svelte'
  import MessageContextMenu from '$lib/components/common/MessageContextMenu.svelte'
  import Avatar from '$lib/components/kit/Avatar.svelte'
  import { toasts } from '$lib/stores/toast'
  import { getAccentBarUnread, getShowMessageListCircles, getShowMessageListProfilePics } from '$lib/stores/settings.svelte'
  import { getLayoutMode } from '$lib/stores/layout.svelte'
  import { accountStore, isConfiguredAccountEmail } from '$lib/stores/accounts.svelte'
  import { replyReminders } from '$lib/stores/replyReminders.svelte'
  import { daysWaited } from '$lib/composer/replyReminder'
  import { contactPhotos } from '$lib/stores/contactPhotos.svelte'
  import { domainFromEmail, senderLogos } from '$lib/stores/senderLogos.svelte'
  import { rememberUnreadForUndo } from './undoMutationEvents'
  import { undoable } from './undoToast'
  import { archiveAndMarkReadWithUndo } from '$lib/actions/actingFolder'
  import { withShortcut } from '$lib/keyboard/format'
  import { shownSender } from '$lib/utils/senderName'
  import { isRowOpenTarget } from '../viewer/bubbleLayout'
  import { runMessageMutation } from './mutationInFlight'
  import { stars } from '$lib/stores/stars.svelte'
  import { messageAnimations, type MessageAnimationKind } from '$lib/stores/messageAnimations.svelte'

  interface Props {
    conversation: message.Conversation
    density?: 'micro' | 'compact' | 'standard' | 'large'
    /** The active row: list keys act on it (faint grey). */
    selected: boolean
    /** The message the reading pane shows (strong highlight). */
    open?: boolean
    checked: boolean
    selectionActive?: boolean
    selectionFooter?: boolean
    accountId: string
    folderId: string
    folderType: string
    selectedQueueReady?: boolean
    backendConversationId?: string
    queueActionsEnabled?: boolean
    selectedQueueRefs?: { accountId: string; conversationId: string }[]
    selectedMessageRefs: MailRef[]  // The mails of all checked rows, each with its own account (for multi-select)
    selectedIsStarred: boolean    // Aggregated star state for multi-select
    selectedIsRead: boolean       // Aggregated read state for multi-select
    highlightedSubject?: string     // Subject with <mark> tags for search highlighting
    highlightedSnippet?: string     // Snippet with <mark> tags for search highlighting
    highlightedFromName?: string    // From name with <mark> tags for search highlighting
    searchFolderName?: string       // Folder name to display in search results
    searchFolderType?: string       // Folder type for icon in search results
    showFolder?: boolean            // The rows of this list are in different folders
    isNonLocal?: boolean            // Show cloud icon for non-local server search results
    onSelect: (e?: MouseEvent) => void
    onCheck: (checked: boolean, event?: MouseEvent) => void
    onClearSelection: () => void  // Clear multi-select when right-clicking unchecked row
    onActionComplete?: (autoSelectNext?: boolean, actedThreadIds?: string[], actedMessageIds?: string[]) => void
    onReply?: (mode: 'reply' | 'reply-all' | 'forward', messageId: string) => void
    onDelete?: (messageIds: string[]) => void  // Swipe-left delete (routes through MessageList.requestDelete)
    onOpenInTab?: (accountId: string, folderId: string, threadId: string, folderType: string, subject: string) => void
    onHover?: () => void
    /** Real mouse movement over the row (not a row sliding under a still mouse). */
    onPointerActivate?: () => void
  }

  let {
    conversation,
    density = 'standard',
    selected,
    open = false,
    checked,
    selectionActive = false,
    selectionFooter = false,
    accountId,
    folderId,
    folderType,
    selectedQueueReady = true,
    backendConversationId = conversation.threadId,
    queueActionsEnabled = true,
    selectedQueueRefs = [],
    selectedMessageRefs,
    selectedIsStarred,
    selectedIsRead,
    highlightedSubject = '',
    highlightedSnippet = '',
    highlightedFromName = '',
    searchFolderName = '',
    searchFolderType: _searchFolderType = '',
    showFolder = false,
    isNonLocal = false,
    onSelect,
    onCheck,
    onClearSelection,
    onActionComplete,
    onReply,
    onDelete,
    onOpenInTab,
    onHover,
    onPointerActivate,
  }: Props = $props()

  // Resolve the folder name for this row. In unified inbox, virtual folder and
  // All Inboxes views each conversation can live in a different folder, so we
  // look the folder name up from the account store's O(1) folderIndex.
  // Falls back to searchFolderName passed by search results, then to an empty string.
  const folderName = $derived.by(() => {
    if (searchFolderName) return searchFolderName
    if (!folderId) return ''
    return accountStore.folderIndex[folderId]?.name || ''
  })

  // Forward keyboard access (Alt+M / Alt+C) to this row's context-menu folder picker
  let contextMenuRef: MessageContextMenu | null = null
  let moveMutationInFlight = $state(false)

  export function isFolderPickerOpen(): boolean {
    return contextMenuRef?.isFolderPickerOpen() ?? false
  }

  export function openCreateFilter() { contextMenuRef?.openCreateFilter() }

  export function toggleFolderPicker(mode: 'move' | 'copy') {
    if (!contextMenuRef) return
    // Same target rule as the Delete key: any checked messages act as a set,
    // otherwise the focused row. Applied only on the press that OPENS the
    // picker (close/switch presses keep the target locked), and never
    // mutates the selection — canceling the dialog keeps checkboxes intact.
    if (!contextMenuRef.isFolderPickerOpen()) {
      useMultiSelect = selectedMessageIds.length > 0
    }
    contextMenuRef.toggleFolderPicker(mode)
  }

  // Density-based class mappings
  // micro = smallest (power users), compact = small, standard = default, large = accessibility
  const densityClasses = {
    row: {
      // Reserve a left gutter for the unread dot and hover action stack so
      // sender avatars never overlap or touch those controls.
      micro: 'pl-8 pr-3 py-[var(--list-pad-y-compact)] gap-2',
      compact: 'pl-8 pr-4 py-[var(--list-pad-y-compact)] gap-3',
      standard: 'pl-8 pr-5 py-[var(--list-pad-y)] gap-3',
      large: 'pl-11 pr-6 py-3 gap-5',
    },
    avatar: {
      micro: 'w-6 h-6 text-[10px]',
      compact: 'w-7 h-7 text-xs',
      standard: 'w-8 h-8 text-xs',
      large: 'w-10 h-10 text-sm',
    },
    senderText: {
      micro: 'text-[10px]',
      compact: 'text-xs',
      standard: 'text-xs',
      large: 'text-sm',
    },
    subjectText: {
      micro: 'text-xs leading-4',
      compact: 'text-sm leading-5',
      standard: 'text-sm leading-5',
      large: 'text-base leading-5',
    },
    previewText: {
      micro: 'text-[10px] leading-4',
      compact: 'text-[11px] leading-4',
      standard: 'text-xs leading-4',
      large: 'text-sm leading-5',
    },
    dateText: {
      micro: 'text-[10px]',
      compact: 'text-[11px]',
      standard: 'text-xs',
      large: 'text-sm',
    },
    icon: {
      micro: 'w-3 h-3',
      compact: 'w-3.5 h-3.5',
      standard: 'w-4 h-4',
      large: 'w-5 h-5',
    },
    badge: {
      micro: 'px-1 py-0 text-[10px]',
      compact: 'px-1.5 py-0.5 text-xs',
      standard: 'px-2 py-1 text-xs',
      large: 'px-2.5 py-1 text-sm',
    },
    // Keyboard focus shows the checkbox in place of the quick actions, so the
    // focus ring has somewhere to be.
    checkboxHidden: 'opacity-0 pointer-events-none has-[:focus-visible]:opacity-100 has-[:focus-visible]:pointer-events-auto',
    checkboxInner: {
      micro: 'w-3 h-3',
      compact: 'w-4 h-4',
      standard: 'w-5 h-5',
      large: 'w-6 h-6',
    },
    checkIcon: {
      micro: 'w-2 h-2',
      compact: 'w-3 h-3',
      standard: 'w-4 h-4',
      large: 'w-5 h-5',
    },
    // The action rail fills the same left gutter reserved by each density.
    // This prevents a sliver of the row from showing beside the controls on
    // hover, which made the floating stack look visually broken.
    quickActions: {
      micro: 'w-8',
      compact: 'w-8',
      standard: 'w-9',
      large: 'w-11',
    },
  }

  // Pixel sizes matching densityClasses.avatar so the photo
  // avatar keeps the exact footprint of the colored circle it replaces.
  const AVATAR_PX = { micro: 24, compact: 28, standard: 32, large: 40 } as const

  // Get display name for participants
  function getParticipantNames(): string {
    const label = (conversation as { peopleLabel?: string }).peopleLabel
    if (label) return label
    if (!conversation.participants || conversation.participants.length === 0) {
      return $_('viewer.unknown')
    }

    const names = conversation.participants.map((p) => shownSender(p.name, p.email) || p.email.split('@')[0])

    if (names.length === 1) {
      return names[0]
    } else if (names.length === 2) {
      return names.join(', ')
    } else {
      return `${names[0]}, ${names[1]} +${names.length - 2}`
    }
  }

  async function unreadOf(messageIds: string[]): Promise<string[]> {
    if (!conversation.unreadCount) return []
    if (conversation.unreadCount >= ownMessageIds.length) return messageIds
    const flags = await Promise.all(messageIds.map(id => GetMessage(id).then(found => found && !found.isRead ? id : '').catch(() => '')))
    return flags.filter(Boolean)
  }

  /** Done is archive and mark as read, as in the reader and with the key. */
  async function handleDoneClick(e: MouseEvent) {
    e.stopPropagation()
    messageAnimations.startRemoval(ownMessageIds, 'archive')
    try {
      const messageIds = await resolveOwnMessageTarget()
      const unreadIds = await unreadOf(messageIds)
      await runMessageMutation(ownMessageIds, async () => {
        moveMutationInFlight = true
        try {
          const result = await archiveAndMarkReadWithUndo(messageIds, folderId)
          if (result.coalesced) return
          const operationID = result.operationId
          // The older two-step way undoes only the move.
          if (!result.atomic) rememberUnreadForUndo(operationID, unreadIds)
          if (result.readFailed) toasts.error($_('toast.failedToUpdateReadStatus'))
          undoable($_('toast.archived'), operationID, { messageIds, action: 'archive', after: () => onActionComplete?.() })
          onActionComplete?.(true, [conversation.threadId])
        } finally {
          moveMutationInFlight = false
          messageAnimations.settleRemoval(ownMessageIds)
        }
      })
    } catch (err) {
      messageAnimations.finishRemoval(ownMessageIds)
      console.error('Archive failed:', err)
      toasts.error($_('toast.failedToArchive'))
    }
  }

  async function handleQuickToggleRead(e: MouseEvent) {
    e.stopPropagation()
    const markingAsUnread = ownIsRead
    try {
      const messageIds = await resolveOwnMessageTarget()
      await runMessageMutation(ownMessageIds, async () => {
        if (markingAsUnread) {
          await MarkAsUnread(messageIds)
          toasts.success($_('toast.markedAsUnread'))
        } else {
          await MarkAsRead(messageIds)
          toasts.success($_('toast.markedAsRead'))
        }
        readOverride = !markingAsUnread
        onActionComplete?.()
      })
    } catch (err) {
      console.error('Read status toggle failed:', err)
      toasts.error($_('toast.failedToUpdateReadStatus'))
    }
  }

  async function handleStarClick(e: MouseEvent) {
    e.stopPropagation()
    const isStarred = !ownIsStarred
    try {
      await stars.set(ownMessageIds, isStarred, resolveOwnMessageTarget)
      toasts.success($_(isStarred ? 'toast.starred' : 'toast.starRemoved'))
    } catch (err) {
      console.error('Star toggle failed:', err)
      toasts.error($_('toast.failedToUpdateStar'))
    }
  }

  function handleQuickDelete(e: MouseEvent) {
    e.stopPropagation()
    // Trash opens a confirmation dialog; its parent starts any removal.
    if (folderType !== 'trash') messageAnimations.startRemoval(ownMessageIds, 'trash')
    onDelete?.(ownMessageIds)
  }

  function handleCheckboxClick(e: MouseEvent) {
    e.stopPropagation()
    onCheck(!checked, e)
  }

  // Get message IDs from the conversation for context menu
  // Use messageIds field (populated by ListConversationsByFolder), fallback to messages array
  const ownMessageIds = $derived(
    conversation.messageIds || conversation.messages?.map((m) => m.id) || []
  )
  const activeAnimationKind = $derived(messageAnimations.hasAnimating(ownMessageIds))
  const STAMP_ICON: Record<MessageAnimationKind, string> = {
    archive: 'lucide:archive', trash: 'lucide:trash-2', destroy: 'lucide:trash-2', move: 'lucide:folder-input', spam: 'lucide:octagon-alert', snooze: 'lucide:clock',
    unlater: 'lucide:bookmark', unstar: 'lucide:star-off',
  }
  const STAMP_LABEL: Record<Exclude<MessageAnimationKind, 'spam'>, string> = {
    archive: 'toast.archived', trash: 'toast.movedToTrash', destroy: 'toast.permanentlyDeleted', move: 'toast.moved', snooze: 'snooze.done',
    unlater: 'readLater.removed', unstar: 'toast.starRemoved',
  }
  // The gap closes from the row's own height, whatever the density.
  function foldFrom(stamp: HTMLElement) {
    const row = stamp.closest<HTMLElement>('[data-conversation-row]')
    if (!row) return
    row.style.removeProperty('--row-height') // an earlier act's: the height follows it
    row.style.setProperty('--row-height', `${row.offsetHeight}px`)
  }
  function stampLabel(kind: MessageAnimationKind): string {
    if (kind === 'spam') return folderType === 'spam' ? 'toast.markedAsNotSpam' : 'toast.markedAsSpam'
    return STAMP_LABEL[kind]
  }

  async function resolveOwnMessageTarget(): Promise<string[]> {
    const owningAccountId = conversation.accountId || accountId
    if (!owningAccountId) throw new Error('Cannot validate a message action without its account')
    return ResolveMailActionTarget(operations.Target.createFrom({
      kind: 'matched_messages',
      messages: ownMessageIds.map((messageId) => ({ accountId: owningAccountId, messageId })),
    }))
  }

  // Determine star/read state from this conversation
  const ownIsStarred = $derived(stars.asked(ownMessageIds) ?? conversation.isStarred ?? false)
  const backendIsRead = $derived((conversation.unreadCount || 0) === 0)
  let readOverride: boolean | null = $state(null)
  const ownIsRead = $derived(readOverride ?? backendIsRead)
  const hasUnread = $derived(!ownIsRead)
  const unansweredSince = $derived(backendConversationId ? replyReminders.sentAt(accountId, backendConversationId) : undefined)

  // Context menu state - determines whether to use multi-select or single row
  let useMultiSelect = $state(false)

  // Handle right-click to determine context menu behavior
  function handleContextMenu() {
    if (checked) {
      // This row is part of multi-select - use all selected message IDs
      useMultiSelect = true
    } else {
      // This row is NOT checked - clear selection and act on this row only
      onClearSelection()
      useMultiSelect = false
    }
  }

  const selectedMessageIds = $derived(selectedMessageRefs.map(ref => ref.messageId))

  // Computed values for context menu based on selection state
  const contextMenuMessages = $derived(useMultiSelect ? selectedMessageRefs : mailRefs(conversation, accountId))
  const contextMenuIsStarred = $derived(useMultiSelect ? selectedIsStarred : ownIsStarred)
  const contextMenuIsRead = $derived(useMultiSelect ? selectedIsRead : ownIsRead)

  // Drag start handler: stash messageIds in dataTransfer so
  // the folder drop target can move them via MoveToFolder(). If this row is
  // part of the multi-select, drag the whole checked set; otherwise drag just
  // this row's messages (matches the context-menu selection rule).
  function handleDragStart(e: DragEvent) {
    if (!e.dataTransfer) return
    const messageIds = checked ? selectedMessageIds : ownMessageIds
    if (messageIds.length === 0) return
    const payload = JSON.stringify({ messageIds })
    e.dataTransfer.setData('application/x-aerion-messages', payload)
    e.dataTransfer.effectAllowed = 'move'
  }

  // --- Swipe gestures ---
  // Touch (narrow layout): swipe right on a row toggles its checkbox; swipe
  // left deletes (same flow as the Delete key — Trash with Undo, or the
  // permanent-delete confirm in Trash folders). Trackpad (any layout):
  // two-finger horizontal swipes do the same; the list reads those for all its
  // rows (wheelSwipe.ts). touch-pan-y on the row lets the browser own vertical
  // scrolling (it fires touchcancel when it takes over).
  const TOUCH_LOCK_PX = 10             // movement before axis lock decision
  const TOUCH_FIRE_PX = 48             // horizontal travel that fires the action

  const SWIPE_ANIM_MS = 700            // keep in sync with the swipe keyframe durations

  let touchStartX = 0
  let touchStartY = 0
  let touchAxis: 'none' | 'h' | 'v' = 'none'
  let touchFired = false
  let swipeConsumedClick = false
  // Plays the nudge-and-bounce keyframe on the row; the action lands at the
  // bounce (wheel deltas arrive too fast for live proportional tracking)
  let swipeAnim = $state<SwipeKind | 'none'>('none')

  function fireSwipeAction(kind: SwipeKind) {
    switch (kind) {
      case 'select':
        onCheck(!checked)   // no event => plain toggle, no shift-range semantics
        return
      case 'delete':
        // Same target rule as drag + context menu: a checked row acts on the
        // whole selection, an unchecked row acts on itself only
        onDelete?.(checked ? selectedMessageIds : ownMessageIds)
        return
    }
  }

  function playSwipeFeedback(kind: SwipeKind) {
    swipeAnim = kind
    setTimeout(() => {
      swipeAnim = 'none'
      fireSwipeAction(kind)
    }, SWIPE_ANIM_MS)
  }

  function handleTouchStart(e: TouchEvent) {
    if (getLayoutMode() !== 'narrow') return
    touchStartX = e.touches[0].clientX
    touchStartY = e.touches[0].clientY
    touchAxis = 'none'
    touchFired = false
  }

  function handleTouchMove(e: TouchEvent) {
    if (getLayoutMode() !== 'narrow') return
    if (touchFired) return
    const dx = e.touches[0].clientX - touchStartX
    const dy = e.touches[0].clientY - touchStartY
    if (touchAxis === 'v') return
    if (touchAxis === 'none' && Math.max(Math.abs(dx), Math.abs(dy)) < TOUCH_LOCK_PX) return
    if (touchAxis === 'none') touchAxis = Math.abs(dx) > Math.abs(dy) ? 'h' : 'v'
    if (touchAxis !== 'h') return
    if (Math.abs(dx) < TOUCH_FIRE_PX) return
    touchFired = true
    swipeConsumedClick = true
    playSwipeFeedback(dx > 0 ? 'select' : 'delete')
  }

  function handleTouchEnd() {
    touchAxis = 'none'
    touchFired = false
  }

  function handleRowClick(e: MouseEvent) {
    if (swipeConsumedClick) {
      swipeConsumedClick = false
      return
    }
    // Open at once (owner 2026-12-23): waiting for a possible second click cost
    // every click 220 ms. A double click then also opens the message in a tab.
    if (e.detail > 1) return
    rowButton?.focus({ preventScroll: true })
    onSelect(e)
  }

  // Everything the row shows by weight, dot, icon or number, in words.
  let rowButton = $state<HTMLButtonElement>()
  const waited = $derived(unansweredSince ? daysWaited(unansweredSince, new Date()) : 0)
  const noReply = $derived(!unansweredSince ? '' : waited > 0 ? $_('replyReminder.noReply', { values: { days: waited } }) : $_('replyReminder.noReplyYet'))
  const sentence = $derived(rowSentence({
    first: [checked && $_('rowSentence.selected'), hasUnread && $_('rowSentence.unread')],
    who: getParticipantNames(),
    subject: conversation.subject || $_('viewer.noSubject'),
    when: formatSpokenDate(new Date(conversation.latestDate)),
    marks: [
      conversation.messageCount > 1 && $_('undoHistory.messages', { values: { count: conversation.messageCount } }),
      conversation.hasAttachments && $_('rowSentence.attachment'),
      ownIsStarred && $_('rowSentence.starred'),
      queueActionsEnabled && laterQueue.has(accountId, backendConversationId) && $_('rowSentence.later'),
      noReply,
      isNonLocal && $_('search.notSyncedLocally').replace(/[()]/g, ''),
      showFolder && folderName && $_('messageList.foundIn', { values: { folder: folderName } }),
    ],
  }))

</script>

<MessageContextMenu
  nativeActive={selected && !useMultiSelect && getFocusedPane()!=='viewer'}
  bind:this={contextMenuRef}
  messages={contextMenuMessages}
  replyMessageId={useMultiSelect ? undefined : (ownMessageIds.at(-1) || undefined)}
  conversationId={useMultiSelect ? undefined : backendConversationId}
  laterTargets={useMultiSelect ? selectedQueueRefs : undefined}
  laterActionsEnabled={useMultiSelect ? selectedQueueReady : queueActionsEnabled}
  {accountId}
  currentFolderId={folderId}
  {folderType}
  isStarred={contextMenuIsStarred}
  isRead={contextMenuIsRead}
  {onActionComplete}
  onReply={useMultiSelect ? undefined : onReply}
  onOpenInTab={!useMultiSelect && backendConversationId && onOpenInTab ? () => onOpenInTab(accountId, folderId, backendConversationId, folderType, conversation.subject || '') : undefined}
  onOpenChange={(open: boolean) => { if (open) handleContextMenu() }}
>
  <!-- The pointer uses the whole row; the keyboard and a screen reader use the
       button inside it, which stands beside the other controls. -->
  <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_noninteractive_element_interactions -->
  <div
    data-conversation-row
    data-density={density}
    data-bulk-checked={checked}
    data-active={selected}
    data-selecting={selectionActive}
    data-open={open}
    data-stamped={activeAnimationKind}
    style:padding-bottom={selectionFooter ? '3.25rem' : undefined}
    data-mail-row-key={JSON.stringify([conversation.accountId || accountId || '', backendConversationId || conversation.threadId])}
    draggable={getLayoutMode() !== 'narrow'}
    class="group relative w-full flex items-start overflow-hidden touch-pan-y {densityClasses.row[density]} text-left border-b border-border transition-colors duration-300 cursor-pointer outline-none {activeAnimationKind ? `row-anim-${activeAnimationKind}` : ''} {activeAnimationKind ? '' : checked ? 'bg-primary/50' : open && !selectionActive
      ? 'bg-primary/20'
      : ''} {getAccentBarUnread() && hasUnread ? 'border-l-2 border-l-primary' : ''} {swipeAnim === 'select' ? 'swipe-select-anim' : ''} {swipeAnim === 'delete' ? 'swipe-delete-anim' : ''}"
    onmouseenter={() => onHover?.()}
    onmousemove={(event) => { if (!selected && (event.movementX !== 0 || event.movementY !== 0)) onPointerActivate?.() }}
    onclick={handleRowClick}
    ondblclick={async (event) => {
      if (!isRowOpenTarget(event.target, event.currentTarget)) return
      event.preventDefault()
      if (!backendConversationId) { onSelect(); return }
      if (onOpenInTab) {
        onOpenInTab(accountId, folderId, backendConversationId, folderType, conversation.subject || '')
        return
      }
      try { await OpenReaderWindow(accountId, folderId, backendConversationId, folderType) }
      catch (error) { toasts.error(String(error)) }
    }}
    ondragstart={handleDragStart}
    ontouchstart={handleTouchStart}
    ontouchmove={handleTouchMove}
    ontouchend={handleTouchEnd}
    ontouchcancel={handleTouchEnd}
    use:swipeableRow={playSwipeFeedback}
    role="listitem"
  >
    <!-- Its press bubbles to the row. Enter, Space and the letters belong to the
         list's own keys (App.svelte), as on a row the arrows made active. -->
    <button
      bind:this={rowButton}
      type="button"
      data-row-button
      class="pointer-events-none absolute inset-0 z-[1] rounded-md focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-ring"
      aria-label={sentence}
      aria-current={open ? 'true' : undefined}
      onfocus={() => { setFocusedPane('messageList'); if (!selected) onPointerActivate?.() }}
    ></button>

    {#if swipeAnim === 'select'}
      <!-- Swipe feedback: select/deselect bubble pops in at the left edge
           while the row nudges right, fading out as the row settles -->
      <div class="swipe-select-indicator-track pointer-events-none absolute inset-y-0 left-1 z-10 flex items-center">
        <div class="swipe-select-indicator flex items-center justify-center rounded-full bg-primary text-primary-foreground w-6 h-6 shadow-md">
          <Icon icon={checked ? 'lucide:x' : 'lucide:check'} class="w-4 h-4" />
        </div>
      </div>
    {/if}

    {#if swipeAnim === 'delete'}
      <!-- Swipe feedback: delete bubble pops in at the right edge while the
           row nudges left, fading out as the row settles -->
      <div class="swipe-delete-indicator-track pointer-events-none absolute inset-y-0 right-1 z-10 flex items-center">
        <div class="swipe-select-indicator flex items-center justify-center rounded-full bg-destructive text-destructive-foreground w-6 h-6 shadow-md">
          <Icon icon="lucide:trash-2" class="w-4 h-4" />
        </div>
      </div>
    {/if}

    {#if activeAnimationKind}
      <!-- What was done, on the row itself, before it folds away (owner
           2026-12-27). The notification says the same to a screen reader. -->
      <div data-row-stamp={activeAnimationKind} use:foldFrom class="row-stamp row-stamp-{activeAnimationKind}" aria-hidden="true">
        <span class="row-stamp-icon flex-shrink-0">
          <Icon icon={STAMP_ICON[activeAnimationKind]} class="h-5 w-5" />
          {#if activeAnimationKind === 'spam'}<Icon icon={STAMP_ICON.spam} class="h-5 w-5" />{/if}
        </span>
        <span class="truncate">{$_(stampLabel(activeAnimationKind))}</span>
      </div>
    {/if}

    {#if !selectionActive}
    <!-- Quick actions replace the avatar on the active row only (mouse or
         arrows make a row active), so one row shows them: the row keys act
         on. Tabbing into the buttons themselves also shows them. -->
    <div
      data-quick-actions
      class="absolute inset-y-0 left-0 z-20 flex flex-col items-center justify-center gap-0.5 bg-transparent transition-opacity duration-150 {selected ? 'opacity-100 pointer-events-auto' : 'opacity-0 pointer-events-none focus-within:opacity-100 focus-within:pointer-events-auto'} {densityClasses.quickActions[density]}"
      role="group"
      aria-label={$_('rowSentence.actions')}
    >
      <button
        type="button"
        style="--act: var(--family-away)" class="quick-row-action focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
        title={withShortcut($_('viewer.doneHint'), 'mail.archiveAndMarkRead')}
        aria-label={$_('common.done')}
        onclick={handleDoneClick}
        disabled={moveMutationInFlight}
        aria-busy={moveMutationInFlight}
      >
        <Icon icon="lucide:check" class="w-3.5 h-3.5" />
      </button>
      <button
        type="button"
        class="quick-row-action focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
        title={$_(ownIsRead ? 'shortcuts.action.markUnread' : 'shortcuts.action.markRead')}
        aria-label={$_(ownIsRead ? 'shortcuts.action.markUnread' : 'shortcuts.action.markRead')}
        onclick={handleQuickToggleRead}
      >
        <Icon icon="lucide:circle" class="w-3.5 h-3.5 {!ownIsRead ? 'icon-filled' : ''}" />
      </button>
      <button
        type="button"
        style="--act: var(--family-gone)" class="quick-row-action focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
        title={$_('common.delete')}
        aria-label={$_('common.delete')}
        onclick={handleQuickDelete}
        disabled={moveMutationInFlight}
      >
        <Icon icon="lucide:trash-2" class="w-3.5 h-3.5" />
      </button>
    </div>

    {/if}

    <!-- The checkbox takes the place of the quick actions, so selecting moves
         nothing (owner 2026-12-27). Before that it shows only to the keyboard.
         An empty box is faint, so the ticked ones stand out (owner 2026-12-27). -->
    <div
      class="quick-selection-checkbox absolute left-0 top-0 z-20 flex items-center justify-center {densityClasses.quickActions[density]} {checked || selectionActive ? 'opacity-100' : densityClasses.checkboxHidden}"
      style:bottom={selectionFooter ? '3.25rem' : '0'}
    >
      <button
        type="button"
        role="checkbox"
        aria-checked={checked}
        aria-label={conversation.subject ? `${$_('messageList.checkConversation')}: ${conversation.subject}` : $_('messageList.checkConversation')}
        class="{densityClasses.checkboxInner[density]} rounded border before:absolute before:inset-0 {checked
          ? 'bg-primary border-primary'
          : 'border-muted-foreground/40 group-hover:border-muted-foreground hover:border-primary focus-visible:border-muted-foreground contrast-more:border-muted-foreground'} flex items-center justify-center transition-colors duration-200 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
        onclick={handleCheckboxClick}
      >
        {#if checked}
          <Icon icon="lucide:check" class="{densityClasses.checkIcon[density]} text-primary-foreground" />
        {/if}
      </button>
    </div>

    <!-- Same absolute anchor as the middle hover action: left-1 (4px) +
         4px container padding + 10px button centre = 18px from the row. -->
    <!-- While selecting, the checkbox has this place and the dot stands before
         the date: bold text alone did not tell unread mail (owner 2026-12-31). -->
    {#if !selectionActive}
      <!-- A block of its own: it moves when the mail is read, not when selecting starts. -->
      {#if hasUnread}
      <span
        data-unread-dot
        aria-hidden="true"
        in:markIn
        out:markOut
        class="absolute left-[13px] top-[calc(50%-5px)] z-10 w-2.5 h-2.5 rounded-full bg-primary transition-opacity duration-150 {selected ? 'opacity-0' : ''}"
        title={$_('shortcuts.action.markRead')}
      ></span>
      {/if}
    {/if}

    <!-- Sender avatar: colored circle, or the contact's photo when enabled
         (falling back to the colored circle when the contact has no photo) -->
    {#if getShowMessageListCircles()}
      {@const senderEmail = conversation.participants?.[0]?.email || ''}
      {@const avatarPhoto = getShowMessageListProfilePics() || isConfiguredAccountEmail(senderEmail) ? contactPhotos.get(senderEmail) : undefined}
      {@const senderLogo = avatarPhoto ? undefined : senderLogos.get(domainFromEmail(senderEmail))}
      <div>
        <Avatar
          email={senderEmail || conversation.threadId}
          name={conversation.participants?.[0]?.name}
          size={AVATAR_PX[density]}
          photoData={avatarPhoto?.data}
          photoMediaType={avatarPhoto?.mediaType}
          logoData={senderLogo?.data}
          logoMediaType={senderLogo?.mediaType}
        />
      </div>
    {/if}

    <!-- Subject and time lead the row; sender and compact status metadata sit
         on one secondary line so folder labels don't compete for headline space. -->
    <div class="flex-1 min-w-0">
      <div class="flex items-baseline gap-2" aria-hidden="true">
        <!-- Subject (with highlighting if in search mode) -->
        {#if highlightedSubject}
          <p
            class="min-w-0 flex-1 truncate {densityClasses.subjectText[density]} {hasUnread ? 'font-semibold text-foreground' : 'font-medium text-foreground/90'}"
          >
            <!-- eslint-disable-next-line svelte/no-at-html-tags -- highlightMatches only inserts <mark> around already-escaped text -->
            {@html highlightedSubject}
          </p>
        {:else}
          <p
            class="min-w-0 flex-1 truncate {densityClasses.subjectText[density]} {hasUnread ? 'font-semibold text-foreground' : 'font-medium text-foreground/90'}"
          >
            {conversation.subject || $_('viewer.noSubject')}
          </p>
        {/if}

        <!-- Time remains easy to scan at the far edge of the headline. -->
        {#if selectionActive && hasUnread}
          <!-- On the blue of a ticked row it has the text's colour, to be seen. -->
          <span data-unread-dot class="h-2.5 w-2.5 flex-shrink-0 self-center rounded-full {checked ? 'bg-foreground' : 'bg-primary'}"></span>
        {/if}
        <span class="{densityClasses.dateText[density]} text-muted-foreground flex-shrink-0">
          {formatRelativeDate(new Date(conversation.latestDate))}
        </span>
      </div>

      <div class="flex min-w-0 items-center gap-2">
        <!-- Sender is secondary to the subject. -->
        {#if highlightedFromName}
          <span aria-hidden="true" class="min-w-0 flex-1 truncate {densityClasses.senderText[density]} {hasUnread ? 'font-medium text-foreground/80' : 'text-muted-foreground'}">
            <!-- eslint-disable-next-line svelte/no-at-html-tags -- highlightMatches only inserts <mark> around already-escaped text -->
            {@html highlightedFromName}
          </span>
        {:else}
          <span aria-hidden="true" class="min-w-0 flex-1 truncate {densityClasses.senderText[density]} {hasUnread ? 'font-medium text-foreground/80' : 'text-muted-foreground'}">
            {getParticipantNames()}
          </span>
        {/if}

        <!-- One compact status line keeps attachment and location information
             available without spending a full label-sized column on the folder. -->
        <div class="flex flex-shrink-0 items-center gap-1.5 text-muted-foreground">
          {#if unansweredSince}
            <span data-no-reply aria-hidden="true" class="inline-flex items-center gap-1 whitespace-nowrap rounded-full bg-primary/15 px-1.5 text-[11px] leading-4 text-foreground">
              <Icon icon="lucide:bell" class="h-3 w-3" />
              {noReply}
            </span>
          {/if}
          {#if conversation.messageCount > 1}
            <span aria-hidden="true" class="rounded-full bg-muted px-1.5 text-[10px] leading-4 tabular-nums" title={$_('undoHistory.messages', { values: { count: conversation.messageCount } })}>
              {conversation.messageCount}
            </span>
          {/if}
          {#if conversation.hasAttachments}
            <span title={$_('viewer.attachments')} aria-hidden="true">
              <Icon icon="lucide:paperclip" class="{densityClasses.icon[density]} text-foreground/70" />
            </span>
          {/if}
          {#if isNonLocal}
            <span title={$_('search.notSyncedLocally')} aria-hidden="true">
              <Icon icon="lucide:cloud" class="{densityClasses.icon[density]} text-muted-foreground" />
            </span>
          {/if}
          {#if showFolder && folderName}
            <span title={$_('messageList.foundIn', { values: { folder: folderName } })} aria-hidden="true">
              <Icon icon="lucide:folder" class="{densityClasses.icon[density]} opacity-60" />
            </span>
          {/if}
          <!-- While selecting, the marks stay but cannot be pressed: the row keeps
               its height and its icons their places. -->
          <span class="row-marks inline-flex items-center" inert={selectionActive}>
            <button
              type="button"
              class="mark-button mark-button-row inline-flex h-6 w-6 shrink-0 items-center justify-center rounded text-muted-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
              title={withShortcut($_(ownIsStarred ? 'viewer.removeStar' : 'viewer.star'), 'mail.star')}
              aria-label={$_('viewer.star')}
              aria-pressed={ownIsStarred}
              onclick={handleStarClick}
              onkeydown={event => event.stopPropagation()}
            >
              <MarkIcon icon="lucide:star" on={ownIsStarred} color="var(--color-yellow-500, #eab308)" name="star" />
            </button>
            <LaterQueueButton onComplete={() => onActionComplete?.(false)} {accountId} conversationId={queueActionsEnabled ? backendConversationId : ''} variant="row" />
          </span>
        </div>
      </div>

      <!-- Snippet (with highlighting if in search mode) -->
      {#if highlightedSnippet}
        <p class="truncate {densityClasses.previewText[density]} text-muted-foreground">
          <!-- eslint-disable-next-line svelte/no-at-html-tags -- highlightMatches only inserts <mark> around already-escaped text -->
          {@html highlightedSnippet}
        </p>
      {:else if conversation.snippet}
        <p class="truncate {densityClasses.previewText[density]} text-muted-foreground">
          {snippetText(decodeHtmlEntities(conversation.snippet))}
        </p>
      {:else if conversation.isEncrypted}
        <p class="truncate {densityClasses.previewText[density]} text-muted-foreground italic">
          {$_('messageList.encryptedContent')}
        </p>
      {:else}
        <p class="truncate {densityClasses.previewText[density]} text-muted-foreground italic">
          {$_('messageList.noContent')}
        </p>
      {/if}
    </div>

  </div>
</MessageContextMenu>

<style>
  .quick-row-action {
    display: inline-flex;
    width: 1.25rem;
    height: 1.25rem;
    align-items: center;
    justify-content: center;
    border-radius: 0.4375rem;
    color: var(--muted-foreground);
    background: color-mix(in srgb, var(--muted) 72%, transparent);
    transition: background-color 150ms ease, color 150ms ease, transform 150ms ease;
  }

  /* Pointed at, a button takes the colour of what it does (src/motion.css). */
  .quick-row-action:hover:not(:disabled) {
    z-index: 1;
    color: var(--foreground);
    background: color-mix(in srgb, var(--act, var(--primary)) 45%, var(--background));
    box-shadow: 0 0 0 1px var(--act, var(--primary));
    transform: scale(1.25);
  }
  .quick-row-action:active:not(:disabled) { transform: scale(0.92); }

  /* The checkbox with the keyboard stands where the actions and the dot are. */
  [data-conversation-row]:has(.quick-selection-checkbox :focus-visible) [data-quick-actions],
  [data-conversation-row][data-selecting="false"]:has(.quick-selection-checkbox :focus-visible) [data-unread-dot] {
    opacity: 0;
    pointer-events: none;
  }

  /* Swipe-to-select feedback: nudge right, then bounce back; the checkbox
     checks as the row settles. Duration must match SWIPE_ANIM_MS. Both the
     rule and keyframes are global because the class is applied through a
     dynamic string, which Svelte's scoped-CSS pruning can't see. */
  @keyframes -global-swipe-select {
    0% {
      transform: translateX(0);
    }
    35% {
      transform: translateX(48px);
    }
    55% {
      transform: translateX(48px);
    }
    100% {
      transform: translateX(0);
    }
  }

  :global(.swipe-select-anim) {
    animation: swipe-select 700ms ease-out;
  }

  /* Mirror of swipe-select: nudge LEFT for swipe-to-delete */
  @keyframes -global-swipe-delete {
    0% {
      transform: translateX(0);
    }
    35% {
      transform: translateX(-48px);
    }
    55% {
      transform: translateX(-48px);
    }
    100% {
      transform: translateX(0);
    }
  }

  :global(.swipe-delete-anim) {
    animation: swipe-delete 700ms ease-out;
  }

  /* Counter-translation keeping the delete bubble stationary at the right
     edge while the row slides left out from under it */
  .swipe-delete-indicator-track {
    animation: swipe-delete-counter 700ms ease-out forwards;
  }

  @keyframes swipe-delete-counter {
    0% {
      transform: translateX(0);
    }
    35% {
      transform: translateX(48px);
    }
    55% {
      transform: translateX(48px);
    }
    100% {
      transform: translateX(0);
    }
  }

  /* The bubble lives INSIDE the row, so it would ride along with the nudge —
     this counter-translation (mirror of swipe-select) keeps it visually
     stationary in the strip the row vacates. */
  .swipe-select-indicator-track {
    animation: swipe-select-counter 700ms ease-out forwards;
  }

  @keyframes swipe-select-counter {
    0% {
      transform: translateX(0);
    }
    35% {
      transform: translateX(-48px);
    }
    55% {
      transform: translateX(-48px);
    }
    100% {
      transform: translateX(0);
    }
  }

  /* Select/deselect bubble: pop in, hold, fade out — fill-mode forwards keeps
     it at opacity 0 until the {#if} removes it. Fades fully out by 80% of the
     nudge so it never overlaps the checkbox as the row settles and checks. */
  .swipe-select-indicator {
    animation: swipe-select-pop 700ms ease-out forwards;
  }

  @keyframes swipe-select-pop {
    0% {
      opacity: 0;
      transform: scale(0.4);
    }
    25% {
      opacity: 1;
      transform: scale(1.15);
    }
    75% {
      opacity: 1;
      transform: scale(1);
    }
    95% {
      opacity: 0;
      transform: scale(0.8);
    }
    100% {
      opacity: 0;
      transform: scale(0.8);
    }
  }

  /* What was done to the row, in the app's motion language (src/motion.css,
     docs/motion.md): a strip that is there at once and stands still to be
     read, then a wipe that says where the mail went. Mail that leaves is wiped off with its strip,
     and the gap closes (MESSAGE_EXIT_ANIM_DURATION_MS). */
  :global(.row-anim-archive),
  :global(.row-anim-trash),
  :global(.row-anim-destroy),
  :global(.row-anim-move),
  :global(.row-anim-unlater),
  :global(.row-anim-unstar),
  :global(.row-anim-spam),
  :global(.row-anim-snooze) {
    --leave: leave-behind;
    animation:
      var(--leave) var(--motion-leave) var(--ease-leave) var(--motion-read) both,
      row-fold var(--motion-close) var(--ease-close) calc(var(--motion-read) + var(--motion-leave) - 80ms) forwards;
    pointer-events: none;
  }

  :global(.row-anim-trash),
  :global(.row-anim-destroy) { --leave: leave-thrown; }
  :global(.row-anim-destroy) { --motion-read: var(--motion-read-final); }
  :global(.row-anim-spam) { --leave: leave-shut; }
  :global(.row-anim-snooze) { --leave: leave-ahead; }

  /* The row has the strip's colour under its border too, so that strips that
     meet are one block (sidebar-polish.css). */
  :global([data-stamped]) {
    --stamp: var(--family-away);
    --strip: color-mix(in srgb, var(--stamp) var(--strength-act), var(--background));
    --strip-bar: linear-gradient(to right, var(--stamp) 5px, transparent 5px);
  }
  :global([data-stamped="unlater"]),
  :global([data-stamped="unstar"]) { --stamp: var(--family-unmark); }
  :global([data-stamped="move"]) { --stamp: var(--family-sort); }
  :global([data-stamped="trash"]),
  :global([data-stamped="destroy"]) { --stamp: var(--family-gone); }
  :global([data-stamped="destroy"]) { --strip: color-mix(in srgb, var(--stamp) var(--strength-final), black); }
  :global([data-stamped="spam"]) { --stamp: var(--family-reject); }
  :global([data-stamped="snooze"]) { --stamp: var(--family-time); }

  .row-stamp {
    position: absolute;
    inset: 0;
    z-index: 30;
    display: flex;
    align-items: center;
    gap: 0.75rem;
    padding: 0 1.25rem;
    border-left: 4px solid var(--stamp);
    background: var(--strip);
    color: var(--foreground);
    font-weight: 600;
    pointer-events: none;
  }

  .row-stamp-destroy { color: white; }
  .row-stamp-icon {
    display: inline-flex;
    animation: var(--motion-settle) var(--ease-settle) both;
  }
  .row-stamp-archive .row-stamp-icon { animation: none; }
  .row-stamp-archive .row-stamp-icon :global(svg rect) { animation: icon-lid 380ms cubic-bezier(0.34, 1.4, 0.64, 1) both; }
  .row-stamp-trash .row-stamp-icon,
  .row-stamp-destroy .row-stamp-icon { animation: icon-crumple 420ms ease-out both; }
  .row-stamp-move .row-stamp-icon { animation-name: icon-from-right; }
  .row-stamp-spam .row-stamp-icon { position: relative; animation: none; }
  .row-stamp-spam .row-stamp-icon :global(svg) {
    --cut: repeating-linear-gradient(90deg, #000 0 2.5px, transparent 2.5px 5px);
    -webkit-mask-image: var(--cut);
    mask-image: var(--cut);
    animation: icon-shred 260ms cubic-bezier(0.45, 0, 0.2, 1) 160ms both;
  }
  .row-stamp-spam .row-stamp-icon :global(svg + svg) {
    --cut: repeating-linear-gradient(90deg, transparent 0 2.5px, #000 2.5px 5px);
    --slip: 3px;
    position: absolute;
    inset: 0;
  }
  .row-stamp-snooze .row-stamp-icon { animation-name: icon-turn; }

  @keyframes -global-row-fold {
    from { max-height: var(--row-height, 90px); }
    to {
      min-height: 0;
      max-height: 0;
      margin-block: -1px; /* the border stays: it is !important */
      padding-block: 0;
      border-block-width: 0;
    }
  }

  @keyframes icon-lid { from { transform: translateY(-6px); } }
  @keyframes icon-shred { to { transform: translateY(var(--slip, -3px)); } }
  @keyframes icon-crumple {
    0% { transform: scale(1.2); }
    30% { transform: scale(0.84, 1.04) rotate(-7deg); }
    55% { transform: scale(1.06, 0.84) rotate(5deg); }
    78% { transform: scale(0.95, 1.02) rotate(-2deg); }
    100% { transform: none; }
  }

  @keyframes icon-from-right { from { transform: translateX(26px); } }
  @keyframes icon-turn { from { transform: rotate(-180deg); } }

  /* Without movement the strip shows for the same time and is then gone. */
  @media (prefers-reduced-motion: reduce) {
    :global(.row-anim-archive),
    :global(.row-anim-trash),
    :global(.row-anim-destroy),
    :global(.row-anim-move),
    :global(.row-anim-unlater),
    :global(.row-anim-unstar),
    :global(.row-anim-spam),
    :global(.row-anim-snooze),
    .row-stamp .row-stamp-icon,
    .row-stamp .row-stamp-icon :global(svg),
    .row-stamp .row-stamp-icon :global(svg rect) {
      animation: none !important;
    }
  }
</style>
