<script lang="ts">
  import { registerMenuAction } from '$lib/nativeMenu'
  import { onMount, onDestroy, tick, untrack } from 'svelte'
  import Icon from '@iconify/svelte'
  // @ts-ignore - wailsjs bindings
  import { GetReaderIdentityEmails, GetIdentities, GetConversation, GetReadReceiptResponsePolicy, SendReadReceipt, IgnoreReadReceipt, ProcessSMIMEMessage, ProcessPGPMessage, FetchMessageBodyForAccount, PrintHTML, GetInlineAttachmentsForAccount, GetMessageAttachments } from '../../../../wailsjs/go/app/App'
  import { archiveAndMarkReadWithUndo, archiveWithUndo, moveWithUndo } from '$lib/actions/actingFolder'
  // @ts-ignore - wailsjs bindings
  import { MoveToInboxWithUndo, GetAccounts, CopyToFolder, MarkAsRead, MarkAsUnread, Star, Unstar, RemoveFromInboxWithUndo, TrashWithUndo, MarkAsSpamWithUndo, MarkAsNotSpamWithUndo, DeletePermanently, ResolveMailActionTarget, UndoOperation } from '../../../../wailsjs/go/app/App'
  // @ts-ignore - wailsjs path
  import { EventsOn } from '../../../../wailsjs/runtime/runtime'
  // @ts-ignore - wailsjs path
  import { message as messageModels, account, operations } from '../../../../wailsjs/go/models'
  import MessageSourceDialog from './MessageSourceDialog.svelte'
  import AttachmentList from './AttachmentList.svelte'
  import ConversationMessage from './ConversationMessage.svelte'
  import FindBox from './FindBox.svelte'
  import { messageFind } from './messageFind.svelte'
  import InlineReply from './InlineReply.svelte'
  import { reactionLayout } from './reactionLayout'
  import { bubbleLayout, readerSelf, senderAddress } from './bubbleLayout'
  import { fetchBodyOnce, withFetchedBodies } from './bodyFetch'
  import { buildPrintDocument, type PrintMessage, type PrintAttachment } from './printLayout'
  import { withReadablePrintColors } from './printColors'
  import { blockRemoteImages } from '$lib/utils/remoteImages'
  import { deduplicateMessages } from './deduplicateMessages'
  import { accountStore, isConfiguredAccountEmail } from '$lib/stores/accounts.svelte'
  import ReaderModeToggle from './ReaderModeToggle.svelte'
  import { canExtract } from './replyContent'
  import { openTimelineAtTarget, captureScrollAnchor, holdScrollAnchor } from './timelineScroll'
  import type { ReaderMode } from './readerMode'
  import { getReaderMode, setReaderMode } from '$lib/stores/uiState.svelte'
  import Avatar from '$lib/components/kit/Avatar.svelte'
  import ScheduledBubble from './ScheduledBubble.svelte'
  import { sendLaterBackend, type ScheduledThreadMessage } from '$lib/scheduledSendApi'
  import { toasts } from '$lib/stores/toast'
  // @ts-ignore - wailsjs bindings
  import { Calendar_DetectDateTimes, Calendar_CreateICSFromDetails } from '../../../../wailsjs/go/app/App'
  // @ts-ignore - wailsjs path
  import { backend as backendModels } from '../../../../wailsjs/go/models'
  import { setFocusedPane, isInputElement, isComposerOpen } from '$lib/stores/keyboard.svelte'
  import { ConfirmDialog } from '$lib/components/ui/confirm-dialog'
  import SnoozeButton from '$lib/components/common/SnoozeButton.svelte'
  import LaterQueueButton from '$lib/components/common/LaterQueueButton.svelte'
  import FilterDialog from '$lib/components/common/FilterDialog.svelte'
  import MessageContextMenu from '$lib/components/common/MessageContextMenu.svelte'
  import FolderPickerDialog from '$lib/components/common/FolderPickerDialog.svelte'
  import { withShortcut, ariaKeyshortcuts } from '$lib/keyboard/format'
  import { _ } from '$lib/i18n'
  import { isDialogGuardActive, onDialogGuardChange, dialogGuardOpen, dialogGuardClose } from '$lib/stores/dialogGuard'
  import { getShowViewerCircles, getDarkMailContent, getMarkAsReadDelay, getAlwaysLoadImages } from '$lib/stores/settings.svelte'
  import { isImageAllowedSync } from '$lib/stores/imageAllowlist.svelte'
  import { linkifyText } from '$lib/utils/emailLinks'
  import { getIsDarkActive } from '$lib/stores/theme.svelte'
  import { contactPhotos } from '$lib/stores/contactPhotos.svelte'
  import { PendingReadOnLeave } from './pendingReadOnLeave'
  import { preserveThreadMessageScope } from './threadScope'
  import { publishUndoOperationCompleted, publishUndoOperationCreated, rememberUnreadForUndo, setUnreadRestorer } from '../list/undoMutationEvents'
  import { runMessageMutation, runArchiveMutation } from '../list/mutationInFlight'
  import { messageAnimations } from '$lib/stores/messageAnimations.svelte'
  import { getThreadSnapshot, loadThread, setThreadSnapshot } from './threadSnapshotCache'

  setUnreadRestorer(ids => MarkAsUnread(ids))

  interface Props {
    nativeOwnsMailActions?: boolean
    threadId?: string | null
    folderId?: string | null
    folderType?: string | null
    accountId?: string | null
    onReplyStart?: () => void
    onReply?: (mode: 'reply' | 'reply-all' | 'forward', messageId: string, imagesLoaded?: boolean) => void
    onComposeToAddress?: (toAddress: string) => void
    /** Shows the mail with a person in the list; absent where there is no list. */
    onShowPerson?: (person: { email: string; name: string }) => void
    onEditDraft?: (draftId: string) => void
    onActionComplete?: (autoSelectNext?: boolean) => void
    isFocused?: boolean
    isFlashing?: boolean
    showBackButton?: boolean
    onBack?: () => void
    /** True while the mail viewer is actually visible, including responsive layouts. */
    isViewerVisible?: boolean
    /** Scroll position to restore after this conversation has rendered. */
    restoreScrollTop?: number
    /** Called before the viewer is destroyed so its workspace can restore its position. */
    onSaveScrollPosition?: (threadId: string, folderId: string, accountId: string, scrollTop: number) => void
    /** Defer automatic read changes while an unread-only list owns the selection. */
    deferMarkAsReadUntilLeave?: boolean
    // Focus mode (whole thread or single message takes full window)
    inFocusMode?: boolean
    focusModeKind?: 'thread' | 'message' | null
    focusedMessageIdInFocus?: string | null
    onToggleThreadFocus?: () => void
    onToggleMessageFocus?: (messageId: string) => void
  }


  let {
    nativeOwnsMailActions = false,
    threadId = null,
    folderId = null,
    folderType = null,
    accountId = null,
    onReply,
    onReplyStart,
    onComposeToAddress,
    onShowPerson,
    onEditDraft,
    onActionComplete,
    isFocused = false,
    isFlashing = false,
    showBackButton = false,
    onBack,
    isViewerVisible = true,
    restoreScrollTop,
    onSaveScrollPosition,
    deferMarkAsReadUntilLeave = false,
    inFocusMode = false,
    focusModeKind = null,
    focusedMessageIdInFocus = null,
    onToggleThreadFocus,
    onToggleMessageFocus,
  }: Props = $props()

  // Track which messages have had their remote images loaded by the user
  const messagesWithImagesLoaded = new Set<string>()
  // Belongs to the conversation it moves: the next one is open before the
  // server answers, and its buttons work.
  let movingThreadId = $state<string | null>(null)
  const moveMutationInFlight = $derived(!!movingThreadId && movingThreadId === threadId)

  // Decrypted attachment metadata
  interface DecryptedAttachment {
    filename: string
    contentType: string
    size: number
    isInline: boolean
    contentId: string
  }

  // S/MIME on-view processing result type
  interface SMIMEViewResult {
    bodyHtml: string
    bodyText: string
    smimeStatus: string
    smimeSignerEmail: string
    smimeSignerSubject: string
    smimeEncrypted: boolean
    inlineAttachments?: Record<string, string>
    attachments?: DecryptedAttachment[]
  }

  // PGP on-view processing result type
  interface PGPViewResult {
    bodyHtml: string
    bodyText: string
    pgpStatus: string
    pgpSignerEmail: string
    pgpSignerKeyId: string
    pgpEncrypted: boolean
    inlineAttachments?: Record<string, string>
    attachments?: DecryptedAttachment[]
  }

  // State
  let conversation = $state<messageModels.Conversation | null>(null)
  let inlineReplyTarget = $state<{
    threadId: string
    accountId: string
    messageId: string
    mode: 'reply' | 'reply-all'
    imagesLoaded: boolean
  } | null>(null)
  // Each HTML mail's edge colour: its bubble takes it, so the mail and its
  // frame read as one surface (owner 2026-12-13). Absent or '' = default tint.
  let mailBackgrounds = $state<Record<string, string>>({})
  function bubbleStyle(msgId: string, accent: string | undefined): string {
    const bg = mailBackgrounds[msgId]
    return `--bubble-accent: ${accent || 'var(--primary)'}` + (bg ? `; --bubble-fill: ${bg}` : '')
  }
  // Light or dark text for the bubble heading over a sampled colour.
  function isLightColor(color: string | undefined): boolean {
    const m = color?.match(/rgba?\(\s*(\d+)[,\s]+(\d+)[,\s]+(\d+)/)
    if (!m) return false
    const [r, g, b] = m.slice(1, 4).map(v => { const c = Number(v) / 255; return c <= 0.04045 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4 })
    return 0.2126 * r + 0.7152 * g + 0.0722 * b > 0.4
  }
  // Per-message EmailBody refs, used to pull each rendered body for printing.
  let emailBodyRefs = $state<Record<string, { getPrintableHtml(): Promise<string> }>>({})
  let loading = $state(false)
  let error = $state<string | null>(null)

  // Folder-picker state for moving/copying the open conversation from the
  // keyboard (`v` / Alt+M / Alt+C) while the viewer is focused.
  let accounts = $state<account.Account[]>([])
  let accountsLoaded = $state(false)
  let accountsLoading = $state(false)
  let showFolderPicker = $state(false)
  let folderPickerMode = $state<'move' | 'copy'>('move')

  // Keep the folder-picker dialog behind the modal guard so its keys are not
  // swallowed by the global mail handler while it is open.
  $effect(() => {
    if (showFolderPicker) {
      dialogGuardOpen()
      return () => dialogGuardClose()
    }
  })

  async function resolveDisplayedMessageTarget(messageIds: string[]): Promise<string[]> {
    if (!messageIds.length) return []
    messageIds = messageIds.filter((id) => conversation?.messages?.find((item) => item.id === id)?.matched !== false)
    if (!messageIds.length) return []
    const owningAccountId = accountId || conversation?.messages?.[0]?.accountId
    if (!owningAccountId) throw new Error('Cannot validate a message action without its account')
    const displayedIds = new Set(conversation?.messages?.map((item) => item.id) ?? [])
    if (messageIds.some((id) => !displayedIds.has(id))) {
      throw new Error('Message action target is no longer in the displayed conversation')
    }
    return ResolveMailActionTarget(operations.Target.createFrom({
      kind: 'matched_messages',
      messages: messageIds.map((messageId) => ({ accountId: owningAccountId, messageId })),
    }))
  }

  async function loadAccounts() {
    if (accountsLoaded || accountsLoading) return
    accountsLoading = true
    try {
      const result = await GetAccounts()
      accounts = result || []
      accountsLoaded = true
    } catch (err) {
      console.error('Failed to load accounts:', err)
    } finally {
      accountsLoading = false
    }
  }

  // Open the move/copy folder picker for the open conversation. Used by the
  // viewer-focused `v` / Alt+M / Alt+C shortcuts routed from App.svelte.
  let showFilterDialog = $state(false)
  let filterMessageId = $state('')
  export function openCreateFilter() {
    filterMessageId = getTargetMessageId() || ''
    if (filterMessageId) showFilterDialog = true
  }

  export function toggleFolderPicker(mode: 'move' | 'copy') {
    if (showFolderPicker && folderPickerMode === mode) {
      showFolderPicker = false
      return
    }
    if (showFolderPicker) {
      folderPickerMode = mode
      return
    }
    loadAccounts()
    folderPickerMode = mode
    showFolderPicker = true
  }

  async function handleFolderSelected(destFolderId: string, _folderName: string, _destAccountId: string) {
    showFolderPicker = false
    if (!conversation?.messages) return
    let messageIds = conversation.messages.map((m) => m.id)
    try {
      messageIds = await resolveDisplayedMessageTarget(messageIds)
      if (folderPickerMode === 'move') {
        messageAnimations.startRemoval(messageIds, 'move')
        await runMessageMutation(messageIds, async () => {
          movingThreadId = threadId
          try {
            const result = await moveWithUndo(messageIds, destFolderId)
            if (result.coalesced) return
            publishUndoOperationCreated(result.operationId, messageIds, 'move-to-folder')
            showUndoableSuccess($_('toast.movedTo', { values: { folder: _folderName } }), result.operationId)
            onActionComplete?.(true)
          } finally {
            movingThreadId = null
            messageAnimations.settleRemoval(messageIds)
          }
        })
      } else {
        await runMessageMutation(messageIds, async () => {
          await CopyToFolder(messageIds, destFolderId)
          toasts.success($_('toast.copyingTo', { values: { folder: _folderName } }))
        })
      }
    } catch (err) {
      messageAnimations.finishRemoval(messageIds)
      console.error('Move failed:', err)
      toasts.error(`${$_('toast.failedToMove')}: ${String(err)}`)
    }
  }

  // S/MIME on-view processing results per message
  let smimeResults = $state<Record<string, SMIMEViewResult>>({})
  let smimeLoading = $state<Set<string>>(new Set())

  // PGP on-view processing results per message
  let pgpResults = $state<Record<string, PGPViewResult>>({})
  let pgpLoading = $state<Set<string>>(new Set())

  // Track which messages are expanded (unread messages auto-expand)
  let expandedMessages = $state<Set<string>>(new Set())

  // Date/time mentions recognized for the "Add to Calendar" handoff, deduped
  // across the conversation's messages and rendered as chips under the subject.
  type CalendarChip = backendModels.DateTimeMention & { formatted: string }
  let calendarMentions = $state<CalendarChip[]>([])

  // Per-message override for the dark-mail-content filter. Runtime-only,
  // resets when the conversation changes. Truthy value = user explicitly
  // disabled the filter for this message.
  let darkMailOverrides = $state<Record<string, boolean>>({})

  // The message list already retrieves local contact photos in batches. Do the
  // same in the reader so a saved/synced profile photo does not disappear as
  // soon as its conversation is opened.
  $effect(() => {
    const messages = conversation?.messages ?? []
    const emails = messages.map(item => item.fromEmail).filter((email): email is string => !!email)
    if (emails.length) void contactPhotos.ensure(emails)
  })

  function shouldDarkenMessage(msgId: string): boolean {
    if (!getDarkMailContent()) return false
    if (!getIsDarkActive()) return false
    return !darkMailOverrides[msgId]
  }

  function toggleDarkMailOverride(msgId: string) {
    darkMailOverrides = { ...darkMailOverrides, [msgId]: !darkMailOverrides[msgId] }
  }

  // Track focused message for keyboard deletion
  let focusedMessageId = $state<string | null>(null)

  // Read receipt policy and tracking
  let readReceiptPolicy = $state<'never' | 'ask' | 'always'>('ask')
  let handledReadReceipts = $state<Set<string>>(new Set()) // Track locally handled receipts
  let sendingReadReceipt = $state<Set<string>>(new Set()) // Track in-flight sends

  // Delete confirmation state
  let showDeleteConfirm = $state(false)

  // Messages that were unread when this conversation was first displayed.
  // They are marked read either immediately, after a delay, or when leaving the viewer.
  const pendingReadOnLeave = new PendingReadOnLeave()
  let markAsReadTimer: ReturnType<typeof setTimeout> | null = null

  function clearMarkAsReadTimer() {
    if (markAsReadTimer) {
      clearTimeout(markAsReadTimer)
      markAsReadTimer = null
    }
  }

  function markCurrentPendingAsRead() {
    clearMarkAsReadTimer()
    const messageIds = pendingReadOnLeave.take()
    if (!messageIds.length) return
    MarkAsRead(messageIds).catch(err => {
      console.error('Failed to mark messages as read:', err)
    })
  }

  function scheduleMarkAsRead() {
    clearMarkAsReadTimer()
    if (deferMarkAsReadUntilLeave) return
    const delay = getMarkAsReadDelay()
    if (delay === 0) {
      markCurrentPendingAsRead()
    } else if (delay > 0) {
      markAsReadTimer = setTimeout(() => {
        markAsReadTimer = null
        markCurrentPendingAsRead()
      }, delay)
    }
    // delay === -2: handled by finalizeReadOnLeave on leave
    // delay === -1: manual only, never auto-mark
  }

  function handleReadOnLeave() {
    clearMarkAsReadTimer()
    const delay = getMarkAsReadDelay()
    if (!handedOverToTab && (deferMarkAsReadUntilLeave || delay === -2)) {
      finalizeReadOnLeave()
    } else {
      pendingReadOnLeave.clear()
    }
  }

  /** The same thread goes on in a tab, so nobody has left it: the tab's viewer
   * marks it read when the user leaves that. */
  let handedOverToTab = false
  export function handOverToTab() {
    handedOverToTab = true
  }

  export function prepareForSuspend() {
    handleReadOnLeave()
  }

  // Debounce timer for refreshConversation (coalesces rapid sync events)
  let refreshTimer: ReturnType<typeof setTimeout> | null = null
  let pendingRefresh: { tid: string; fid: string } | null = null
  let stopDialogGuardListener: (() => void) | null = null

  // Event listener cleanup functions
  let cleanupFunctions: (() => void)[] = []

  // Load settings and set up event listeners on mount
  onMount(async () => {
    GetReaderIdentityEmails().then(emails => {
      ownEmails = new Set((emails || []).map(senderAddress).filter(Boolean))
    }).catch(error => console.warn('[viewer] sender identities unavailable', error))
    try {
      const policy = await GetReadReceiptResponsePolicy()
      readReceiptPolicy = policy as 'never' | 'ask' | 'always'
    } catch (err) {
      console.error('Failed to load settings:', err)
    }

    // Listen for message changes from backend
    cleanupFunctions.push(
      EventsOn('messages:readChanged', (data: { messageIds: string[], isRead: boolean }) => {
        if (!conversation?.messages?.some(m => data.messageIds.includes(m.id))) return
        // A manual or external state change wins over an old snapshot. This
        // includes explicit Mark as unread while the viewer stays open.
        pendingReadOnLeave.cancel(data.messageIds)
        if (!data.isRead) clearMarkAsReadTimer()
        const changed = new Set(data.messageIds)
        for (const message of conversation.messages) {
          if (changed.has(message.id)) message.isRead = data.isRead
        }
        conversation = conversation
      })
    )

    cleanupFunctions.push(
      EventsOn('scheduled:changed', () => void loadScheduledReplies()),
      EventsOn('messages:moved', (data: { messageIds: string[], destFolderId: string }) => {
        if (!conversation?.messages?.some(m => data.messageIds.includes(m.id))) return
        // A destructive/move action owns these messages. Leaving the viewer
        // must not launch a second MarkAsRead mutation against temporary UIDs.
        pendingReadOnLeave.cancel(data.messageIds)

        const movedCount = conversation.messages.filter(m => data.messageIds.includes(m.id)).length
        const remainingCount = conversation.messages.length - movedCount

        if (remainingCount === 0) {
          // The mutation Promise owns auto-selection. The backend event only
          // invalidates the viewer, preventing event + Promise double-complete.
          dismissConversation(false)
          return
        }
        // Some messages remain — reload conversation
        if (threadId && folderId) {
          loadConversation(threadId, folderId)
        }
      })
    )

    cleanupFunctions.push(
      EventsOn('messages:deleted', async (messageIds: string[]) => {
        if (conversation?.messages?.some(m => messageIds.includes(m.id))) {
          pendingReadOnLeave.cancel(messageIds)
          // Check how many messages were deleted
          const deletedCount = conversation.messages.filter(m => messageIds.includes(m.id)).length
          const remainingCount = conversation.messages.length - deletedCount

          if (remainingCount === 0) {
            // The mutation Promise owns auto-selection (same rule as moved).
            dismissConversation(false)
          } else {
            // Some messages remain - reload conversation
            if (threadId && folderId) {
              await loadConversation(threadId, folderId)
            }
          }
        }
      })
    )

    // Targeted undo updates the list through normal message events. Do not
    // reload here: an undo of a previously viewed conversation must not steal
    // focus from the conversation currently open in the viewer.

    cleanupFunctions.push(
      EventsOn('messages:updated', (data: { accountId: string; folderId: string }) => {
        if (threadId && folderId && accountId && data.accountId === accountId && data.folderId === folderId) {
          scheduleRefresh(threadId, folderId)
        }
      })
    )

    cleanupFunctions.push(
      EventsOn('folder:synced', (data: { accountId: string; folderId: string }) => {
        if (threadId && folderId && accountId && data.accountId === accountId && data.folderId === folderId) {
          // If conversation hasn't loaded yet or errored, do a full load
          if (!conversation || error) {
            loadConversation(threadId, folderId)
            return
          }
          // Otherwise, smart refresh: only update DOM if messages actually changed.
          scheduleRefresh(threadId, folderId)
        }
      })
    )

    cleanupFunctions.push(
      EventsOn('sent:synced', (data: { accountId: string }) => {
        if (threadId && folderId && accountId && data.accountId === accountId) {
          scheduleRefresh(threadId, folderId)
        }
      })
    )

    // Keyboard handler for message navigation and deletion
    const handleKeyDown = (e: KeyboardEvent) => {
      // Only handle if viewer pane is focused
      if (!isFocused) return
      // A dialog over the reader (settings, filters) owns its own keys:
      // without this, Tab stopped moving between its fields.
      if (e.target instanceof Element && e.target.closest('[role="dialog"], [role="alertdialog"]')) return

      // Handle Tab for message navigation. preventDefault is called only when
      // we actually navigate, so at the first/last boundary native Tab passes
      // through and the user can leave the viewer normally.
      if (e.key === 'Tab' && conversation?.messages) {
        const messageIds = visibleMessages.map(m => m.id)
        const currentIndex = focusedMessageId ? messageIds.indexOf(focusedMessageId) : -1

        if (e.shiftKey) {
          if (currentIndex > 0) {
            e.preventDefault()
            focusedMessageId = messageIds[currentIndex - 1]
            ;(document.querySelector(`[data-message-id="${focusedMessageId}"]`) as HTMLElement)?.focus()
          }
          // currentIndex <= 0: let native Shift+Tab navigate out of the viewer
          return
        }

        if (currentIndex >= 0 && currentIndex < messageIds.length - 1) {
          e.preventDefault()
          focusedMessageId = messageIds[currentIndex + 1]
          ;(document.querySelector(`[data-message-id="${focusedMessageId}"]`) as HTMLElement)?.focus()
          return
        }
        if (currentIndex === -1 && messageIds.length > 0) {
          e.preventDefault()
          focusedMessageId = messageIds[0]
          ;(document.querySelector(`[data-message-id="${focusedMessageId}"]`) as HTMLElement)?.focus()
        }
        // At last message (currentIndex === messageIds.length - 1): let native Tab navigate out
        return
      }

      // Handle delete for focused message. Guard against the composer-mount
      // focus race (a keystroke fired between Reply click and TipTap focus)
      // and against any input/contenteditable having focus.
      if (focusedMessageId && (e.key === 'Delete' || e.key === 'Backspace')) {
        if (isComposerOpen()) return
        if (isInputElement(e.target) || isInputElement(document.activeElement)) return
        e.preventDefault()
        handleDeleteFocusedMessage()
      }
    }

    window.addEventListener('keydown', handleKeyDown)
    cleanupFunctions.push(() => {
      window.removeEventListener('keydown', handleKeyDown)
    })

    // Flush deferred refreshes as soon as the last blocking dialog closes.
    stopDialogGuardListener = onDialogGuardChange(active => {
      if (!active && pendingRefresh) {
        const { tid, fid } = pendingRefresh
        pendingRefresh = null
        scheduleRefresh(tid, fid)
      }
    })
  })

  onDestroy(() => {
    // Inactive workspace tabs explicitly unmount their viewer to release the
    // rendered message bodies. Treat that as leaving the message, but do not
    // mutate read state when the whole app is simply shutting down.
    if (!isViewerVisible) handleReadOnLeave()
    if (threadId && folderId && accountId) {
      onSaveScrollPosition?.(threadId, folderId, accountId, contentContainerRef?.scrollTop ?? 0)
    }
    // Ignore any body, signature, or security work that completes after this
    // viewer is released; also drop the local conversation references now.
    viewGeneration++
    conversation = null
    emailBodyRefs = {}
    // Do not issue an asynchronous read-state mutation during process shutdown.
    // Normal navigation finalizes the snapshot before this component unmounts.
    clearMarkAsReadTimer()
    pendingReadOnLeave.clear()
    if (refreshTimer) {
      clearTimeout(refreshTimer)
      refreshTimer = null
    }
    stopDialogGuardListener?.()
    // Clean up all event listeners
    cleanupFunctions.forEach(cleanup => cleanup())
  })

  let viewGeneration = 0

  // Snapshots are shared across viewer mounts and bounded by count and size so
  // tab switches stay fast without retaining every opened thread indefinitely.

  let loadedThread = ''

  // Load conversation when threadId changes
  $effect(() => {
    // Props have already changed by the time this effect runs, so finalizing
    // here cannot reorder the list before the next conversation is selected.
    // Loading the same thread again is not leaving it.
    const targetAccountId = accountId
    const nextThread = JSON.stringify([targetAccountId, folderId, threadId])
    if (nextThread !== loadedThread) untrack(handleReadOnLeave)
    loadedThread = nextThread
    viewGeneration++

    // Check if we have a recent snapshot for instant display
    const cached = threadId && folderId ? getThreadSnapshot(targetAccountId, folderId, threadId) : null
    if (cached) {
      conversation = withFetchedConversation(cached)
      // Auto-expand unread messages and the last message from cache
      if (cached.messages) {
        const newExpanded = new Set<string>()
        const cachedReaderMessages = untrack(() => readerMessages)
        cachedReaderMessages.forEach((m, i) => {
          if (!m.isRead || i === cachedReaderMessages.length - 1) {
            newExpanded.add(m.id)
          }
        })
        expandedMessages = newExpanded
      }
    } else {
      conversation = null
    }

    smimeResults = {}
    pgpResults = {}
    smimeLoading = new Set()
    pgpLoading = new Set()
    emailBodyRefs = {}
    pendingRefresh = null
    // Clear pending refresh timer on any threadId change (full load supersedes refresh)
    if (refreshTimer) {
      clearTimeout(refreshTimer)
      refreshTimer = null
    }
    messagesWithImagesLoaded.clear()
    darkMailOverrides = {}
    // Reset focused message on thread change so opening a thread starts fresh.
    // Same-thread refreshes (handled via scheduleRefresh) preserve focus.
    focusedMessageId = null
    revealedReactions = new Set()

    if (threadId && folderId) {
      loadConversation(threadId, folderId, !!cached)
    }

    if (!threadId || !folderId) {
      conversation = null
      expandedMessages = new Set()
    }
  })

  $effect(() => {
    if (!isViewerVisible) {
      handleReadOnLeave()
      return
    }
    handedOverToTab = false
    // A hidden embedded reader stays mounted to retain its inline draft.
    // Resume read policy when it becomes visible without reloading the thread.
    untrack(() => {
      if (!conversation?.messages) return
      pendingReadOnLeave.capture(conversation.messages)
      scheduleMarkAsRead()
    })
  })

  let wasDeferringReadForUnreadView = false
  $effect(() => {
    const shouldDefer = deferMarkAsReadUntilLeave
    if (wasDeferringReadForUnreadView && !shouldDefer) handleReadOnLeave()
    wasDeferringReadForUnreadView = shouldDefer
  })

  // Debounced refresh: coalesces rapid sync events (e.g. folder:synced + messages:updated)
  // into a single refreshConversation call, reducing Wails bridge pressure.
  // Defers if a dialog guard is active (e.g. folder picker open).
  function scheduleRefresh(tid: string, fid: string) {
    if (isDialogGuardActive()) {
      pendingRefresh = { tid, fid }
      return
    }
    if (refreshTimer) clearTimeout(refreshTimer)
    refreshTimer = setTimeout(() => {
      refreshTimer = null
      refreshConversation(tid, fid)
    }, 300)
  }

  // Lightweight refresh: fetches the conversation but only updates the DOM
  // if something actually changed (new messages, different count, etc.).
  // This avoids the visible flash/re-render when a sync completes with no changes.
  async function refreshConversation(tid: string, fid: string) {
    const generation = viewGeneration
    try {
      const updated = await GetConversation(tid, fid)

      // Stale guard: user navigated away while we were fetching
      if (threadId !== tid || folderId !== fid || generation !== viewGeneration) return

      if (!updated?.messages || updated.messages.length === 0) {
        dismissConversation(true)
        return
      }
      if (!conversation?.messages) return

      // Compare message count and latest message ID to detect actual changes
      if (updated.messages.length === conversation.messages.length) {
        const currentLatestId = conversation.messages[conversation.messages.length - 1]?.id
        const updatedLatestId = updated.messages[updated.messages.length - 1]?.id
        if (currentLatestId === updatedLatestId) return
      }

      // Something changed — update conversation, preserving scroll position
      const scrollTop = contentContainerRef?.scrollTop ?? 0
      conversation = withFetchedConversation(updated)

      // Expand any new unread messages
      if (conversation.messages) {
        const newExpanded = new Set(expandedMessages)
        readerMessages.forEach((m, i) => {
          if (!m.isRead || i === readerMessages.length - 1) {
            newExpanded.add(m.id)
          }
        })
        expandedMessages = newExpanded
        processSMIMEMessages(conversation.messages)
        processPGPMessages(conversation.messages)
        void fetchUnfetchedBodies(readerMessages)
      }

      await tick()
      if (contentContainerRef) {
        contentContainerRef.scrollTop = scrollTop
      }
    } catch (err) {
      console.error('Failed to refresh conversation:', err)
    }
  }

  async function loadConversation(tid: string, fid: string, wasCached = false) {
    const generation = viewGeneration
    if (!wasCached) loading = true
    error = null

    try {
      // A copy on screen is checked against the helper; without one, a load
      // that began when the row was pointed at is joined.
      const result = wasCached ? await GetConversation(tid, fid) : await loadThread(accountId, fid, tid, () => GetConversation(tid, fid))

      // Stale guard: user navigated away while we were fetching
      if (threadId !== tid || folderId !== fid || generation !== viewGeneration) return

      if (wasCached && result) {
        setThreadSnapshot(accountId, fid, tid, result)
      }

      conversation = withFetchedConversation(result)

      // Auto-expand unread messages and the last message
      if (conversation?.messages) {
        const newExpanded = new Set<string>()
        readerMessages.forEach((m, i) => {
          // Expand if unread or if it's the last message
          if (!m.isRead || i === readerMessages.length - 1) {
            newExpanded.add(m.id)
          }
        })
        expandedMessages = newExpanded

        // Process S/MIME messages on-view
        processSMIMEMessages(conversation.messages)

        // Process PGP messages on-view
        processPGPMessages(conversation.messages)

        // Fetch bodies for messages that don't have them yet (on-demand)
        fetchUnfetchedBodies(readerMessages)
      }
    } catch (err) {
      console.error('Failed to load conversation:', err)
      if (generation === viewGeneration && !conversation) error = $_('viewer.failedToLoad')
      // The cached copy stays on screen; its missing bodies still need downloading.
      if (generation === viewGeneration && conversation) void fetchUnfetchedBodies(readerMessages)
    } finally {
      // A newer load owns the loading state; leave it alone.
      if (generation === viewGeneration) {
        loading = false
        // Open at the first unread message, else the newest, keeping a peek of
        // the message before it so the thread still reads as a thread.
        await tick()
        if (contentContainerRef) {
          if (restoreScrollTop !== undefined) {
            contentContainerRef.scrollTop = restoreScrollTop
          } else {
            const isCurrent = () => generation === viewGeneration && threadId === tid && folderId === fid
            if (!applyReveal(isCurrent)) openTimelineAtTarget(contentContainerRef, readerMessages, isCurrent)
          }
        }
        // Capture only after the conversation is actually rendered and still
        // visible. A restored selection that is replaced during startup never
        // becomes a pending read operation merely because it mounted briefly.
        if (threadId === tid && folderId === fid && isViewerVisible && conversation?.messages) {
          pendingReadOnLeave.capture(conversation.messages)
          scheduleMarkAsRead()
        }
      }
    }
  }

  let ownEmails = $state<Set<string>>(new Set())
  let expandedHeaders = $state<Set<string>>(new Set())
  function toggleHeader(messageId: string) {
    const next = new Set(expandedHeaders)
    if (!next.delete(messageId)) next.add(messageId)
    expandedHeaders = next
  }
  function toggleCard(messageId: string) {
    if (readerMode === 'conversation') toggleHeader(messageId)
    else toggleMessage(messageId)
  }

  const readerMode = $derived(getReaderMode())

  /**
   * Switches how bodies are drawn without changing the thread, the selected
   * message or what the reader is looking at: the card nearest the top keeps its
   * place while the bodies around it change height.
   */
  async function switchReaderMode(next: ReaderMode) {
    if (next === readerMode) return
    const container = contentContainerRef
    const ids = conversation?.messages?.map((m) => m.id) ?? []
    const anchor = container ? captureScrollAnchor(container, ids) : null
    const tid = threadId
    const fid = folderId
    setReaderMode(next)
    await tick()
    void fetchUnfetchedBodies(readerMessages)
    if (!container || !anchor) return
    holdScrollAnchor(container, anchor, () => threadId === tid && folderId === fid)
  }

  /** Dismiss the current conversation from the viewer.
   *  Finalizes the captured unread set, clears the conversation state,
   *  and optionally tells the message list to auto-select the next item. */
  function dismissConversation(autoSelectNext: boolean) {
    viewGeneration++
    pendingRefresh = null
    if (refreshTimer) {
      clearTimeout(refreshTimer)
      refreshTimer = null
    }
    handleReadOnLeave()
    conversation = null
    if (autoSelectNext) {
      onActionComplete?.(true)
    }
  }

  // Process S/MIME messages on-view (verify/decrypt fresh each time)
  // Fetch bodies on-demand for messages that don't have them yet
  let bodyFetchErrors = $state<Record<string, string>>({})

  function withFetchedConversation<T extends messageModels.Conversation | null>(value: T): T {
    const current = value?.messages
    if (!value || !current) return value
    const messages = withFetchedBodies(current)
    return (messages.some((m, i) => m !== current[i]) ? { ...value, messages } : value) as T
  }

  async function fetchUnfetchedBodies(messages: messageModels.Message[]) {
    const generation = viewGeneration
    let refreshedConversation = false
    const displayedIds = new Set(readerMessages.map(message => message.id))
    // Newest first, because the thread opens at its newest message, and a few at
    // a time so one slow download does not hold up the rest.
    const atOnce = 3
    const queue = messages.filter(message => displayedIds.has(message.id)).reverse()
    const fetchBody = async (msg: messageModels.Message) => {
      if ((msg as any).bodyFetched === false && !msg.bodyHtml && !msg.bodyText) {
        bodyFetchErrors = { ...bodyFetchErrors, [msg.id]: '' }
        try {
          const updated = await fetchBodyOnce(msg.accountId, msg.id, () => FetchMessageBodyForAccount(msg.accountId, msg.id))
          // Apply even if the conversation reloaded meanwhile: the body is the
          // same, and dropping it left the loading spinner up until the next
          // full reload. A different conversation simply has no such message.
          if (conversation?.messages) {
            const idx = conversation.messages.findIndex(m => m.id === msg.id)
            if (idx >= 0 && updated) {
              conversation.messages[idx] = preserveThreadMessageScope(msg, updated)
              conversation = conversation // trigger reactivity
              refreshedConversation = true
            }
          }
        } catch (err) {
          if (!conversation?.messages?.some(m => m.id === msg.id)) return
          console.error('Failed to fetch body for message:', msg.id, err)
          // Rate limits, network failures and authorization errors do not mean
          // this message was deleted. Keep its header and offer an explicit retry.
          bodyFetchErrors = { ...bodyFetchErrors, [msg.id]: String(err) }
        }
      }
    }
    await Promise.all(Array.from({ length: atOnce }, async () => {
      for (let next = queue.shift(); next && generation === viewGeneration; next = queue.shift()) await fetchBody(next)
    }))
    if (refreshedConversation && generation === viewGeneration && conversation && threadId && folderId) {
      setThreadSnapshot(accountId, folderId, threadId, conversation)
    }
  }

  function processSMIMEMessages(messages: messageModels.Message[]) {
    const generation = viewGeneration
    // Clear previous results
    smimeResults = {}
    smimeLoading = new Set()

    for (const msg of messages) {
      if (!msg.hasSMIME) continue
      smimeLoading = new Set([...smimeLoading, msg.id])

      ProcessSMIMEMessage(msg.cachedBodySourceId || msg.id).then(result => {
        if (generation !== viewGeneration) return
        smimeResults = { ...smimeResults, [msg.id]: result }
        const next = new Set(smimeLoading)
        next.delete(msg.id)
        smimeLoading = next
      }).catch(err => {
        if (generation !== viewGeneration) return
        console.error('Failed to process S/MIME message:', msg.id, err)
        const next = new Set(smimeLoading)
        next.delete(msg.id)
        smimeLoading = next
      })
    }
  }

  // Process PGP messages on-view (verify/decrypt fresh each time)
  function processPGPMessages(messages: messageModels.Message[]) {
    const generation = viewGeneration
    pgpResults = {}
    pgpLoading = new Set()

    for (const msg of messages) {
      if (!msg.hasPGP) continue
      pgpLoading = new Set([...pgpLoading, msg.id])

      ProcessPGPMessage(msg.cachedBodySourceId || msg.id).then(result => {
        if (generation !== viewGeneration) return
        pgpResults = { ...pgpResults, [msg.id]: result }
        const next = new Set(pgpLoading)
        next.delete(msg.id)
        pgpLoading = next
      }).catch(err => {
        if (generation !== viewGeneration) return
        console.error('Failed to process PGP message:', msg.id, err)
        const next = new Set(pgpLoading)
        next.delete(msg.id)
        pgpLoading = next
      })
    }
  }

  function finalizeReadOnLeave() {
    const messageIds = pendingReadOnLeave.take()
    if (!messageIds.length) return
    // This lifecycle write deliberately does not use the reject-on-conflict
    // interaction guard: take() is single-consumer, and dropping the write
    // while a non-destructive action (such as Star) is active would violate
    // read-on-leave. Move/delete paths cancel the pending IDs before this runs.
    MarkAsRead(messageIds).catch(err => {
      console.error('Failed to mark messages as read after leaving conversation:', err)
    })
  }

  function toggleMessage(messageId: string) {
    const newSet = new Set(expandedMessages)
    const wasExpanded = newSet.has(messageId)

    if (wasExpanded) {
      newSet.delete(messageId)
    } else {
      newSet.add(messageId)

      // Check for auto-send read receipt on expand
      if (readReceiptPolicy === 'always' && conversation?.messages) {
        const msg = conversation.messages.find(m => m.id === messageId)
        if (msg) {
          handleMessageExpanded(msg)
        }
      }
    }
    expandedMessages = newSet
  }

  function expandAll() {
    if (conversation?.messages) {
      expandedMessages = new Set(readerMessages.map(m => m.id))
    }
  }

  function collapseAll() {
    // Keep only the last message expanded
    if (readerMessages.length > 0) {
      expandedMessages = new Set([readerMessages[readerMessages.length - 1].id])
    }
  }

  function formatDate(dateStr: any): string {
    const date = new Date(dateStr)
    return $_('viewer.dateAtTime', { values: { date: date.toLocaleDateString(), time: date.toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' }) } })
  }

  // Compact date and time for the avatar rail: "9.12. 08.00".
  function formatShortDate(dateStr: any): string {
    const date = new Date(dateStr)
    return `${date.toLocaleDateString([], { day: 'numeric', month: 'numeric' })} ${date.toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' })}`
  }

  // Parse recipient list (JSON array format from backend)
  function parseRecipients(recipientStr: string | undefined): Array<{ name: string; email: string }> {
    if (!recipientStr) return []
    try {
      const parsed = JSON.parse(recipientStr)
      if (Array.isArray(parsed)) {
        return parsed.map((r: any) => ({
          name: r.name || '',
          email: r.email || ''
        }))
      }
      return []
    } catch {
      return []
    }
  }

  // Get the last message ID in the conversation (for reply actions)
  // Exported for keyboard shortcut use from App.svelte
  export function hasFocusedMessage(): boolean {
    return focusedMessageId !== null
  }

  export function getFocusedMessageId(): string | null {
    return focusedMessageId
  }

  export function selectAllText() {
    const targetId = focusedMessageId ?? getLastMessageId()
    if (!targetId || !expandedMessages.has(targetId)) return
    const messageEl = document.querySelector(`[data-message-id="${targetId}"]`)
    if (!messageEl) return
    const iframe = messageEl.querySelector('iframe') as HTMLIFrameElement | null
    if (!iframe?.contentWindow) return
    iframe.contentWindow.postMessage({ type: 'select-all' }, '*')
  }

  export function getLastMessageId(): string | null {
    return readerMessages[readerMessages.length - 1]?.id || null
  }

  // Re-fetch conversation to pick up flag changes (star, read) from external actions
  // Runs after every list action, including ones on other rows. It copies
  // flags onto the messages already shown and never swaps the conversation:
  // a swap dropped bodies fetched on demand (the pane fell back to
  // "Downloading message content" and redrew while the owner was reading).
  const FLAG_FIELDS = ['isRead', 'isStarred', 'isAnswered', 'isForwarded', 'isDraft', 'isDeleted'] as const
  export async function refreshFlags() {
    if (!threadId || !folderId) return
    const tid = threadId, fid = folderId, generation = viewGeneration
    try {
      const updated = await GetConversation(tid, fid)
      if (threadId !== tid || folderId !== fid || generation !== viewGeneration || !conversation?.messages) return
      const fresh = new Map((updated?.messages ?? []).map(message => [message.id, message]))
      const sameMessages = conversation.messages.length === fresh.size && conversation.messages.every(message => fresh.has(message.id))
      if (!sameMessages) {
        scheduleRefresh(tid, fid)
        return
      }
      for (const message of conversation.messages) {
        const next = fresh.get(message.id)!
        for (const field of FLAG_FIELDS) if (message[field] !== next[field]) message[field] = next[field]
      }
    } catch {
      // Silent — flag refresh is best-effort
    }
  }

  // Get the target message ID for actions:
  // Use focused message if one is focused, otherwise fall back to last message
  function getTargetMessageId(): string | null {
    return focusedMessageId ?? getLastMessageId()
  }

  // Archive/Done actions fired in a short burst share one visual toast.
  // Each backend move remains an independent undo command; this only groups
  // their presentation so rapid triage doesn't flood the screen with cards.
  const ARCHIVE_TOAST_BATCH_MS = 1800

  const archiveUndoOperations = new Map<string, string[]>()
  const undoInFlight = new Set<string>()
  const archiveToastCleanupTimers =
    new Map<string, ReturnType<typeof setTimeout>>()

  let activeArchiveToastId: string | null = null
  let activeArchiveToastAt = 0

  function scheduleArchiveToastCleanup(toastId: string) {
    const existing = archiveToastCleanupTimers.get(toastId)
    if (existing) clearTimeout(existing)

    archiveToastCleanupTimers.set(
      toastId,
      setTimeout(() => {
        archiveUndoOperations.delete(toastId)
        archiveToastCleanupTimers.delete(toastId)

        if (activeArchiveToastId === toastId) {
          activeArchiveToastId = null
          activeArchiveToastAt = 0
        }
      }, 10000)
    )
  }

  function clearArchiveToastTracking(toastId: string) {
    archiveUndoOperations.delete(toastId)

    const timer = archiveToastCleanupTimers.get(toastId)
    if (timer) {
      clearTimeout(timer)
      archiveToastCleanupTimers.delete(toastId)
    }

    if (activeArchiveToastId === toastId) {
      activeArchiveToastId = null
      activeArchiveToastAt = 0
    }
  }

  function showArchiveUndoToast(operationID: string) {
    if (!operationID) {
      toasts.success($_('toast.conversationArchived'))
      return
    }
    const now = Date.now()
    const baseMessage = $_('toast.conversationArchived')

    if (
      activeArchiveToastId &&
      archiveUndoOperations.has(activeArchiveToastId) &&
      now - activeArchiveToastAt <= ARCHIVE_TOAST_BATCH_MS
    ) {
      const toastId = activeArchiveToastId
      const operations = archiveUndoOperations.get(toastId) ?? []
      operations.push(operationID)
      const count = operations.length

      archiveUndoOperations.set(toastId, operations)
      activeArchiveToastAt = now

      toasts.replace(
        toastId,
        {
          message: `${baseMessage} (${count})`,
          type: 'success',
          actions: [
            {
              label: $_('common.undo'),
              onClick: () => handleArchiveBatchUndo(toastId)
            }
          ],
          duration: 8000
        })

      scheduleArchiveToastCleanup(toastId)
      return
    }

    let toastId = ''

    toastId = toasts.success(baseMessage, [
      {
        label: $_('common.undo'),
        onClick: () => handleArchiveBatchUndo(toastId)
      }
    ])

    archiveUndoOperations.set(toastId, [operationID])
    activeArchiveToastId = toastId
    activeArchiveToastAt = now
    scheduleArchiveToastCleanup(toastId)
  }

  async function handleArchiveBatchUndo(toastId: string) {
    const operations = archiveUndoOperations.get(toastId) ?? []

    // This burst is closed as soon as Undo is clicked. Any subsequent Done
    // starts a fresh toast instead of joining an Undo already in progress.
    clearArchiveToastTracking(toastId)

    // Reuse the card that the user clicked and remove its button while the
    // backend waits for pending IMAP reconciliation.
    toasts.replace(
      toastId,
      {
        message: 'Undoing...',
        actions: [],
        duration: 20000
      })

    if (operations.length === 0 || undoInFlight.has(toastId)) return
    undoInFlight.add(toastId)
    let description = ''
    let completed = 0

    try {
      for (const operationID of [...operations].reverse()) {
        description = await UndoOperation(operationID)
        publishUndoOperationCompleted(operationID)
        completed++
      }

      const displayDescription =
        operations.length > 1
          ? `${operations.length} × ${description}`
          : description

      // Important: update the existing Conversation archived notification.
      // Do NOT create another toast for the Undo result.
      toasts.replace(
        toastId,
        {
          message: $_('toast.undone', {
            values: { description: displayDescription }
          }),
          type: 'success',
          actions: [],
          duration: 4000
        })

      onActionComplete?.()
    } catch (err) {
      console.error('Archive batch undo failed:', err)

      // The same card also becomes the error notification.
      toasts.replace(
        toastId,
        {
          message: completed > 0 ? `${$_('toast.undoFailed')} (${completed}/${operations.length})` : $_('toast.undoFailed'),
          type: 'error',
          actions: [],
          duration: 5000
        })

      if (completed > 0) {
        onActionComplete?.()
      }
    } finally {
      undoInFlight.delete(toastId)
    }
  }

  // Action button handlers
  function handleReply() {
    const messageId = getTargetMessageId()
    if (messageId) void openReply('reply', messageId, messagesWithImagesLoaded.has(messageId))
  }

  function handleReplyAll() {
    const messageId = getTargetMessageId()
    if (messageId) void openReply('reply-all', messageId, messagesWithImagesLoaded.has(messageId))
  }

  function handleForward() {
    const messageId = getTargetMessageId()
    if (messageId && onReply) {
      onReply('forward', messageId, messagesWithImagesLoaded.has(messageId))
    }
  }

  async function openReply(mode: 'reply' | 'reply-all' | 'forward', messageId: string, imagesLoaded = false) {
    onReplyStart?.()
    const targetImagesLoaded = imagesLoaded || messagesWithImagesLoaded.has(messageId)
    if (mode === 'forward' || readerMode !== 'conversation' || inFocusMode) {
      onReply?.(mode, messageId, targetImagesLoaded)
      return
    }
    const sourceMessage = conversation?.messages?.find(message => message.id === messageId)
    const sourceAccountId = sourceMessage?.accountId || accountId
    if (!sourceAccountId) {
      onReply?.(mode, messageId, targetImagesLoaded)
      return
    }
    inlineReplyTarget = { threadId: threadId || '', accountId: sourceAccountId, messageId, mode, imagesLoaded: targetImagesLoaded }
    await tick()
    document.querySelector('[data-inline-reply]')?.scrollIntoView({ behavior: 'smooth', block: 'nearest' })
  }

  function handleInlineReplySent() {
    const currentThreadId = threadId
    const currentFolderId = folderId
    inlineReplyTarget = null
    onActionComplete?.(false)
    if (currentThreadId && currentFolderId) void refreshConversation(currentThreadId, currentFolderId)
  }

  function fallbackInlineReply(target: NonNullable<typeof inlineReplyTarget>) {
    inlineReplyTarget = null
    onReply?.(target.mode, target.messageId, target.imagesLoaded)
  }

  function showUndoableSuccess(message: string, operationID: string) {
    if (!operationID) {
      toasts.success(message)
      return
    }
    let toastId = ''

    toastId = toasts.success(message, [
      {
        label: $_('common.undo'),
        onClick: () => {
          void handleUndo(toastId, operationID)
        }
      }
    ])

    return toastId
  }

  async function handleMoveToInbox() {
    if (!conversation?.messages) return
    let messageIds = conversation.messages.map(m => m.id)
    try {
      messageIds = await resolveDisplayedMessageTarget(messageIds)
      messageAnimations.startRemoval(messageIds, 'move')
      await runMessageMutation(messageIds, async () => {
        movingThreadId = threadId
        try {
          pendingReadOnLeave.cancel(messageIds)
          const result = await MoveToInboxWithUndo(messageIds)
          if (result.coalesced) return
          publishUndoOperationCreated(result.operationId, messageIds, 'move-to-inbox')
          showUndoableSuccess($_('toast.movedTo', { values: { folder: $_('sidebar.inbox') } }), result.operationId)
          onActionComplete?.(true)
        } finally {
          movingThreadId = null
          messageAnimations.settleRemoval(messageIds)
        }
      })
    } catch (err) {
      messageAnimations.finishRemoval(messageIds)
      console.error('Move to inbox failed:', err)
      toasts.error(`${$_('toast.failedToMove')}: ${String(err)}`)
    }
  }

  async function handleArchive() {
    if (!conversation?.messages) return
    let messageIds = conversation.messages.map(m => m.id)
    try {
      messageIds = await resolveDisplayedMessageTarget(messageIds)
      messageAnimations.startRemoval(messageIds, 'archive')
      await runArchiveMutation(messageIds, async () => {
        movingThreadId = threadId
        try {
          const result = await archiveWithUndo(messageIds)
          if (result.coalesced) return
          publishUndoOperationCreated(result.operationId, messageIds, 'archive')
          showArchiveUndoToast(result.operationId)
          onActionComplete?.(true)
        } finally {
          movingThreadId = null
          messageAnimations.settleRemoval(messageIds)
        }
      })
    } catch (err) {
      messageAnimations.finishRemoval(messageIds)
      console.error('Archive failed:', err)
      toasts.error($_('toast.failedToArchive'))
    }
  }

  async function handleArchiveAndMarkRead() {
    if (!conversation?.messages) return
    let messageIds = conversation.messages.map(m => m.id)
    let archived = false
    try {
      messageIds = await resolveDisplayedMessageTarget(messageIds)
      const unreadIds = (conversation?.messages ?? []).filter(m => !m.isRead && messageIds.includes(m.id)).map(m => m.id)
      messageAnimations.startRemoval(messageIds, 'archive')
      await runArchiveMutation(messageIds, async () => {
        movingThreadId = threadId
        try {
          const result = await archiveAndMarkReadWithUndo(messageIds)
          if (result.coalesced) return
          archived = true
          if (!result.atomic) {
            // Legacy two-step path: Undo only moves messages back, so the
            // unread snapshot restores their read state. The atomic backend
            // action restores read state itself.
            rememberUnreadForUndo(result.operationId, unreadIds)
          }
          publishUndoOperationCreated(result.operationId, messageIds, 'archive')
          showArchiveUndoToast(result.operationId)
          if (result.readFailed) toasts.error($_('toast.failedToUpdateReadStatus'))
          onActionComplete?.(true)
        } finally {
          movingThreadId = null
          messageAnimations.settleRemoval(messageIds)
        }
      })
    } catch (err) {
      messageAnimations.finishRemoval(messageIds)
      console.error('Archive and mark read failed:', err)
      toasts.error($_(archived ? 'toast.failedToUpdateReadStatus' : 'toast.failedToArchive'))
    }
  }

  async function handleDone() {
    if (!conversation?.messages) return
    let messageIds = conversation.messages.map(m => m.id)
    try {
      messageIds = await resolveDisplayedMessageTarget(messageIds)
      messageAnimations.startRemoval(messageIds, 'archive')
      await runMessageMutation(messageIds, async () => {
        movingThreadId = threadId
        try {
          pendingReadOnLeave.cancel(messageIds)
          const result = await RemoveFromInboxWithUndo(messageIds)
          if (result.coalesced) return
          publishUndoOperationCreated(result.operationId, messageIds, 'remove-from-inbox')
          showArchiveUndoToast(result.operationId)
          onActionComplete?.(true)
        } finally {
          movingThreadId = null
          messageAnimations.settleRemoval(messageIds)
        }
      })
    } catch (err) {
      messageAnimations.finishRemoval(messageIds)
      console.error('Done failed:', err)
      toasts.error($_('toast.failedToArchive'))
    }
  }

  async function handleDelete() {
    if (!conversation?.messages) return

    if (isTrashFolder) {
      // Show confirmation dialog for permanent delete
      showDeleteConfirm = true
    } else {
      // Move to trash (undoable)
      let messageIds = conversation.messages.map(m => m.id)
      try {
        messageIds = await resolveDisplayedMessageTarget(messageIds)
        messageAnimations.startRemoval(messageIds, 'trash')
        await runMessageMutation(messageIds, async () => {
          movingThreadId = threadId
          try {
            pendingReadOnLeave.cancel(messageIds)
            const result = await TrashWithUndo(messageIds)
            if (result.coalesced) return
            publishUndoOperationCreated(result.operationId, messageIds, 'trash')
            const toastMsg = result.movedToTrash ? $_('toast.movedToTrash') : $_('toast.deletedFromFolder')
            showUndoableSuccess(toastMsg, result.operationId)
            onActionComplete?.(true)
          } finally {
            movingThreadId = null
            messageAnimations.settleRemoval(messageIds)
          }
        })
      } catch (err) {
        messageAnimations.finishRemoval(messageIds)
        console.error('Delete failed:', err)
        toasts.error($_('toast.failedToDelete'))
      }
    }
  }

  async function handleConfirmPermanentDelete() {
    if (!conversation?.messages) return
    let messageIds = conversation.messages.map(m => m.id)

    try {
      messageIds = await resolveDisplayedMessageTarget(messageIds)
      await runMessageMutation(messageIds, async () => {
        movingThreadId = threadId
        try {
          await DeletePermanently(messageIds)
          toasts.success($_('toast.permanentlyDeleted'))
          showDeleteConfirm = false
          onActionComplete?.(true)
        } finally {
          movingThreadId = null
          messageAnimations.settleRemoval(messageIds)
        }
      })
    } catch (err) {
      console.error('Permanent delete failed:', err)
      toasts.error($_('toast.failedToDelete'))
      showDeleteConfirm = false
    }
  }

  // Delete the currently focused message (via keyboard)
  async function handleDeleteFocusedMessage() {
    if (!focusedMessageId) return
    const messageID = focusedMessageId

    if (isTrashFolder) {
      // Permanent delete from trash
      try {
        await runMessageMutation([messageID], async () => {
          movingThreadId = threadId
          try {
            await DeletePermanently([messageID])
            toasts.success($_('toast.permanentlyDeleted'))
            focusedMessageId = null
            // Will auto-reload via messages:deleted event
          } finally {
            movingThreadId = null
            messageAnimations.settleRemoval([messageID])
          }
        })
      } catch (err) {
        console.error('Permanent delete failed:', err)
        toasts.error($_('toast.failedToDelete'))
      }
    } else {
      // Move to trash (undoable)
      try {
        await runMessageMutation([messageID], async () => {
          movingThreadId = threadId
          try {
            pendingReadOnLeave.cancel([messageID])
            const result = await TrashWithUndo([messageID])
            if (result.coalesced) return
            publishUndoOperationCreated(result.operationId, [messageID], 'trash')
            const toastMsg = result.movedToTrash ? $_('toast.movedToTrash') : $_('toast.deletedFromFolder')
            showUndoableSuccess(toastMsg, result.operationId)
            focusedMessageId = null
            // Will auto-reload via messages:deleted event
          } finally {
            movingThreadId = null
            messageAnimations.settleRemoval([messageID])
          }
        })
      } catch (err) {
        console.error('Delete failed:', err)
        toasts.error($_('toast.failedToDelete'))
      }
    }
  }

  async function handleSpam() {
    if (!conversation?.messages) return
    let messageIds = conversation.messages.map(m => m.id)
    try {
      messageIds = await resolveDisplayedMessageTarget(messageIds)
      messageAnimations.startRemoval(messageIds, 'spam')
      await runMessageMutation(messageIds, async () => {
        movingThreadId = threadId
        try {
          pendingReadOnLeave.cancel(messageIds)
          if (isSpamFolder) {
            // If we're in spam folder, mark as NOT spam
            const result = await MarkAsNotSpamWithUndo(messageIds)
            if (result.coalesced) return
            publishUndoOperationCreated(result.operationId, messageIds, 'mark-as-not-spam')
            showUndoableSuccess($_('toast.markedAsNotSpam'), result.operationId)
            onActionComplete?.(true)
            return
          }
          // Otherwise, mark as spam
          const result = await MarkAsSpamWithUndo(messageIds)
          if (result.coalesced) return
          publishUndoOperationCreated(result.operationId, messageIds, 'mark-as-spam')
          const toastMsg = result.movedToSpam ? $_('toast.markedAsSpam') : $_('toast.deletedFromFolder')
          showUndoableSuccess(toastMsg, result.operationId)
          onActionComplete?.(true)
        } finally {
          movingThreadId = null
          messageAnimations.settleRemoval(messageIds)
        }
      })
    } catch (err) {
      messageAnimations.finishRemoval(messageIds)
      console.error('Spam toggle failed:', err)
      toasts.error($_(isSpamFolder ? 'toast.failedToMarkAsNotSpam' : 'toast.failedToMarkAsSpam'))
    }
  }

  async function handleStar() {
    if (!conversation?.messages || !threadId || !folderId) return

    // Toggle based on current state - star if any unstarred, unstar if all starred
    const wasAllStarred = conversation.messages.every(m => m.isStarred)
    let messageIds = conversation.messages.map(m => m.id)

    try {
      messageIds = await resolveDisplayedMessageTarget(messageIds)
      await runMessageMutation(messageIds, async () => {
        if (wasAllStarred) {
          await Unstar(messageIds)
          toasts.success($_('toast.removedStar'))
        }
        if (!wasAllStarred) {
          await Star(messageIds)
          toasts.success($_('toast.starred'))
        }
        conversation = await GetConversation(threadId, folderId)
        onActionComplete?.()
      })
    } catch (err) {
      console.error('Star toggle failed:', err)
      toasts.error($_('toast.failedToUpdateStar'))
    }
  }

  async function handleMarkRead() {
    return setReadState(!conversation?.messages?.every(message=>message.isRead))
  }

  async function setReadState(read: boolean) {
    if (!conversation?.messages) return

    let messageIds = conversation.messages.map(m => m.id)

    try {
      messageIds = await resolveDisplayedMessageTarget(messageIds)
      await runMessageMutation(messageIds, async () => {
        // Explicit actions supersede the leave snapshot and remain immediate.
        pendingReadOnLeave.cancel(messageIds)
        if (!read) {
          await MarkAsUnread(messageIds)
          toasts.success($_('toast.markedAsUnread'))
        }
        if (read) {
          await MarkAsRead(messageIds)
          toasts.success($_('toast.markedAsRead'))
        }
      })
    } catch (err) {
      console.error('Read status toggle failed:', err)
      toasts.error($_('toast.failedToUpdateReadStatus'))
    }
  }

  async function handleUndo(toastId: string, operationID: string) {
    if (undoInFlight.has(operationID)) return
    undoInFlight.add(operationID)
    toasts.replace(toastId, { message: 'Undoing...', actions: [], duration: 20000 })
    try {
      const description = await UndoOperation(operationID)
      publishUndoOperationCompleted(operationID)
      const message = $_('toast.undone', { values: { description } })

      // Undo triggered from a toast should transform that same toast instead
      // of adding another card to the notification stack.
      {
        toasts.replace(toastId, {
          message,
          type: 'success'
        })
      }
      onActionComplete?.()
    } catch (err) {
      console.error('Undo failed:', err)

      {
        toasts.replace(toastId, {
          message: $_('toast.undoFailed'),
          type: 'error'
        })
      }
    } finally {
      undoInFlight.delete(operationID)
    }
  }

  // Print (owner 2026-12-07): the toolbar prints the thread, a message's own
  // printer button prints that message. Printing is often proof, so content is
  // never shortened; printLayout only makes the headers compact.
  async function printableBody(original: messageModels.Message): Promise<{ html: string; remoteImages: boolean }> {
    let msg = original
    if ((msg as any).bodyFetched === false && !msg.bodyHtml && !msg.bodyText) {
      try {
        const fetched = await fetchBodyOnce(msg.accountId, msg.id, () => FetchMessageBodyForAccount(msg.accountId, msg.id))
        if (fetched) msg = { ...msg, bodyHtml: fetched.bodyHtml, bodyText: fetched.bodyText } as messageModels.Message
      } catch (err) {
        console.warn('Print: message content unavailable', msg.id, err)
      }
    }
    const pgp = msg.hasPGP ? pgpResults[msg.id] : undefined
    const smime = msg.hasSMIME ? smimeResults[msg.id] : undefined
    const html = pgp ? pgp.bodyHtml : smime ? smime.bodyHtml : msg.bodyHtml
    const text = pgp ? pgp.bodyText : smime ? smime.bodyText : msg.bodyText
    const remoteImages = getAlwaysLoadImages() || isImageAllowedSync(msg.fromEmail) || messagesWithImagesLoaded.has(msg.id)
    if (html) {
      let out = html
      if (/src=["']cid:/i.test(out)) {
        try {
          const inline = (await GetInlineAttachmentsForAccount(msg.accountId, msg.cachedBodySourceId || msg.id)) || {}
          out = out.replace(/src=["']cid:([^"']+)["']/gi, (match, cid) => inline[cid] ? `src="${inline[cid]}"` : match)
        } catch (err) {
          console.warn('Print: inline images unavailable', msg.id, err)
        }
      }
      return { html: remoteImages ? out : blockRemoteImages(out), remoteImages }
    }
    return { html: text ? `<div style="white-space:pre-wrap">${linkifyText(text)}</div>` : '', remoteImages: false }
  }

  async function printableAttachments(msg: messageModels.Message): Promise<PrintAttachment[]> {
    if (!msg.hasAttachments) return []
    try {
      const list = await GetMessageAttachments(msg.accountId, msg.cachedBodySourceId || msg.id)
      return (list || []).filter(a => !a.isInline).map(a => ({ filename: a.filename, size: a.size }))
    } catch (err) {
      console.warn('Print: attachment list unavailable', msg.id, err)
      return []
    }
  }

  async function printMessages(msgs: messageModels.Message[]) {
    if (msgs.length === 0) return
    const messages: PrintMessage[] = []
    let allowRemoteImages = false
    for (const msg of msgs) {
      const body = await printableBody(msg)
      allowRemoteImages ||= body.remoteImages
      messages.push({
        from: { name: msg.fromName, email: msg.fromEmail },
        to: parseRecipients(msg.toList),
        cc: parseRecipients(msg.ccList),
        bcc: parseRecipients(msg.bccList),
        date: formatDate(msg.date),
        bodyHtml: body.html,
        attachments: await printableAttachments(msg),
      })
    }
    const thread = msgs.length > 1
    const subject = (thread ? conversation?.subject : msgs[0].subject) || conversation?.subject || ''
    const span = thread
      ? `${$_('viewer.threadCount', { values: { count: msgs.length } })} · ${formatDate(msgs[0].date)} – ${formatDate(msgs[msgs.length - 1].date)}`
      : formatDate(msgs[0].date)
    const labels = { to: $_('composer.to'), cc: $_('composer.cc'), bcc: $_('composer.bcc'), attachment: $_('viewer.printAttachment') }
    await printDocument(subject, buildPrintDocument({ subject, span, messages, labels, allowRemoteImages }))
  }

  // --- Add to Calendar handoff (P-022) -----------------------------------------

  // Race token: only the latest detection run may publish mentions.
  let calendarMentionsToken = 0

  async function refreshCalendarMentions() {
    const token = ++calendarMentionsToken
    const convo = conversation
    calendarMentions = []
    if (!convo?.messages) {
      return
    }
    const merged = new Map<string, backendModels.DateTimeMention>()
    for (const msg of convo.messages) {
      const text = (msg.bodyText || '').trim()
      if (!text) {
        continue
      }
      try {
        const found = await Calendar_DetectDateTimes(text.slice(0, 20000))
        for (const mention of found ?? []) {
          const key = `${mention.startUnix}:${mention.endUnix}`
          if (!merged.has(key)) {
            merged.set(key, mention)
          }
        }
      } catch (err) {
        console.warn('calendar date detection failed for a message', err)
      }
    }
    if (token !== calendarMentionsToken) {
      return
    }
    const dateFmt = new Intl.DateTimeFormat(undefined, { dateStyle: 'medium' })
    const dateTimeFmt = new Intl.DateTimeFormat(undefined, { dateStyle: 'medium', timeStyle: 'short' })
    calendarMentions = Array.from(merged.values()).slice(0, 8).map((mention) => ({
      ...mention,
      formatted: mention.isAllDay
        ? dateFmt.format(new Date(mention.startUnix * 1000))
        : dateTimeFmt.format(new Date(mention.startUnix * 1000)),
    }))
  }

  $effect(() => {
    // Re-run when the conversation or its message bodies change.
    void conversation?.messages?.map((m) => m.bodyText ?? '').join('')
    void refreshCalendarMentions()
  })

  async function addToCalendar(mention: CalendarChip) {
    if (!conversation) {
      return
    }
    try {
      await Calendar_CreateICSFromDetails({
        calendarId: '',
        summary: conversation.subject || mention.rawText,
        dtstartUnix: mention.startUnix,
        dtendUnix: mention.endUnix,
        isAllDay: mention.isAllDay,
      } as backendModels.EventInput)
    } catch (err) {
      console.warn('calendar event handoff failed', err)
      toasts.error($_('viewer.addToCalendarFailed'))
    }
  }

  async function printDocument(subject: string, doc: string) {
    // Backgrounds don't print; text that only read on one is darkened.
    doc = await withReadablePrintColors(doc)
    // macOS: WKWebView ignores window.print(), so the app prints natively.
    // Other platforms report it unsupported and use the iframe below.
    try {
      await PrintHTML(doc, subject)
      return
    } catch (err) {
      if (!String(err).includes('not supported')) console.error('Native print failed, trying the web view:', err)
    }

    const frame = document.createElement('iframe')
    frame.setAttribute('aria-hidden', 'true')
    frame.style.cssText = 'position:fixed;right:0;bottom:0;width:0;height:0;border:0;'
    frame.srcdoc = doc
    frame.onload = () => {
      const win = frame.contentWindow
      if (!win) {
        frame.remove()
        return
      }
      win.addEventListener('afterprint', () => setTimeout(() => frame.remove(), 500))
      win.focus()
      win.print()
      // Fallback cleanup if afterprint never fires (some webviews)
      setTimeout(() => frame.remove(), 60000)
    }
    document.body.appendChild(frame)
  }

  async function handlePrint() {
    // The whole thread (or the focused message in message focus mode).
    await printMessages(visibleMessages)
  }

  // Read receipt handling
  async function handleSendReadReceipt(messageId: string, accountId: string) {
    if (sendingReadReceipt.has(messageId)) return

    sendingReadReceipt = new Set([...sendingReadReceipt, messageId])

    try {
      await SendReadReceipt(accountId, messageId)
      handledReadReceipts = new Set([...handledReadReceipts, messageId])
      toasts.success($_('viewer.readReceiptSent'))
    } catch (err) {
      console.error('Failed to send read receipt:', err)
      toasts.error($_('viewer.failedToSendReceipt'))
    } finally {
      const newSet = new Set(sendingReadReceipt)
      newSet.delete(messageId)
      sendingReadReceipt = newSet
    }
  }

  async function handleIgnoreReadReceipt(messageId: string, accountId: string) {
    try {
      await IgnoreReadReceipt(accountId, messageId)
      handledReadReceipts = new Set([...handledReadReceipts, messageId])
    } catch (err) {
      console.error('Failed to ignore read receipt:', err)
    }
  }

  // Check if message should show read receipt banner
  function shouldShowReadReceiptBanner(msg: messageModels.Message): boolean {
    // Don't show if policy is 'never'
    if (readReceiptPolicy === 'never') return false

    // Don't show if no read receipt requested
    if (!msg.readReceiptTo) return false

    // Don't show if already handled (from server or locally)
    if (msg.readReceiptHandled || handledReadReceipts.has(msg.id)) return false

    return true
  }

  // Auto-send read receipt when message is expanded (for 'always' policy)
  function handleMessageExpanded(msg: messageModels.Message) {
    if (readReceiptPolicy === 'always' && shouldShowReadReceiptBanner(msg)) {
      handleSendReadReceipt(msg.id, msg.accountId)
    }
  }

  // Computed: are all messages in the conversation starred?
  const allStarred = $derived(
    conversation?.messages?.every(m => m.isStarred) ?? false
  )

  // Computed: are all messages in the conversation read?
  const allRead = $derived(
    conversation?.messages?.every(m => m.isRead) ?? false
  )

  // Computed: is this the Trash folder?
  const isTrashFolder = $derived(folderType === 'trash')

  // Computed: is this the Spam folder?
  const isSpamFolder = $derived(folderType === 'spam')

  // Computed: messages visible in the viewer.
  // In message-focus mode, narrow to the single targeted message.
  // Otherwise show the whole thread.
  let revealedReactions = $state<Set<string>>(new Set())
  const threadMessages = $derived(deduplicateMessages(conversation?.messages || [], folderId || undefined))
  const reactions = $derived(reactionLayout(threadMessages))
  // Height of the pinned thread header; bubble sender lines stick below it.
  let threadHeadHeight = $state(0)
  const readerMessages = $derived(readerMode === 'traditional' ? threadMessages : threadMessages.filter(message => !reactions.hidden.has(message.id) || revealedReactions.has(message.id)))
  async function toggleReactionMessages(ids: string[]) {
    const next = new Set(revealedReactions)
    const hide = ids.every(id => next.has(id))
    for (const id of ids) { if (hide) next.delete(id); else next.add(id) }
    revealedReactions = next
    await tick()
    void fetchUnfetchedBodies(readerMessages)
  }
  const visibleMessages = $derived(
    inFocusMode && focusModeKind === 'message' && focusedMessageIdInFocus
      ? readerMessages.filter(m => m.id === focusedMessageIdInFocus)
      : readerMessages
  )

  // Replies waiting to be sent show at the end of their thread (owner
  // 2026-12-22). Reread when the thread or the queue changes, and once a reply
  // is due, since it is then on its way out of the queue.
  let scheduledReplies = $state<ScheduledThreadMessage[]>([])
  let scheduledRequest = 0
  let scheduledTimer: ReturnType<typeof setTimeout> | undefined
  const scheduledScope = $derived(JSON.stringify([
    accountId || conversation?.messages?.[0]?.accountId || '',
    (conversation?.messages || []).map(message => message.messageId || '').filter(Boolean),
  ]))
  async function loadScheduledReplies() {
    const request = ++scheduledRequest
    clearTimeout(scheduledTimer)
    const [account, ids] = JSON.parse(scheduledScope) as [string, string[]]
    let found: ScheduledThreadMessage[] = []
    if (account && ids.length) {
      try { found = await sendLaterBackend().GetScheduledInThread(account, ids) || [] }
      catch (err) { console.warn('Could not load scheduled replies:', err); if (request === scheduledRequest) return }
    }
    if (request !== scheduledRequest) return
    scheduledReplies = found
    if (!found.length) return
    const wait = Math.min(...found.map(item => new Date(item.job.dueAt).getTime())) - Date.now()
    scheduledTimer = setTimeout(() => void loadScheduledReplies(), Math.min(Math.max(wait + 10_000, 30_000), 3_600_000))
  }
  $effect(() => {
    void scheduledScope
    untrack(() => { scheduledReplies = []; void loadScheduledReplies() })
    return () => { scheduledRequest++; clearTimeout(scheduledTimer) }
  })
  async function editScheduledReply(item: ScheduledThreadMessage) {
    // Another open message would hide the draft this one is about to become.
    if (isComposerOpen()) throw new Error($_('sendLater.inThread.composerBusy'))
    const draftId = await sendLaterBackend().EditScheduledMessage(item.job.id)
    onEditDraft?.(draftId)
    void loadScheduledReplies()
  }

  // The account this conversation is read in is "me"; my other accounts are
  // the other side, so mail between two of my own accounts still alternates.
  const readingAccountId = $derived(accountId || conversation?.messages?.[0]?.accountId || '')
  let readingAccountEmails = $state<string[]>([])
  $effect(() => {
    const id = readingAccountId
    readingAccountEmails = []
    if (!id) return
    const accountEmail = accountStore.accounts.find(item => item.account.id === id)?.account.email
    GetIdentities(id)
      .then(identities => { if (id === readingAccountId) readingAccountEmails = [accountEmail, ...(identities || []).map(identity => identity.email)].filter((email): email is string => !!email) })
      .catch(() => { if (id === readingAccountId && accountEmail) readingAccountEmails = [accountEmail] })
  })
  const bubbles = $derived(bubbleLayout(readerMessages, readerSelf(readingAccountEmails, email => isConfiguredAccountEmail(email) || ownEmails.has(email), readerMessages.map(message => message.fromEmail))))

  // Reference to the scrollable content area
  let contentContainerRef = $state<HTMLDivElement | null>(null)
  const SCROLL_AMOUNT = 100 // pixels to scroll per keypress

  // Scroll the viewer up (exposed for keyboard navigation)
  export function scrollUp() {
    if (contentContainerRef) {
      contentContainerRef.scrollBy({ top: -SCROLL_AMOUNT, behavior: 'smooth' })
    }
  }

  // Scroll the viewer down (exposed for keyboard navigation)
  export function scrollDown() {
    if (contentContainerRef) {
      contentContainerRef.scrollBy({ top: SCROLL_AMOUNT, behavior: 'smooth' })
    }
  }

  // Expose action functions for keyboard shortcuts
  export function toggleStar() {
    handleStar()
  }

  export function requestReadState(read: boolean) {
    return setReadState(read)
  }

  export function nativeMailReady() {
    return isViewerVisible && !!conversation?.messages?.length && !loading && !moveMutationInFlight
  }

  export function requestTrash() {
    return handleDelete()
  }

  export function requestPermanentDelete() {
    if (conversation?.messages?.length) showDeleteConfirm = true
  }

  export function markRead() {
    handleMarkRead()
  }

  export function markUnread() {
    // Invert the read state
    if (allRead) return // Already handled by handleMarkRead toggle
    handleMarkRead()
  }

  export function archive() {
    handleArchive()
  }

  export function archiveAndMarkRead() {
    handleArchiveAndMarkRead()
  }

  export function spam() {
    handleSpam()
  }

  export function trash() {
    if (focusedMessageId) {
      handleDeleteFocusedMessage()
      return
    }
    handleDelete()
  }

  export function deletePermanently() {
    if (focusedMessageId) {
      handleDeleteFocusedMessage()
      return
    }
    handleConfirmPermanentDelete()
  }

  export function reply() {
    handleReply()
  }

  export function replyAll() {
    handleReplyAll()
  }

  export function forward() {
    handleForward()
  }

  export function isImagesLoaded(messageId: string): boolean {
    return messagesWithImagesLoaded.has(messageId)
  }

  /** Cmd/Ctrl+P and the menu's Print…: print the open conversation. */
  export function print() {
    if (conversation && !loading) void handlePrint()
  }

  export function loadImages() {
    // Dispatch custom event that EmailBody components listen to
    window.dispatchEvent(new CustomEvent('load-remote-images'))
  }

  export function openAlwaysLoadDropdown() {
    // Dispatch custom event that EmailBody components listen to
    window.dispatchEvent(new CustomEvent('open-always-load-dropdown'))
  }


  $effect(() => {
    const available=()=>nativeOwnsMailActions&&nativeMailReady()&&!document.querySelector('[data-composer-root]')
    const commands:Record<string,()=>unknown>={
      'mail.reply':handleReply,'mail.replyAll':handleReplyAll,'mail.forward':handleForward,
      'mail.archive':handleArchive,'mail.archiveAndMarkRead':handleArchiveAndMarkRead,'mail.trash':requestTrash,
      'mail.deletePermanently':requestPermanentDelete,'mail.spam':handleSpam,'mail.star':handleStar,
      'mail.markRead':()=>requestReadState(true),'mail.markUnread':()=>requestReadState(false),
      'mail.createFilter':openCreateFilter,'mail.toggleRead':handleMarkRead,'mail.moveTo':()=>toggleFolderPicker('move'),'mail.copyTo':()=>toggleFolderPicker('copy'),
      'viewer.scrollUp':scrollUp,'viewer.scrollDown':scrollDown,
    }
    const removes = [
      ...Object.entries(commands).map(([id,run])=>registerMenuAction(id,run,available)),
      registerMenuAction('viewer.loadImages',loadImages,()=>!!conversation && !loading && !!contentContainerRef?.getClientRects().length && !document.querySelector('[data-composer-root]')),
      registerMenuAction('viewer.alwaysLoadImages',openAlwaysLoadDropdown,()=>!!conversation && !loading && !!contentContainerRef?.getClientRects().length && !document.querySelector('[data-composer-root]')),
      registerMenuAction('viewer.readerMode',()=>switchReaderMode(readerMode==='conversation'?'traditional':'conversation'),()=>!!conversation && !loading && !!contentContainerRef?.getClientRects().length && !document.querySelector('[data-composer-root]')),
    ]
    return ()=>removes.forEach(remove=>remove())
  })

  // Open context menu for the focused (or last) message
  export function openContextMenu() {
    const targetId = focusedMessageId ?? getLastMessageId()
    if (!targetId) return
    const messageEl = document.querySelector(`[data-message-id="${targetId}"]`) as HTMLElement | null
    if (!messageEl) return
    const rect = messageEl.getBoundingClientRect()
    messageEl.dispatchEvent(new MouseEvent('contextmenu', {
      bubbles: true,
      clientX: rect.right,
      clientY: rect.top + rect.height / 2,
    }))
  }

  // Handle action completion from context menu (per-message)
  async function handleContextMenuActionComplete() {
    // Reload conversation after context menu action
    if (threadId && folderId) {
      try {
        await loadConversation(threadId, folderId)

        // If conversation no longer exists or has no messages, navigate away
        if (!conversation || !conversation.messages || conversation.messages.length === 0) {
          onActionComplete?.(true) // Auto-select next conversation
        }
      } catch {
        // Conversation deleted or error loading - navigate away
        onActionComplete?.(true)
      }
    }
  }

  // Copy text to clipboard with toast feedback
  async function copyToClipboard(text: string, label: string = 'Text') {
    try {
      await navigator.clipboard.writeText(text)
      toasts.success($_('viewer.copiedToClipboard', { values: { label } }))
    } catch {
      toasts.error($_('viewer.failedToCopy'))
    }
  }

  // Format email for display/copy: "Name <email>" or just "email"
  function formatEmailForCopy(name: string | undefined, email: string): string {
    if (name && name.trim()) {
      return `${name} <${email}>`
    }
    return email
  }

  // View source state
  // The source of one message, in a dialog of its own (owner 2026-12-23).
  let sourceOf = $state<messageModels.Message | null>(null)
  // The other person of a message: its sender, or whom you wrote it to.
  function personOf(msg: messageModels.Message): { email: string; name: string } | null {
    const own = isConfiguredAccountEmail(msg.fromEmail) || ownEmails.has(msg.fromEmail)
    const other = own ? parseRecipients(msg.toList).find(item => !isConfiguredAccountEmail(item.email) && !ownEmails.has(item.email)) : { email: msg.fromEmail, name: msg.fromName }
    return other?.email ? { email: other.email, name: other.name || '' } : null
  }
  export function showPerson(messageId = focusedMessageId ?? getLastMessageId()) {
    const message = conversation?.messages?.find(item => item.id === messageId)
    const person = message && personOf(message)
    if (person) onShowPerson?.(person)
  }

  // Opens the thread at one message, now or when it has loaded.
  let revealId: string | null = null
  export function revealMessage(messageId: string) {
    revealId = messageId
    if (!loading) applyReveal(() => true)
  }
  function applyReveal(isCurrent: () => boolean): boolean {
    const id = revealId
    if (!id || !contentContainerRef || !readerMessages.some(message => message.id === id)) return false
    revealId = null
    if (!expandedMessages.has(id)) expandedMessages = new Set([...expandedMessages, id])
    openTimelineAtTarget(contentContainerRef, [{ id, isRead: false }], isCurrent)
    return true
  }

  export function showSource(messageId = focusedMessageId ?? getLastMessageId()) {
    sourceOf = conversation?.messages?.find(message => message.id === messageId) || null
  }

</script>

<div data-native-context={JSON.stringify([accountId,folderId,threadId,focusedMessageId,isViewerVisible,nativeOwnsMailActions])} class="flex flex-col h-full {isFlashing ? 'pane-focus-flash' : ''}">
  {#if !threadId}
    <!-- No conversation selected -->
    <div class="flex flex-col items-center justify-center h-full text-muted-foreground">
      <Icon icon="lucide:mail-open" class="w-16 h-16 mb-4" />
      <p class="text-lg">{$_('viewer.selectConversation')}</p>
    </div>
  {:else if loading}
    <!-- Loading -->
    <div class="flex items-center justify-center h-full">
      <Icon icon="lucide:loader-circle" class="w-8 h-8 animate-spin text-muted-foreground" />
    </div>
  {:else if error}
    <!-- Error -->
    <div class="flex flex-col items-center justify-center h-full text-center px-4">
      <Icon icon="lucide:circle-alert" class="w-12 h-12 text-destructive mb-3" />
      <p class="text-destructive mb-2">{$_('viewer.failedToLoad')}</p>
      <p class="text-sm text-muted-foreground">{error}</p>
      <button
        class="mt-4 text-sm text-primary hover:underline"
        onclick={() => loadConversation(threadId!, folderId!)}
      >
        {$_('viewer.tryAgain')}
      </button>
    </div>
  {:else if conversation}
    <div class="conversation-viewer-content flex flex-col h-full">
    <!-- Header with Actions -->
    <div class="spark-viewer-toolbar relative z-20 shrink-0 flex flex-wrap gap-2 items-center justify-between px-4 py-3 border-b border-border">
      <div class="flex flex-wrap items-center gap-2">
        {#if showBackButton}
          <button
            class="viewer-toolbar-action p-2 rounded-md hover:bg-muted transition-colors duration-150 mr-1"
            data-tooltip={$_('responsive.back')}
            aria-label={$_('aria.backToList')}
            onclick={onBack}
          >
            <Icon icon="lucide:arrow-left" class="w-5 h-5 text-muted-foreground" />
          </button>
          <div class="w-px h-5 bg-border mx-1"></div>
        {/if}
        <button
          class="viewer-toolbar-action p-2 rounded-md bg-muted/70 hover:bg-muted transition-colors duration-150"
          data-tooltip={$_('common.done')}
          aria-label={$_('common.done')}
          onclick={handleDone}
          disabled={moveMutationInFlight}
          aria-busy={moveMutationInFlight}
        >
          <Icon icon="lucide:check" class="w-5 h-5 text-muted-foreground" />
        </button>
        <button
          class="viewer-toolbar-action p-2 rounded-md hover:bg-muted transition-colors duration-150"
          data-tooltip={withShortcut($_('shortcuts.action.reply'), 'mail.reply')}
          aria-label={$_('shortcuts.action.reply')}
          aria-keyshortcuts={ariaKeyshortcuts('mail.reply')}
          onclick={handleReply}
        >
          <Icon icon="lucide:reply" class="w-5 h-5 text-muted-foreground" />
        </button>
        <button
          class="viewer-toolbar-action p-2 rounded-md hover:bg-muted transition-colors duration-150"
          data-tooltip={withShortcut($_('shortcuts.action.replyAll'), 'mail.replyAll')}
          aria-label={$_('shortcuts.action.replyAll')}
          aria-keyshortcuts={ariaKeyshortcuts('mail.replyAll')}
          onclick={handleReplyAll}
        >
          <Icon icon="lucide:reply-all" class="w-5 h-5 text-muted-foreground" />
        </button>
        <button
          class="viewer-toolbar-action p-2 rounded-md hover:bg-muted transition-colors duration-150"
          data-tooltip={withShortcut($_('shortcuts.action.forward'), 'mail.forward')}
          aria-label={$_('shortcuts.action.forward')}
          aria-keyshortcuts={ariaKeyshortcuts('mail.forward')}
          onclick={handleForward}
        >
          <Icon icon="lucide:forward" class="w-5 h-5 text-muted-foreground" />
        </button>

        <div class="w-px h-5 bg-border mx-1"></div>
        {#if isTrashFolder}
          <button class="inline-flex items-center gap-2 rounded-md px-3 py-2 text-sm hover:bg-muted" data-native-action="mail.inbox" onclick={handleMoveToInbox} disabled={moveMutationInFlight}>
            <Icon icon="lucide:inbox" class="w-5 h-5" />
            {$_('viewer.moveToInbox')}
          </button>
        {/if}
        <button
          class="viewer-toolbar-action p-2 rounded-md hover:bg-muted transition-colors duration-150"
          data-tooltip={withShortcut($_('shortcuts.action.archiveAndMarkRead'), 'mail.archiveAndMarkRead')}
          aria-label={$_('shortcuts.action.archiveAndMarkRead')}
          aria-keyshortcuts={ariaKeyshortcuts('mail.archiveAndMarkRead')}
          onclick={archiveAndMarkRead}
          disabled={moveMutationInFlight}
        >
          <Icon icon="lucide:archive" class="w-5 h-5 text-muted-foreground" />
        </button>
        <button
          class="viewer-toolbar-action p-2 rounded-md hover:bg-muted transition-colors duration-150"
          data-tooltip={withShortcut($_(isTrashFolder ? 'shortcuts.action.deletePermanently' : 'viewer.delete'), isTrashFolder ? 'mail.deletePermanently' : 'mail.trash')}
          aria-label={$_(isTrashFolder ? 'shortcuts.action.deletePermanently' : 'viewer.delete')}
          onclick={handleDelete}
          disabled={moveMutationInFlight}
        >
          <Icon icon={isTrashFolder ? 'lucide:trash' : 'lucide:trash-2'} class="w-5 h-5 text-muted-foreground" />
        </button>
        <button
          class="viewer-toolbar-action p-2 rounded-md hover:bg-muted transition-colors duration-150"
          data-tooltip={isSpamFolder ? $_('viewer.markAsNotSpam') : withShortcut($_('shortcuts.action.spam'), 'mail.spam')}
          aria-label={$_(isSpamFolder ? 'viewer.markAsNotSpam' : 'shortcuts.action.spam')}
          onclick={handleSpam}
          disabled={moveMutationInFlight}
        >
          <Icon icon={isSpamFolder ? 'lucide:mail-check' : 'lucide:octagon-alert'} class="w-5 h-5 text-muted-foreground" />
        </button>

        <div class="w-px h-5 bg-border mx-1"></div>

        <button
          class="viewer-toolbar-action p-2 rounded-md hover:bg-muted transition-colors duration-150"
          data-tooltip={withShortcut($_(allStarred ? 'viewer.removeStar' : 'viewer.star'), 'mail.star')}
          aria-label={$_(allStarred ? 'viewer.removeStar' : 'viewer.star')}
          onclick={handleStar}
        >
          <Icon icon="lucide:star" class="w-5 h-5 {allStarred ? 'text-yellow-500 icon-filled' : 'text-muted-foreground'}" />
        </button>
        <button
          class="viewer-toolbar-action p-2 rounded-md hover:bg-muted transition-colors duration-150"
          data-tooltip={withShortcut($_(allRead ? 'shortcuts.action.markUnread' : 'shortcuts.action.markRead'), allRead ? 'mail.markUnread' : 'mail.markRead')}
          aria-label={$_(allRead ? 'shortcuts.action.markUnread' : 'shortcuts.action.markRead')}
          onclick={handleMarkRead}
        >
          <Icon icon={allRead ? 'lucide:mail-open' : 'lucide:mail'} class="w-5 h-5 text-muted-foreground" />
        </button>
      </div>

      <div class="flex flex-wrap items-center gap-2">
        <LaterQueueButton onComplete={() => onActionComplete?.(false)} nativeMenu={nativeOwnsMailActions && isFocused} accountId={conversation.messages?.[0]?.accountId || accountId || ''} conversationId={threadId || ''} />
        {#if folderType !== 'snoozed'}<SnoozeButton nativeMenu={nativeOwnsMailActions && isFocused} accountId={conversation.messages?.[0]?.accountId || accountId || ''} conversationId={threadId || ''} />{/if}
        <ReaderModeToggle mode={readerMode} onChange={switchReaderMode} />
        {#if readerMode === 'traditional' && conversation.messages && conversation.messages.length > 1}
          <button
            class="viewer-toolbar-action p-2 rounded-md hover:bg-muted transition-colors duration-150"
            data-tooltip={$_('viewer.expandAll')}
            aria-label={$_('viewer.expandAll')}
            data-native-action="viewer.expand" onclick={expandAll}
          >
            <Icon icon="lucide:chevrons-up-down" class="w-5 h-5 text-muted-foreground" />
          </button>
          <button
            class="viewer-toolbar-action p-2 rounded-md hover:bg-muted transition-colors duration-150"
            data-tooltip={$_('viewer.collapseAll')}
            aria-label={$_('viewer.collapseAll')}
            data-native-action="viewer.collapse" onclick={collapseAll}
          >
            <Icon icon="lucide:chevrons-down-up" class="w-5 h-5 text-muted-foreground" />
          </button>
        {/if}
        <button
          class="viewer-toolbar-action p-2 rounded-md hover:bg-muted transition-colors duration-150"
          data-tooltip={withShortcut(inFocusMode && focusModeKind === 'thread' ? $_('viewer.exitFocus') : $_('viewer.focusThread'), 'viewer.threadFocus')}
          aria-label={inFocusMode && focusModeKind === 'thread' ? $_('viewer.exitFocus') : $_('viewer.focusThread')}
          data-native-action="viewer.focus" onclick={onToggleThreadFocus}
        >
          <Icon icon={inFocusMode && focusModeKind === 'thread' ? 'lucide:locate-fixed' : 'lucide:crosshair'} class="w-5 h-5 text-muted-foreground" />
        </button>
        <button
          class="viewer-toolbar-action p-2 rounded-md hover:bg-muted transition-colors duration-150"
          data-tooltip={$_('viewer.print')}
          aria-label={$_('viewer.print')}
          data-native-action="viewer.print" onclick={handlePrint}
        >
          <Icon icon="lucide:printer" class="w-5 h-5 text-muted-foreground" />
        </button>
      </div>
    </div>

    <!-- Floats over the thread's head, so opening it moves nothing. -->
    {#if messageFind.open && isViewerVisible}<div class="relative z-20 h-0 shrink-0"><FindBox /></div>{/if}

    <!-- Conversation Content -->
    <div bind:this={contentContainerRef} class="spark-viewer-scroll flex-1 min-h-0 overflow-y-auto scrollbar-thin" style={`--thread-head-height: ${threadHeadHeight}px`} onfocusin={() => setFocusedPane('viewer')}>
      <!-- The head pulls out by exactly the body's padding (--viewer-pad-*), or it
           sticks out past the pane and adds a sideways scrollbar. -->
      <div class="conversation-viewer-body px-[var(--viewer-pad-x)] py-[var(--viewer-pad-y)]">
        <!-- Subject, pinned with the thread's start and size (#448) -->
        <div class="conversation-thread-head sticky top-0 z-10 -mx-[var(--viewer-pad-x)] -mt-[var(--viewer-pad-y)] mb-4 bg-background/95 px-[var(--viewer-pad-x)] pt-[var(--viewer-pad-y)] pb-2 backdrop-blur" bind:clientHeight={threadHeadHeight}>
          <h1 class="spark-conversation-subject text-xl font-semibold text-foreground">
            {conversation.subject || $_('viewer.noSubject')}
          </h1>
          {#if readerMode === 'conversation' && readerMessages.length > 0}
            <p class="mt-1 text-xs text-muted-foreground">
              {$_('viewer.threadStarted', { values: { date: formatDate(readerMessages[0].date) } })} · {$_('viewer.threadCount', { values: { count: readerMessages.length } })}
            </p>
          {/if}
        </div>

        <!-- Add to Calendar chips for recognized date/time mentions -->
        {#if calendarMentions.length > 0}
          <div class="mb-4 flex flex-wrap gap-2">
            {#each calendarMentions as mention (mention.startUnix + ':' + mention.endUnix)}
              <button
                class="inline-flex items-center gap-1.5 rounded-full border border-border bg-muted/40 px-3 py-1 text-sm text-foreground hover:bg-muted transition-colors"
                data-tooltip={$_('viewer.addToCalendar')}
                aria-label={`${$_('viewer.addToCalendar')}: ${mention.formatted}`}
                data-native-action="viewer.addToCalendar" onclick={() => addToCalendar(mention)}
              >
                <Icon icon="lucide:calendar-plus" class="w-4 h-4 text-muted-foreground" />
                {mention.formatted}
              </button>
            {/each}
          </div>
        {/if}

        <!-- Message Count Badge -->
        {#if conversation.messages && conversation.messages.length > 1}
          <div class="mb-4 text-sm text-muted-foreground">
            {$_('viewer.messagesInConversation', { values: { count: readerMessages.length } })}
          </div>
        {/if}

        <!-- Stacked Messages -->
        {#if conversation.messages}
          <div class="space-y-4">
            {#each visibleMessages as msg, _index (msg.id)}
              {@const isExpanded = expandedMessages.has(msg.id)}
              {@const bubble = bubbles.get(msg.id)}
              {@const isFocusedMsg = inFocusMode && focusModeKind === 'message' && focusedMessageIdInFocus === msg.id}

              <!-- Wrap each message in its own context menu -->
              <MessageContextMenu
                nativeActive={isViewerVisible && isFocused && msg.id===(focusedMessageId??getLastMessageId())}
                messageIds={(msg as any).matched === false ? [] : [msg.id]}
                accountId={msg.accountId || accountId || ''}
                conversationId={msg.threadId || threadId || ''}
                currentFolderId={folderId || ''}
                folderType={folderType || 'inbox'}
                isStarred={msg.isStarred}
                isRead={msg.isRead}
                onActionComplete={handleContextMenuActionComplete}
                onReply={openReply}
                onShowSource={() => showSource(msg.id)}
                onShowPerson={onShowPerson && personOf(msg) ? () => showPerson(msg.id) : undefined}
              >
                <div class={readerMode === 'conversation' ? `conversation-bubble-row flex items-start gap-2.5 ${bubble?.side === 'right' ? 'justify-start flex-row-reverse' : 'justify-start'}` : ''}>
                  {#if readerMode === 'conversation' && getShowViewerCircles() && !expandedHeaders.has(msg.id)}
                    {@const avatarPhoto = contactPhotos.get(msg.fromEmail)}
                    <!-- Option C (owner 2026-12-12): avatar and time ride the edge of a scrolling message. -->
                    <div class="conversation-bubble-avatar shrink-0 mt-1 self-stretch">
                      <div class="bubble-avatar-rail flex flex-col items-center gap-1">
                        {#snippet circle()}<Avatar email={msg.fromEmail} name={msg.fromName} size={40} photoData={avatarPhoto?.data} photoMediaType={avatarPhoto?.mediaType} />{/snippet}
                        {#if onShowPerson && bubble?.side !== 'right'}
                          <button type="button" class="rounded-full focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring" title={$_('person.mailWith', { values: { name: msg.fromName || msg.fromEmail } })} aria-label={$_('person.mailWith', { values: { name: msg.fromName || msg.fromEmail } })} onclick={() => showPerson(msg.id)}>{@render circle()}</button>
                        {:else}{@render circle()}{/if}
                        <span class="bubble-avatar-time text-center text-[10px] leading-tight text-muted-foreground">{formatShortDate(msg.date)}</span>
                      </div>
                    </div>
                  {/if}
                  <div
                    class="spark-message-card border rounded-lg overflow-hidden transition-all {readerMode === 'conversation' ? 'conversation-bubble ' + (bubble?.side === 'right' ? 'bubble-right' : 'bubble-left') + (getShowViewerCircles() && !expandedHeaders.has(msg.id) ? ' has-avatar-rail' : '') : ''} {focusedMessageId === msg.id ? 'border-primary ring-2 ring-primary/20' : 'border-border'}"
                    style={readerMode === 'conversation' ? bubbleStyle(msg.id, bubble?.accent) : undefined}
                    data-mail-bg={readerMode === 'conversation' && mailBackgrounds[msg.id] ? (isLightColor(mailBackgrounds[msg.id]) ? 'light' : 'dark') : undefined}
                    data-native-row data-message-id={msg.id}
                    tabindex="-1"
                    role="button"
                    aria-expanded={readerMode === 'conversation' || isExpanded}
                    onfocus={() => focusedMessageId = msg.id}
                    onblur={() => { if (focusedMessageId === msg.id) focusedMessageId = null }}
                    onkeydown={(e) => {
                      if (e.key === 'Enter' || e.key === ' ') {
                        e.preventDefault()
                        toggleCard(msg.id)
                      }
                    }}
                  >
                {#if readerMode === 'conversation'}
                  <div class="bubble-heading flex items-center gap-2 px-4 pt-2 pb-1 text-xs text-muted-foreground">
                    <LaterQueueButton onComplete={() => onActionComplete?.(false)} nativeMenu={nativeOwnsMailActions && isFocused} accountId={msg.accountId || accountId || ''} conversationId={msg.threadId || threadId || ''} variant="row" />
                    {#if bubble?.showSender && onShowPerson && bubble.side !== 'right'}
                      <button type="button" class="min-w-0 truncate font-medium text-foreground hover:underline" title={$_('person.mailWith', { values: { name: msg.fromName || msg.fromEmail } })} onkeydown={(event) => event.stopPropagation()} onclick={() => showPerson(msg.id)}>{msg.fromName || msg.fromEmail}</button>
                    {/if}
                    <button type="button" class="flex min-w-0 flex-1 items-center justify-between gap-3 text-left" aria-expanded={expandedHeaders.has(msg.id)} data-native-action="viewer.details" title={$_('viewer.messageDetails')} onkeydown={(event) => event.stopPropagation()} onclick={() => toggleHeader(msg.id)}>
                      <span class="truncate font-medium text-foreground">{bubble?.showSender && !(onShowPerson && bubble.side !== 'right') ? (msg.fromName || msg.fromEmail) : ''}</span>
                      <span class="whitespace-nowrap">{formatDate(msg.date)} <span aria-hidden="true">⌄</span></span>
                    </button>
                    {#if msg.isDraft}
                      <button type="button" class="inline-flex shrink-0 items-center gap-1 rounded px-2 py-1 text-primary hover:bg-muted" data-native-action="viewer.editDraft" title={$_('viewer.editDraft')} aria-label={$_('viewer.editDraft')} onkeydown={(event) => event.stopPropagation()} onclick={(event) => { event.stopPropagation(); onEditDraft?.(msg.id) }}>
                        <Icon icon="lucide:pencil" class="h-3.5 w-3.5" />{$_('viewer.editDraft')}
                      </button>
                    {/if}
                  </div>
                {/if}
                {#if readerMode === 'traditional' || expandedHeaders.has(msg.id)}
                <!-- Full message details remain available on request. -->
                <div
                  class="spark-message-card-header w-full flex items-start gap-3 p-4 text-left hover:bg-muted/50 transition-colors cursor-pointer {!isExpanded ? 'bg-muted/30' : ''}"
                  onclick={() => toggleCard(msg.id)}
                  onkeydown={(e) => { if (e.key === 'Enter' || e.key === ' ') toggleCard(msg.id) }}
                  onfocus={() => focusedMessageId = msg.id}
                  role="button"
                  tabindex="0"
                >
                  <!-- Sender circle (colored, with initials) -->
                  {#if getShowViewerCircles()}
                    {@const avatarPhoto = contactPhotos.get(msg.fromEmail)}
                    <Avatar
                      email={msg.fromEmail}
                      name={msg.fromName}
                      size={40}
                      photoData={avatarPhoto?.data}
                      photoMediaType={avatarPhoto?.mediaType}

                    />
                  {/if}

                  <!-- Header Info -->
                  <div class="flex-1 min-w-0">
                    <div class="flex items-center gap-2 flex-wrap">
                      {#if onShowPerson && personOf(msg)?.email === msg.fromEmail}
                        <button type="button" class="font-medium text-foreground hover:underline" title={$_('person.mailWith', { values: { name: msg.fromName || msg.fromEmail } })} onkeydown={(event) => event.stopPropagation()} onclick={(event) => { event.stopPropagation(); showPerson(msg.id) }}>{msg.fromName || $_('viewer.unknown')}</button>
                      {:else}
                        <span class="font-medium text-foreground">{msg.fromName || $_('viewer.unknown')}</span>
                      {/if}
                      <span
                        role="button"
                        tabindex="0"
                        class="text-sm text-muted-foreground hover:text-primary hover:underline cursor-pointer"
                        data-native-action="viewer.copyAddress" title={$_('viewer.copyEmail')}
                        onclick={(e) => { e.stopPropagation(); copyToClipboard(formatEmailForCopy(msg.fromName, msg.fromEmail), $_('viewer.from')) }}
                        onkeydown={(e) => { if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); e.stopPropagation(); copyToClipboard(formatEmailForCopy(msg.fromName, msg.fromEmail), $_('viewer.from')) }}}
                      >&lt;{msg.fromEmail}&gt;</span>

                      <!-- Unread indicator -->
                      {#if !msg.isRead}
                        <span class="w-2 h-2 rounded-full bg-primary flex-shrink-0"></span>
                      {/if}
                    </div>

                    {#if msg.replyTo && msg.replyTo.toLowerCase() !== msg.fromEmail.toLowerCase()}
                      <div class="text-sm text-muted-foreground flex flex-wrap items-center gap-1">
                        <span class="opacity-60">{$_('viewer.replyTo')}</span>
                        <span
                          role="button"
                          tabindex="0"
                          class="hover:text-primary hover:underline cursor-pointer text-muted-foreground"
                          data-native-action="viewer.copyAddress" title={$_('viewer.copyEmail')}
                          onclick={(e) => { e.stopPropagation(); copyToClipboard(msg.replyTo!, $_('viewer.replyTo')) }}
                          onkeydown={(e) => { if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); e.stopPropagation(); copyToClipboard(msg.replyTo!, $_('viewer.replyTo')) }}}
                        >{msg.replyTo}</span>
                      </div>
                    {/if}

                    {#if msg.toList}
                      {@const recipients = parseRecipients(msg.toList)}
                      <div class="text-sm text-muted-foreground flex flex-wrap items-center gap-1">
                        <span class="opacity-60">{$_('viewer.to')}</span>
                        {#each recipients as recipient, i (recipient.email + ':' + i)}
                          <span
                            role="button"
                            tabindex="0"
                            class="hover:text-primary hover:underline cursor-pointer text-muted-foreground"
                            data-native-action="viewer.copyAddress" title={$_('viewer.copyEmail')}
                            onclick={(e) => { e.stopPropagation(); copyToClipboard(formatEmailForCopy(recipient.name, recipient.email), $_('viewer.to')) }}
                            onkeydown={(e) => { if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); e.stopPropagation(); copyToClipboard(formatEmailForCopy(recipient.name, recipient.email), $_('viewer.to')) }}}
                          >{recipient.name || recipient.email}{i < recipients.length - 1 ? ',' : ''}</span>
                        {/each}
                      </div>
                    {/if}

                    {#if msg.ccList}
                      {@const ccRecipients = parseRecipients(msg.ccList)}
                      {#if ccRecipients.length > 0}
                        <div class="text-sm text-muted-foreground flex flex-wrap items-center gap-1">
                          <span class="opacity-60">{$_('viewer.cc')}</span>
                          {#each ccRecipients as recipient, i (recipient.email + ':' + i)}
                            <span
                              role="button"
                              tabindex="0"
                              class="hover:text-primary hover:underline cursor-pointer text-muted-foreground"
                              data-native-action="viewer.copyAddress" title={$_('viewer.copyEmail')}
                              onclick={(e) => { e.stopPropagation(); copyToClipboard(formatEmailForCopy(recipient.name, recipient.email), $_('viewer.cc')) }}
                              onkeydown={(e) => { if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); e.stopPropagation(); copyToClipboard(formatEmailForCopy(recipient.name, recipient.email), $_('viewer.cc')) }}}
                            >{recipient.name || recipient.email}{i < ccRecipients.length - 1 ? ',' : ''}</span>
                          {/each}
                        </div>
                      {/if}
                    {/if}

                    {#if msg.bccList}
                      {@const bccRecipients = parseRecipients(msg.bccList)}
                      {#if bccRecipients.length > 0}
                        <div class="text-sm text-muted-foreground flex flex-wrap items-center gap-1">
                          <span class="opacity-60">{$_('viewer.bcc')}</span>
                          {#each bccRecipients as recipient, i (recipient.email + ':' + i)}
                            <span
                              role="button"
                              tabindex="0"
                              class="hover:text-primary hover:underline cursor-pointer text-muted-foreground"
                              data-native-action="viewer.copyAddress" title={$_('viewer.copyEmail')}
                              onclick={(e) => { e.stopPropagation(); copyToClipboard(formatEmailForCopy(recipient.name, recipient.email), $_('viewer.bcc')) }}
                              onkeydown={(e) => { if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); e.stopPropagation(); copyToClipboard(formatEmailForCopy(recipient.name, recipient.email), $_('viewer.bcc')) }}}
                            >{recipient.name || recipient.email}{i < bccRecipients.length - 1 ? ',' : ''}</span>
                          {/each}
                        </div>
                      {/if}
                    {/if}

                    {#if !isExpanded}
                      <!-- Show snippet when collapsed -->
                      <p class="text-sm text-muted-foreground truncate mt-1">
                        {msg.snippet || ''}
                      </p>
                    {/if}
                  </div>

                  <div class="flex shrink-0 items-center gap-1" role="group" aria-label={$_('shortcuts.group.messageActions')}>
                    <LaterQueueButton onComplete={() => onActionComplete?.(false)} nativeMenu={nativeOwnsMailActions && isFocused} accountId={msg.accountId || accountId || ''} conversationId={msg.threadId || threadId || ''} />
                  </div>
                  <!-- Date, edit button (drafts), and expand icon -->
                  <div class="flex flex-col items-end gap-1 flex-shrink-0">
                    <div class="flex items-center gap-2">
                      <span class="text-sm text-muted-foreground">
                        {formatDate(msg.date)}
                      </span>
                      {#if msg.isDraft}
                        <button
                          class="p-1 rounded hover:bg-muted transition-colors"
                          data-native-action="viewer.editDraft" title={$_('viewer.editDraft')}
                          onclick={(e) => { e.stopPropagation(); onEditDraft?.(msg.id) }}
                        >
                          <Icon icon="lucide:pencil" class="w-4 h-4 text-muted-foreground" />
                        </button>
                      {/if}
                      <button
                        class="p-1 rounded hover:bg-muted transition-colors"
                        title={isFocusedMsg ? $_('viewer.exitFocus') : $_('viewer.focusMessage')}
                        onclick={(e) => { e.stopPropagation(); onToggleMessageFocus?.(msg.id) }}
                      >
                        <Icon icon={isFocusedMsg ? 'lucide:locate-fixed' : 'lucide:crosshair'} class="w-4 h-4 text-muted-foreground" />
                      </button>
                      <button
                        class="p-1 rounded hover:bg-muted transition-colors"
                        title={$_('viewer.printMessage')}
                        aria-label={$_('viewer.printMessage')}
                        onclick={(e) => { e.stopPropagation(); void printMessages([msg]) }}
                      >
                        <Icon icon="lucide:printer" class="w-4 h-4 text-muted-foreground" />
                      </button>
                      <Icon
                        icon={isExpanded ? 'lucide:chevron-up' : 'lucide:chevron-down'}
                        class="w-5 h-5 text-muted-foreground"
                      />
                    </div>
                    {#if getDarkMailContent() && getIsDarkActive()}
                      <button
                        class="text-xs leading-none px-1.5 py-0.5 rounded hover:bg-muted transition-colors"
                        data-native-action="viewer.messageTheme" title={shouldDarkenMessage(msg.id) ? $_('viewer.darkMailToLight') : $_('viewer.darkMailToDark')}
                        onclick={(e) => { e.stopPropagation(); toggleDarkMailOverride(msg.id) }}
                      >
                        {shouldDarkenMessage(msg.id) ? '☀️' : '🌛'}
                      </button>
                    {/if}
                  </div>
                </div>

                {/if}
                <!-- Message Body (visible when expanded) -->
                {#if isExpanded || readerMode === 'conversation'}
                  <div class="px-4 pb-4 pt-0">
                    <div class={readerMode === 'traditional' ? 'ml-13 pl-3 border-l-2 border-border' : ''}>
                      <!-- Read Receipt Banner -->
                      {#if shouldShowReadReceiptBanner(msg) && readReceiptPolicy === 'ask'}
                        <div class="flex items-center justify-between gap-3 px-3 py-2 mb-4 bg-blue-50 dark:bg-blue-950/30 border border-blue-200 dark:border-blue-800 rounded-md">
                          <div class="flex items-center gap-2 text-sm text-blue-700 dark:text-blue-300">
                            <Icon icon="lucide:mail-check" class="w-4 h-4 flex-shrink-0" />
                            <span>{$_('viewer.readReceiptRequested')}</span>
                          </div>
                          <div class="flex items-center gap-2">
                            <button
                              data-native-action="viewer.receipt" onclick={() => handleSendReadReceipt(msg.id, msg.accountId)}
                              disabled={sendingReadReceipt.has(msg.id)}
                              class="px-3 py-1 text-xs font-medium text-white bg-blue-600 hover:bg-blue-700 rounded transition-colors disabled:opacity-50"
                            >
                              {#if sendingReadReceipt.has(msg.id)}
                                <Icon icon="lucide:loader-circle" class="w-3 h-3 animate-spin" />
                              {:else}
                                {$_('viewer.sendReceipt')}
                              {/if}
                            </button>
                            <button
                              data-native-action="viewer.ignoreReceipt" onclick={() => handleIgnoreReadReceipt(msg.id, msg.accountId)}
                              class="px-3 py-1 text-xs font-medium text-blue-700 dark:text-blue-300 hover:bg-blue-100 dark:hover:bg-blue-900/50 rounded transition-colors"
                            >
                              {$_('viewer.ignoreReceipt')}
                            </button>
                          </div>
                        </div>
                      {:else if shouldShowReadReceiptBanner(msg) && readReceiptPolicy === 'always' && sendingReadReceipt.has(msg.id)}
                        <div class="flex items-center gap-2 px-3 py-2 mb-4 bg-green-50 dark:bg-green-950/30 border border-green-200 dark:border-green-800 rounded-md text-sm text-green-700 dark:text-green-300">
                          <Icon icon="lucide:loader-circle" class="w-4 h-4 animate-spin" />
                          <span>{$_('viewer.sendingReadReceipt')}</span>
                        </div>
                      {/if}

                      <!-- S/MIME Loading Spinner (on-view processing) -->
                      {#if smimeLoading.has(msg.id)}
                        <div class="flex items-center gap-2 px-3 py-2 mb-4 bg-muted/50 border border-border rounded-md text-sm text-muted-foreground">
                          <Icon icon="lucide:loader-circle" class="w-4 h-4 animate-spin flex-shrink-0" />
                          <span>{$_('viewer.processingSMIME')}</span>
                        </div>
                      {/if}

                      <!-- S/MIME Encryption Banner -->
                      {#if smimeResults[msg.id]?.smimeEncrypted}
                        <div class="flex items-center gap-2 px-3 py-2 mb-4 bg-blue-50 dark:bg-blue-950/30 border border-blue-200 dark:border-blue-800 rounded-md text-sm text-blue-700 dark:text-blue-300">
                          <Icon icon="lucide:lock-keyhole" class="w-4 h-4 flex-shrink-0" />
                          <span>{$_('viewer.smimeEncryptedWith')}</span>
                        </div>
                      {/if}

                      <!-- S/MIME Signature Banner (on-view result for S/MIME messages, cached for non-S/MIME) -->
                      {#if (msg.hasSMIME ? smimeResults[msg.id]?.smimeStatus : msg.smimeStatus) === 'signed'}
                        <div class="flex items-center gap-2 px-3 py-2 mb-4 bg-green-50 dark:bg-green-950/30 border border-green-200 dark:border-green-800 rounded-md text-sm text-green-700 dark:text-green-300">
                          <Icon icon="lucide:shield-check" class="w-4 h-4 flex-shrink-0" />
                          <span>{$_('viewer.smimeSignedBy', { values: { email: (msg.hasSMIME ? smimeResults[msg.id]?.smimeSignerEmail : msg.smimeSignerEmail) || (msg.hasSMIME ? smimeResults[msg.id]?.smimeSignerSubject : msg.smimeSignerSubject) || $_('viewer.unknown').toLowerCase() } })}</span>
                        </div>
                      {:else if (msg.hasSMIME ? smimeResults[msg.id]?.smimeStatus : msg.smimeStatus) === 'unknown_signer'}
                        <div class="flex items-center gap-2 px-3 py-2 mb-4 bg-amber-50 dark:bg-amber-950/30 border border-amber-200 dark:border-amber-800 rounded-md text-sm text-amber-700 dark:text-amber-300">
                          <Icon icon="lucide:shield-alert" class="w-4 h-4 flex-shrink-0" />
                          <span>{$_('viewer.smimeUnknownSigner', { values: { email: (msg.hasSMIME ? smimeResults[msg.id]?.smimeSignerEmail : msg.smimeSignerEmail) || (msg.hasSMIME ? smimeResults[msg.id]?.smimeSignerSubject : msg.smimeSignerSubject) || $_('viewer.unknown').toLowerCase() } })}</span>
                        </div>
                      {:else if (msg.hasSMIME ? smimeResults[msg.id]?.smimeStatus : msg.smimeStatus) === 'self_signed'}
                        <div class="flex items-center gap-2 px-3 py-2 mb-4 bg-amber-50 dark:bg-amber-950/30 border border-amber-200 dark:border-amber-800 rounded-md text-sm text-amber-700 dark:text-amber-300">
                          <Icon icon="lucide:shield-alert" class="w-4 h-4 flex-shrink-0" />
                          <span>{$_('viewer.smimeSelfSigned', { values: { email: (msg.hasSMIME ? smimeResults[msg.id]?.smimeSignerEmail : msg.smimeSignerEmail) || (msg.hasSMIME ? smimeResults[msg.id]?.smimeSignerSubject : msg.smimeSignerSubject) || $_('viewer.unknown').toLowerCase() } })}</span>
                        </div>
                      {:else if (msg.hasSMIME ? smimeResults[msg.id]?.smimeStatus : msg.smimeStatus) === 'expired_cert'}
                        <div class="flex items-center gap-2 px-3 py-2 mb-4 bg-red-50 dark:bg-red-950/30 border border-red-200 dark:border-red-800 rounded-md text-sm text-red-700 dark:text-red-300">
                          <Icon icon="lucide:shield-off" class="w-4 h-4 flex-shrink-0" />
                          <span>{$_('viewer.smimeExpiredCert', { values: { email: (msg.hasSMIME ? smimeResults[msg.id]?.smimeSignerEmail : msg.smimeSignerEmail) || (msg.hasSMIME ? smimeResults[msg.id]?.smimeSignerSubject : msg.smimeSignerSubject) || $_('viewer.unknown').toLowerCase() } })}</span>
                        </div>
                      {:else if (msg.hasSMIME ? smimeResults[msg.id]?.smimeStatus : msg.smimeStatus) === 'invalid'}
                        <div class="flex items-center gap-2 px-3 py-2 mb-4 bg-red-50 dark:bg-red-950/30 border border-red-200 dark:border-red-800 rounded-md text-sm text-red-700 dark:text-red-300">
                          <Icon icon="lucide:shield-off" class="w-4 h-4 flex-shrink-0" />
                          <span>{$_('viewer.smimeInvalid')}</span>
                        </div>
                      {:else if (msg.hasSMIME ? smimeResults[msg.id]?.smimeStatus : msg.smimeStatus) === 'decrypt_failed'}
                        <div class="flex items-center gap-2 px-3 py-2 mb-4 bg-red-50 dark:bg-red-950/30 border border-red-200 dark:border-red-800 rounded-md text-sm text-red-700 dark:text-red-300">
                          <Icon icon="lucide:lock-open" class="w-4 h-4 flex-shrink-0" />
                          <span>{$_('viewer.smimeDecryptFailed')}</span>
                        </div>
                      {/if}

                      <!-- PGP Loading Spinner (on-view processing) -->
                      {#if pgpLoading.has(msg.id)}
                        <div class="flex items-center gap-2 px-3 py-2 mb-4 bg-muted/50 border border-border rounded-md text-sm text-muted-foreground">
                          <Icon icon="lucide:loader-circle" class="w-4 h-4 animate-spin flex-shrink-0" />
                          <span>{$_('viewer.processingPGP')}</span>
                        </div>
                      {/if}

                      <!-- PGP Encryption Banner -->
                      {#if pgpResults[msg.id]?.pgpEncrypted}
                        <div class="flex items-center gap-2 px-3 py-2 mb-4 bg-blue-50 dark:bg-blue-950/30 border border-blue-200 dark:border-blue-800 rounded-md text-sm text-blue-700 dark:text-blue-300">
                          <Icon icon="lucide:lock-keyhole" class="w-4 h-4 flex-shrink-0" />
                          <span>{$_('viewer.pgpEncryptedWith')}</span>
                        </div>
                      {/if}

                      <!-- PGP Signature Banner -->
                      {#if pgpResults[msg.id]?.pgpStatus === 'signed'}
                        <div class="flex items-center gap-2 px-3 py-2 mb-4 bg-green-50 dark:bg-green-950/30 border border-green-200 dark:border-green-800 rounded-md text-sm text-green-700 dark:text-green-300">
                          <Icon icon="lucide:key-round" class="w-4 h-4 flex-shrink-0" />
                          <span>{$_('viewer.pgpSignedBy', { values: { email: pgpResults[msg.id]?.pgpSignerEmail || $_('viewer.unknown').toLowerCase() } })}</span>
                        </div>
                      {:else if pgpResults[msg.id]?.pgpStatus === 'unknown_key'}
                        <div class="flex items-center gap-2 px-3 py-2 mb-4 bg-amber-50 dark:bg-amber-950/30 border border-amber-200 dark:border-amber-800 rounded-md text-sm text-amber-700 dark:text-amber-300">
                          <Icon icon="lucide:key-round" class="w-4 h-4 flex-shrink-0" />
                          <span>{$_('viewer.pgpUnknownKey', { values: { keyId: pgpResults[msg.id]?.pgpSignerKeyId || '' } })}</span>
                        </div>
                      {:else if pgpResults[msg.id]?.pgpStatus === 'expired_key'}
                        <div class="flex items-center gap-2 px-3 py-2 mb-4 bg-amber-50 dark:bg-amber-950/30 border border-amber-200 dark:border-amber-800 rounded-md text-sm text-amber-700 dark:text-amber-300">
                          <Icon icon="lucide:key-round" class="w-4 h-4 flex-shrink-0" />
                          <span>{$_('viewer.pgpExpiredKey', { values: { email: pgpResults[msg.id]?.pgpSignerEmail || $_('viewer.unknown').toLowerCase() } })}</span>
                        </div>
                      {:else if pgpResults[msg.id]?.pgpStatus === 'revoked_key'}
                        <div class="flex items-center gap-2 px-3 py-2 mb-4 bg-red-50 dark:bg-red-950/30 border border-red-200 dark:border-red-800 rounded-md text-sm text-red-700 dark:text-red-300">
                          <Icon icon="lucide:key-round" class="w-4 h-4 flex-shrink-0" />
                          <span>{$_('viewer.pgpRevokedKey', { values: { email: pgpResults[msg.id]?.pgpSignerEmail || $_('viewer.unknown').toLowerCase() } })}</span>
                        </div>
                      {:else if pgpResults[msg.id]?.pgpStatus === 'invalid'}
                        <div class="flex items-center gap-2 px-3 py-2 mb-4 bg-red-50 dark:bg-red-950/30 border border-red-200 dark:border-red-800 rounded-md text-sm text-red-700 dark:text-red-300">
                          <Icon icon="lucide:key-round" class="w-4 h-4 flex-shrink-0" />
                          <span>{$_('viewer.pgpInvalid')}</span>
                        </div>
                      {:else if pgpResults[msg.id]?.pgpStatus === 'decrypt_failed'}
                        <div class="flex items-center gap-2 px-3 py-2 mb-4 bg-red-50 dark:bg-red-950/30 border border-red-200 dark:border-red-800 rounded-md text-sm text-red-700 dark:text-red-300">
                          <Icon icon="lucide:lock-open" class="w-4 h-4 flex-shrink-0" />
                          <span>{$_('viewer.pgpDecryptFailed')}</span>
                        </div>
                      {/if}

                      <!-- Body (use on-view result for S/MIME or PGP messages) -->
                      <div class="mb-4">
                        {#if (msg as any).bodyFetched === false && !msg.bodyHtml && !msg.bodyText}
                          {#if bodyFetchErrors[msg.id]}
                            <div class="py-4 text-sm" role="status">
                              <p class="text-muted-foreground">{$_('viewer.contentDownloadFailed')}</p>
                              <button type="button" class="mt-2 text-primary hover:underline" onclick={() => void fetchUnfetchedBodies([msg])}>{$_('common.retry')}</button>
                            </div>
                          {:else}
                            <div class="flex items-center gap-2 text-muted-foreground text-sm italic py-4">
                              <Icon icon="lucide:loader-circle" class="w-4 h-4 animate-spin" />
                              {$_('viewer.downloadingContent')}
                            </div>
                          {/if}
                        {:else if (msg.hasSMIME && !smimeResults[msg.id] && smimeLoading.has(msg.id)) || (msg.hasPGP && !pgpResults[msg.id] && pgpLoading.has(msg.id))}
                          <!-- Show placeholder while processing -->
                          <div class="text-muted-foreground text-sm italic py-4">{$_('viewer.decryptingMessage')}</div>
                        {:else}
                          <ConversationMessage
                            bind:this={emailBodyRefs[msg.id]}
                            conversationId={msg.threadId || threadId || ''}
                            messageId={msg.cachedBodySourceId || msg.id}
                            accountId={msg.accountId}
                            extractable={canExtract(msg)}
                            mode={readerMode}
                            bodyHtml={msg.hasPGP && pgpResults[msg.id] ? pgpResults[msg.id].bodyHtml : msg.hasSMIME && smimeResults[msg.id] ? smimeResults[msg.id].bodyHtml : msg.bodyHtml}
                            bodyText={msg.hasPGP && pgpResults[msg.id] ? pgpResults[msg.id].bodyText : msg.hasSMIME && smimeResults[msg.id] ? smimeResults[msg.id].bodyText : msg.bodyText}
                            fromEmail={msg.fromEmail}
                            onCompose={onComposeToAddress}
                            onImagesLoaded={() => messagesWithImagesLoaded.add(msg.id)}
                            encryptedInlineAttachments={pgpResults[msg.id]?.inlineAttachments ?? smimeResults[msg.id]?.inlineAttachments}
                            darken={shouldDarkenMessage(msg.id)}
                            onBackground={(color) => { if (mailBackgrounds[msg.id] !== color) mailBackgrounds[msg.id] = color }}
                          />
                        {/if}
                      </div>

                      {#if readerMode === 'conversation' && reactions.groups.has(msg.id)}
                        <div class="flex flex-wrap gap-2 mt-2" aria-label={$_('viewer.reactions')}>
                          {#each reactions.groups.get(msg.id) || [] as group (group.emoji)}
                            <button type="button" class="inline-flex items-center gap-1 rounded-full border border-border bg-background/60 px-2 py-1 text-sm hover:bg-muted"
                              data-reaction-chip aria-expanded={group.messages.every(message => revealedReactions.has(message.id))}
                              aria-label={`${$_('viewer.showReactionMessages')}: ${group.emoji} ${group.messages.map(message => message.fromName || message.fromEmail).join(', ')}`}
                              title={group.messages.map(message => message.fromName || message.fromEmail).join(', ')}
                              onkeydown={(event) => event.stopPropagation()}
                              onclick={() => toggleReactionMessages(group.messages.map(message => message.id))}>
                              <span>{group.emoji}</span><span>{group.messages.length}</span>
                            </button>
                          {/each}
                        </div>
                      {/if}

                      <!-- Attachments -->
                      {#if msg.hasAttachments || (pgpResults[msg.id]?.attachments?.length ?? 0) > 0 || (smimeResults[msg.id]?.attachments?.length ?? 0) > 0}
                        <div class="border-t border-border pt-4 mt-4">
                          <h3 class="text-sm font-medium text-foreground mb-3 flex items-center gap-2">
                            <Icon icon="lucide:paperclip" class="w-4 h-4" />
                            {$_('viewer.attachments')}
                          </h3>
                          <AttachmentList
                            accountId={msg.accountId || accountId || ''}
                            messageId={msg.cachedBodySourceId || msg.id}
                            encryptedAttachments={pgpResults[msg.id]?.attachments ?? smimeResults[msg.id]?.attachments}
                          />
                        </div>
                      {/if}

                      {#if readerMode === 'traditional'}
                      <div class="border-t border-border pt-4 mt-4">
                        <button onclick={() => showSource(msg.id)} class="flex items-center gap-2 text-sm text-muted-foreground hover:text-foreground transition-colors">
                          <Icon icon="lucide:code" class="w-4 h-4" />
                          {$_('viewer.viewSource')}
                        </button>
                      </div>
                      {/if}
                    </div>
                  </div>
                {/if}
                  </div>
                </div>
              </MessageContextMenu>
            {/each}
          </div>
        {/if}
        {#if !(inFocusMode && focusModeKind === 'message')}
          {#each scheduledReplies as item (item.job.id)}
            <div class="mt-4"><ScheduledBubble {item} beside={readerMode === 'conversation' && getShowViewerCircles()} when={formatDate(item.job.dueAt)} onEdit={editScheduledReply} onChanged={() => void loadScheduledReplies()} /></div>
          {/each}
        {/if}
        {#if inlineReplyTarget && inlineReplyTarget.threadId === (threadId || '')}
          <div data-inline-reply>
            {#key `${inlineReplyTarget.threadId}:${inlineReplyTarget.messageId}:${inlineReplyTarget.mode}`}
              <InlineReply
                accountId={inlineReplyTarget.accountId}
                messageId={inlineReplyTarget.messageId}
                mode={inlineReplyTarget.mode}
                imagesLoaded={inlineReplyTarget.imagesLoaded}
                onClose={() => (inlineReplyTarget = null)}
                onSent={handleInlineReplySent}
                onFallback={() => { if (inlineReplyTarget) fallbackInlineReply(inlineReplyTarget) }}
              />
            {/key}
          </div>
        {/if}
      </div>
    </div>
    </div>
  {/if}
</div>

<!-- Move / copy folder picker for the open conversation (`v` / Alt+M / Alt+C) -->
<FolderPickerDialog
  bind:open={showFolderPicker}
  title={$_(folderPickerMode === 'move' ? 'shortcuts.action.moveTo' : 'shortcuts.action.copyTo')}
  initialAccountId={accountId || ''}
  {accounts}
  excludeFolderId={folderId || ''}
  onSelect={handleFolderSelected}
/>

{#if sourceOf}
  <MessageSourceDialog message={sourceOf} accountId={sourceOf.accountId || accountId || ''} onClose={() => { sourceOf = null }} />
{/if}

<!-- Permanent Delete Confirmation Dialog -->
<ConfirmDialog
  bind:open={showDeleteConfirm}
  title={$_('viewer.deleteConversationTitle')}
  description={$_('viewer.deleteConversationDescription')}
  confirmLabel={$_('shortcuts.action.deletePermanently')}
  variant="destructive"
  onConfirm={handleConfirmPermanentDelete}
  onCancel={() => showDeleteConfirm = false}
/>


<style>
  .conversation-bubble-row {
    width: 100%;
  }
  .conversation-bubble {
    --bubble-accent: var(--muted-foreground);
    --bubble-fill: color-mix(in srgb, var(--bubble-accent) 12%, var(--surface-raised));
    position: relative;
    overflow: visible;
    width: min(82%, 76rem);
    max-width: calc(100% - 3.125rem);
    min-width: 0;
    border-radius: var(--radius-lg);
    background: var(--bubble-fill) !important;
    border-color: color-mix(in srgb, var(--bubble-accent) 30%, var(--border));
  }
  .conversation-bubble.bubble-right {
    --bubble-accent: var(--primary);
    --bubble-fill: color-mix(in srgb, var(--bubble-accent) 13%, var(--surface-raised));
  }
  .conversation-bubble::after {
    content: '';
    position: absolute;
    top: 14px;
    width: 16px;
    height: 16px;
    background: var(--bubble-fill);
    transform: rotate(45deg);
    pointer-events: none;
  }
  .conversation-bubble.bubble-left::after {
    left: -9px;
    border-left: 1px solid var(--border);
    border-bottom: 1px solid var(--border);
  }
  .conversation-bubble.bubble-right::after {
    right: -9px;
    border-top: 1px solid var(--border);
    border-right: 1px solid var(--border);
  }
  /* The bubble took a light mail's colour: dark heading text on it. */
  .conversation-bubble[data-mail-bg="light"] .bubble-heading { color: #3b4249; }
  @media (max-width: 800px) { .conversation-bubble { width: 90%; } }
  /* Option C (owner 2026-12-12): the avatar and time travel down the edge of
     a scrolling message, just below the pinned thread header. */
  .bubble-avatar-rail {
    position: sticky;
    top: calc(var(--thread-head-height, 0px) + 0.5rem);
  }
  .bubble-avatar-time { max-width: 3.25rem; }
  /* #448: without an avatar rail, the sender line stays visible instead. */
  .conversation-bubble:not(.has-avatar-rail) .bubble-heading {
    position: sticky;
    top: var(--thread-head-height, 0px);
    z-index: 1;
    background: var(--bubble-fill);
    border-radius: var(--radius-lg) var(--radius-lg) 0 0;
  }
  .viewer-toolbar-action :global(svg) {
    transition: color 150ms ease, transform 150ms ease;
  }

  .viewer-toolbar-action:hover :global(svg),
  .viewer-toolbar-action:focus-visible :global(svg) {
    color: var(--foreground);
  }

  /* Viewer toolbar tooltips */
  .viewer-toolbar-action {
    position: relative;
  }

  .viewer-toolbar-action::after {
    content: attr(data-tooltip);
    position: absolute;
    left: 50%;
    top: calc(100% + 0.5rem);
    z-index: 100;
    transform: translate(-50%, -3px);
    width: max-content;
    max-width: 14rem;
    padding: 0.35rem 0.55rem;
    border: 1px solid var(--border);
    border-radius: 0.4rem;
    background: var(--popover);
    color: var(--popover-foreground);
    box-shadow: 0 8px 24px rgb(0 0 0 / 0.3);
    font-size: 0.72rem;
    font-weight: 500;
    line-height: 1rem;
    white-space: nowrap;
    opacity: 0;
    visibility: hidden;
    pointer-events: none;
    transition:
      opacity 120ms ease,
      transform 120ms ease,
      visibility 120ms ease;
  }

  .viewer-toolbar-action:hover::after,
  .viewer-toolbar-action:focus-visible::after {
    opacity: 1;
    visibility: visible;
    transform: translate(-50%, 0);
  }

</style>

{#if showFilterDialog}
  <FilterDialog bind:open={showFilterDialog} messageId={filterMessageId} accountId={accountId || ''} />
{/if}
