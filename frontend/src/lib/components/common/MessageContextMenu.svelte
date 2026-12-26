<script lang="ts">
  import { onMount } from 'svelte'
  import { openComposers, registerMenuAction } from '$lib/nativeMenu'
  import Icon from '@iconify/svelte'
  import { laterQueue as replyLaterQueue } from '$lib/stores/later.svelte'
  import { laterQueue as readLaterQueue, undoLaterChange } from '$lib/stores/later.svelte'
  import { ContextMenu as ContextMenuPrimitive } from 'bits-ui'
  import {
    ContextMenuContent,
    ContextMenuItem,
    ContextMenuSeparator,
  } from '$lib/components/ui/context-menu'
  import {
    GetAccounts,
    MarkAsRead,
    MarkAsUnread,
    Star,
    Unstar,
    MoveToInboxWithUndo,
    TrashWithUndo,
    MarkAsSpamWithUndo,
    MarkAsNotSpamWithUndo,
    DeletePermanently,
    CopyToFolder,
    ResolveMailActionTarget,
    UndoOperation,
    UnsnoozeConversationWithUndo,
  } from '../../../../wailsjs/go/app/App'
  import { archiveWithUndo, moveWithUndo } from '$lib/actions/actingFolder'
  // @ts-ignore - wailsjs path
  import { account, operations } from '../../../../wailsjs/go/models'
  import { toasts } from '$lib/stores/toast'
  import { ConfirmDialog } from '$lib/components/ui/confirm-dialog'
  import FolderPickerDialog from './FolderPickerDialog.svelte'
  import SnoozeDialog from './SnoozeDialog.svelte'
  import FilterDialog from './FilterDialog.svelte'
  import type { Snippet } from 'svelte'
  import { _ } from '$lib/i18n'
  import { dialogGuardOpen, dialogGuardClose } from '$lib/stores/dialogGuard'
  import { runMessageMutation } from '$lib/components/list/mutationInFlight'
  import { messageAnimations, type MessageAnimationKind } from '$lib/stores/messageAnimations.svelte'
  import ShortcutHint from '$lib/components/shortcuts/ShortcutHint.svelte'
  import { publishUndoOperationCompleted, publishUndoOperationCreated } from '$lib/components/list/undoMutationEvents'

  interface Props {
    nativeActive?: boolean
    laterActionsEnabled?: boolean
    laterTargets?: { accountId: string; conversationId: string }[]
    conversationId?: string
    messageIds: string[]
    replyMessageId?: string
    accountId: string
    currentFolderId: string
    folderType: string
    isStarred: boolean
    isRead: boolean
    onActionComplete?: (autoSelectNext?: boolean, actedThreadIds?: string[], actedMessageIds?: string[]) => void
    /** Shows the message's source; absent where one message is not the target. */
    onShowSource?: () => void
    /** Shows the mail with the message's sender or recipient in the list. */
    onShowPerson?: () => void
    onReply?: (mode: 'reply' | 'reply-all' | 'forward', messageId: string) => void
    // Opens this conversation in a new tab (single conversation only).
    onOpenInTab?: () => void
    onOpenChange?: (open: boolean) => void
    children?: Snippet
  }

  let {
    nativeActive = false,
    laterActionsEnabled = true,
    laterTargets,
    conversationId,
    messageIds,
    replyMessageId,
    accountId,
    currentFolderId,
    folderType,
    isStarred,
    isRead,
    onActionComplete,
    onReply,
    onShowSource,
    onShowPerson,
    onOpenInTab,
    onOpenChange,
    children,
  }: Props = $props()

  const queueTargets = $derived(laterTargets ?? (conversationId ? [{ accountId, conversationId }] : []))
  const allReadLater = $derived(queueTargets.length > 0 && queueTargets.every(ref => readLaterQueue.has(ref.accountId, ref.conversationId)))
  const laterBusy = $derived(queueTargets.some(ref => readLaterQueue.isBusy(ref.accountId, ref.conversationId) || replyLaterQueue.isBusy(ref.accountId, ref.conversationId)))

  // Accounts list — passed to FolderPickerDialog for its account dropdown.
  // Loaded lazily when the context menu opens.
  let accounts = $state<account.Account[]>([])
  let accountsLoaded = $state(false)
  let accountsLoading = $state(false)
  let showSnoozeDialog = $state(false)
  let showFilterDialog = $state(false)
  const snoozeTargets = $derived(conversationId ? [{ accountId, conversationId }] : [])

  // Permanent delete confirmation
  let showDeleteConfirm = $state(false)

  // Folder picker dialog state
  let showFolderPicker = $state(false)
  let folderPickerMode = $state<'move' | 'copy'>('move')

  // Every row of the list has this menu, so its dialogs are made when one is
  // first opened. They stay after that: what they started may still end in them.
  let dialogsMade = $state(false)
  $effect.pre(() => { if (showSnoozeDialog || showDeleteConfirm || showFolderPicker) dialogsMade = true })

  // Track dialog open/close to prevent background reloads from dismissing dialogs
  $effect(() => {
    if (showFolderPicker) {
      dialogGuardOpen()
      return () => dialogGuardClose()
    }
  })

  $effect(() => {
    if (showDeleteConfirm) {
      dialogGuardOpen()
      return () => dialogGuardClose()
    }
  })

  // Computed values
  const isTrashFolder = $derived(folderType === 'trash')
  const isSpamFolder = $derived(folderType === 'spam')
  const isSingleMessage = $derived(messageIds.length === 1)
  const replyTargetMessageId = $derived(replyMessageId || (isSingleMessage ? messageIds[0] : ''))
  const canReply = $derived(Boolean(replyTargetMessageId && onReply))
  const undoInFlight = new Set<string>()

  async function resolveActionMessages(): Promise<string[]> {
    if (!messageIds.length) return []
    if (!accountId) throw new Error('Cannot validate a message action without its account')
    const messages = messageIds.map((messageId) => ({ accountId, messageId }))
    return ResolveMailActionTarget(operations.Target.createFrom({
      kind: messages.length === 1 ? 'message' : 'matched_messages',
      messages,
    }))
  }

  // Load accounts when context menu opens (used by FolderPickerDialog's dropdown)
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

  // Handle menu open
  function handleOpenChange(open: boolean) {
    if (open) {
      loadAccounts()
      void replyLaterQueue.load().catch(() => {})
      void readLaterQueue.load().catch(() => {})
    }
    onOpenChange?.(open)
  }

  function showTargetedUndoToast(message: string, operationID: string, action: string, undoable = true) {
    const canUndo = undoable && typeof operationID === 'string' && operationID.length > 0
    if (canUndo) publishUndoOperationCreated(operationID, messageIds, action)
    let toastId = ''
    const actions = canUndo
      ? [{ label: $_('common.undo'), onClick: () => { void handleTargetedUndo(toastId, operationID) } }]
      : []
    toastId = toasts.success(message, actions)
  }

  async function handleTargetedUndo(toastId: string, operationID: string) {
    if (!operationID || undoInFlight.has(operationID)) return
    undoInFlight.add(operationID)
    toasts.replace(toastId, { message: $_('toast.undoing'), actions: [], duration: 20_000 })
    try {
      const description = await UndoOperation(operationID)
      publishUndoOperationCompleted(operationID)
      toasts.replace(toastId, {
        message: $_('toast.undone', { values: { description } }),
        type: 'success',
        actions: [],
        duration: 4000,
      })
    } catch (err) {
      console.error('Undo failed:', err)
      toasts.replace(toastId, {
        message: $_('toast.undoFailed'),
        type: 'error',
        actions: [],
        duration: 6000,
      })
    } finally {
      undoInFlight.delete(operationID)
    }
  }

  async function toggleLater(kind: 'readLater' | 'replyLater') {
    const targets = queueTargets.map(ref => ({ ...ref }))
    if (!laterActionsEnabled || laterBusy || targets.length === 0) return
    try {
      const queue = readLaterQueue
      await queue.load()
      const inQueue = !targets.every(ref => queue.has(ref.accountId, ref.conversationId))
      let failures = 0
      for (const ref of targets) {
        try {
          const result = await readLaterQueue.setWithUndo(ref.accountId, ref.conversationId, inQueue)
          if (result?.changed) toasts.success($_(`${kind}.${inQueue ? 'added' : 'removed'}`), result.operationId ? [{
            label: $_('common.undo'), onClick: () => { void undoLaterChange(result).then(() => onActionComplete?.(false)).catch(() => toasts.error($_('toast.undoFailed'))) },
          }] : undefined)
        } catch { failures += 1 }
      }
      onActionComplete?.(false)
      if (failures > 0) toasts.error($_(`${kind}.failed`))
    } catch (err) { toasts.error(`${$_(`${kind}.failed`)}: ${String(err)}`) }
  }

  async function handleUnsnooze() {
    if (!conversationId) return
    try {
      const result = await UnsnoozeConversationWithUndo(accountId, conversationId)
      if (result.changed) {
        toasts.success($_('snooze.restored'), result.operationId ? [{
          label: $_('common.undo'),
          onClick: () => { void UndoOperation(result.operationId).catch(() => toasts.error($_('toast.undoFailed'))) },
        }] : undefined)
      }
      onActionComplete?.(true, undefined, messageIds)
    } catch (err) { toasts.error(`${$_('snooze.failed')}: ${String(err)}`) }
  }

  onMount(()=>registerMenuAction('mail.unsnooze',handleUnsnooze,()=>nativeActive&&folderType==='snoozed'&&!!conversationId&&!openComposers().length))

  // Action handlers
  async function handleReply() {
    if (canReply && onReply) {
      onReply('reply', replyTargetMessageId)
    }
  }

  async function handleReplyAll() {
    if (canReply && onReply) {
      onReply('reply-all', replyTargetMessageId)
    }
  }

  async function handleForward() {
    if (canReply && onReply) {
      onReply('forward', replyTargetMessageId)
    }
  }

  /** The rows leave the list when the action starts; a failure brings them back. */
  async function runRemoval(ids: string[], kind: MessageAnimationKind, mutation: () => Promise<void>) {
    messageAnimations.startRemoval(ids, kind)
    try {
      await runMessageMutation(ids, mutation)
    } catch (err) {
      messageAnimations.finishRemoval(ids)
      throw err
    } finally {
      messageAnimations.settleRemoval(ids)
    }
  }

  async function handleMoveToInbox() {
    try {
      const targetIds = await resolveActionMessages()
      await runRemoval(targetIds, 'move', async () => {
        const result = await MoveToInboxWithUndo(targetIds)
        if (result.coalesced) return
        showTargetedUndoToast($_('toast.movedTo', { values: { folder: $_('sidebar.inbox') } }), result.operationId, 'move-to-inbox')
        onActionComplete?.(true, undefined, messageIds)
      })
    } catch (err) {
      console.error('Move to inbox failed:', err)
      toasts.error(`${$_('toast.failedToMove')}: ${String(err)}`)
    }
  }

  async function handleArchive() {
    try {
      const targetIds = await resolveActionMessages()
      await runRemoval(targetIds, 'archive', async () => {
        const result = await archiveWithUndo(targetIds)
        if (result.coalesced) return
        showTargetedUndoToast($_('toast.archived'), result.operationId, 'archive')
        onActionComplete?.(true, undefined, messageIds)
      })
    } catch (err) {
      console.error('Archive failed:', err)
      toasts.error($_('toast.failedToArchive'))
    }
  }

  async function handleArchiveAndMarkRead() {
    let archived = false
    try {
      const targetIds = await resolveActionMessages()
      await runRemoval(targetIds, 'archive', async () => {
        const result = await archiveWithUndo(targetIds)
        if (result.coalesced) return
        archived = true

        try {
          await MarkAsRead(targetIds)
        } catch (err) {
          showTargetedUndoToast($_('toast.archived'), result.operationId, 'archive')
          onActionComplete?.(true, undefined, messageIds)
          throw err
        }

        showTargetedUndoToast($_('toast.archived'), result.operationId, 'archive')
        onActionComplete?.(true, undefined, messageIds)
      })
    } catch (err) {
      console.error('Archive and mark read failed:', err)
      toasts.error($_(archived ? 'toast.failedToUpdateReadStatus' : 'toast.failedToArchive'))
    }
  }

  async function handleDelete() {
    if (isTrashFolder) {
      showDeleteConfirm = true
    } else {
      try {
        const targetIds = await resolveActionMessages()
        await runRemoval(targetIds, 'trash', async () => {
          const result = await TrashWithUndo(targetIds)
          if (result.coalesced) return
          const toastMsg = result.movedToTrash ? $_('toast.movedToTrash') : $_('toast.deletedFromFolder')
          showTargetedUndoToast(toastMsg, result.operationId, 'trash', result.movedToTrash)
          onActionComplete?.(true, undefined, messageIds)
        })
      } catch (err) {
        console.error('Delete failed:', err)
        toasts.error($_('toast.failedToDelete'))
      }
    }
  }

  async function handleConfirmPermanentDelete() {
    try {
      const targetIds = await resolveActionMessages()
      await runMessageMutation(targetIds, async () => {
        await DeletePermanently(targetIds)
        toasts.success($_('toast.permanentlyDeleted'))
        showDeleteConfirm = false
        onActionComplete?.(true, undefined, messageIds)
      })
    } catch (err) {
      console.error('Permanent delete failed:', err)
      toasts.error($_('toast.failedToDelete'))
      showDeleteConfirm = false
    }
  }

  async function handleSpam() {
    try {
      const targetIds = await resolveActionMessages()
      await runRemoval(targetIds, 'spam', async () => {
        if (isSpamFolder) {
          // If we're in spam folder, mark as NOT spam
          const result = await MarkAsNotSpamWithUndo(targetIds)
          if (result.coalesced) return
          showTargetedUndoToast($_('toast.markedAsNotSpam'), result.operationId, 'mark-as-not-spam')
          onActionComplete?.(true, undefined, messageIds)
          return
        }
        // Otherwise, mark as spam
        const result = await MarkAsSpamWithUndo(targetIds)
        if (result.coalesced) return
        const toastMsg = result.movedToSpam ? $_('toast.markedAsSpam') : $_('toast.deletedFromFolder')
        showTargetedUndoToast(toastMsg, result.operationId, 'mark-as-spam', result.movedToSpam)
        onActionComplete?.(true, undefined, messageIds)
      })
    } catch (err) {
      console.error('Spam toggle failed:', err)
      toasts.error($_(isSpamFolder ? 'toast.failedToMarkAsNotSpam' : 'toast.failedToMarkAsSpam'))
    }
  }

  async function handleToggleStar() {
    try {
      const targetIds = await resolveActionMessages()
      await runMessageMutation(targetIds, async () => {
        if (isStarred) {
          await Unstar(targetIds)
          toasts.success($_('toast.starRemoved'))
        } else {
          await Star(targetIds)
          toasts.success($_('toast.starred'))
        }
        onActionComplete?.()
      })
    } catch (err) {
      console.error('Star toggle failed:', err)
      toasts.error($_('toast.failedToUpdateStar'))
    }
  }

  async function handleToggleRead() {
    try {
      const targetIds = await resolveActionMessages()
      await runMessageMutation(targetIds, async () => {
        if (isRead) {
          await MarkAsUnread(targetIds)
          toasts.success($_('toast.markedAsUnread'))
        } else {
          await MarkAsRead(targetIds)
          toasts.success($_('toast.markedAsRead'))
        }
        onActionComplete?.()
      })
    } catch (err) {
      console.error('Read status toggle failed:', err)
      toasts.error($_('toast.failedToUpdateReadStatus'))
    }
  }

  function openMoveTo() {
    folderPickerMode = 'move'
    showFolderPicker = true
  }

  function openCopyTo() {
    folderPickerMode = 'copy'
    showFolderPicker = true
  }

  // Exported for keyboard access (Alt+M / Alt+C): toggles the picker without
  // opening the context menu. Same-mode press closes; other-mode press
  // switches the dialog in place (title is reactive to folderPickerMode).
  export function isFolderPickerOpen(): boolean {
    return showFolderPicker
  }

  export function openCreateFilter() { if (replyTargetMessageId) showFilterDialog = true }

  export function toggleFolderPicker(mode: 'move' | 'copy') {
    if (showFolderPicker && folderPickerMode === mode) {
      showFolderPicker = false
      return
    }
    if (showFolderPicker) {
      folderPickerMode = mode
      return
    }
    loadAccounts() // normally triggered by menu open; needed when bypassing the menu
    folderPickerMode = mode
    showFolderPicker = true
  }

  function handleFolderSelected(folderId: string, folderName: string, _destAccountId: string) {
    showFolderPicker = false
    switch (folderPickerMode) {
      case 'move':
        handleMoveTo(folderId, folderName)
        break
      case 'copy':
        handleCopyTo(folderId, folderName)
        break
    }
  }

  async function handleMoveTo(destFolderId: string, folderName: string) {
    try {
      const targetIds = await resolveActionMessages()
      await runRemoval(targetIds, 'move', async () => {
        const result = await moveWithUndo(targetIds, destFolderId)
        if (result.coalesced) return
        showTargetedUndoToast($_('toast.movedTo', { values: { folder: folderName } }), result.operationId, 'move-to-folder')
        onActionComplete?.(true, undefined, messageIds)
      })
    } catch (err) {
      console.error('Move failed:', err)
      toasts.error(`${$_('toast.failedToMove')}: ${String(err)}`)
    }
  }

  async function handleCopyTo(destFolderId: string, folderName: string) {
    try {
      const targetIds = await resolveActionMessages()
      await runMessageMutation(targetIds, async () => {
        await CopyToFolder(targetIds, destFolderId)
        toasts.success($_('toast.copyingTo', { values: { folder: folderName } }))
        // CopyToFolder syncs in background; sidebar count + dest folder list refresh ride on folder:synced.
      })
    } catch (err) {
      console.error('Copy failed:', err)
      toasts.error($_('toast.failedToCopy'))
    }
  }
</script>

<ContextMenuPrimitive.Root onOpenChange={handleOpenChange}>
  <ContextMenuPrimitive.Trigger>
    {#if children}
      {@render children()}
    {/if}
  </ContextMenuPrimitive.Trigger>

  <ContextMenuContent>
    {#if onOpenInTab}
      <ContextMenuItem onSelect={() => onOpenInTab?.()}>
        <Icon icon="lucide:square-plus" class="mr-2 h-4 w-4" />
        {$_('mailWindow.newTab')}
      </ContextMenuItem>
      <ContextMenuSeparator />
    {/if}
    <!-- Reply actions (single message only) -->
    {#if canReply}
      <ContextMenuItem onSelect={handleReply}>
        <Icon icon="lucide:reply" class="mr-2 h-4 w-4" />
        {$_('shortcuts.action.reply')}
        <ShortcutHint id="mail.reply" />
      </ContextMenuItem>
      <ContextMenuItem onSelect={handleReplyAll}>
        <Icon icon="lucide:reply-all" class="mr-2 h-4 w-4" />
        {$_('shortcuts.action.replyAll')}
        <ShortcutHint id="mail.replyAll" />
      </ContextMenuItem>
      <ContextMenuItem onSelect={handleForward}>
        <Icon icon="lucide:forward" class="mr-2 h-4 w-4" />
        {$_('shortcuts.action.forward')}
        <ShortcutHint id="mail.forward" />
      </ContextMenuItem>
      <ContextMenuSeparator />
    {/if}

    {#if queueTargets.length > 0}
      <ContextMenuItem onSelect={() => void toggleLater('readLater')} disabled={!laterActionsEnabled || laterBusy || !readLaterQueue.ready}>
        <Icon icon="lucide:bookmark" class="mr-2 h-4 w-4" />
        {$_(allReadLater ? 'readLater.remove' : 'shortcuts.action.readLater')}
        <ShortcutHint id="mail.readLater" />
      </ContextMenuItem>

    {/if}
    {#if conversationId}
      {#if folderType === 'snoozed'}
        <ContextMenuItem onSelect={handleUnsnooze}>
          <Icon icon="lucide:alarm-clock-check" class="mr-2 h-4 w-4" />
          {$_('snooze.unsnooze')}
        </ContextMenuItem>
      {:else}
        <ContextMenuItem onSelect={() => { showSnoozeDialog = true }}>
          <Icon icon="lucide:clock" class="mr-2 h-4 w-4" />
          {$_('snooze.action')}
        </ContextMenuItem>
      {/if}
    {/if}
    {#if queueTargets.length > 0 || conversationId}<ContextMenuSeparator />{/if}

    <!-- Move/Delete actions -->
    {#if isTrashFolder}
      <ContextMenuItem onSelect={handleMoveToInbox}>
        <Icon icon="lucide:inbox" class="mr-2 h-4 w-4" />
        {$_('viewer.moveToInbox')}
      </ContextMenuItem>
    {/if}
    <ContextMenuItem onSelect={handleArchive}>
      <Icon icon="lucide:archive" class="mr-2 h-4 w-4" />
      {$_('contextMenu.archive')}
    </ContextMenuItem>
    <ContextMenuItem onSelect={handleArchiveAndMarkRead}>
      <Icon icon="lucide:package-check" class="mr-2 h-4 w-4" />
      {$_('contextMenu.archive')} + {$_('shortcuts.action.markRead')}
      <ShortcutHint id="mail.archiveAndMarkRead" />
    </ContextMenuItem>
    <ContextMenuItem onSelect={handleDelete}>
      <Icon icon={isTrashFolder ? 'lucide:trash' : 'lucide:trash-2'} class="mr-2 h-4 w-4" />
      {$_(isTrashFolder ? 'shortcuts.action.deletePermanently' : 'contextMenu.delete')}
      <ShortcutHint id={isTrashFolder ? 'mail.deletePermanently' : 'mail.trash'} />
    </ContextMenuItem>
    <ContextMenuItem onSelect={handleSpam}>
      <Icon icon={isSpamFolder ? 'lucide:mail-check' : 'lucide:octagon-alert'} class="mr-2 h-4 w-4" />
      {$_(isSpamFolder ? 'contextMenu.markAsNotSpam' : 'shortcuts.action.spam')}
      {#if !isSpamFolder}<ShortcutHint id="mail.spam" />{/if}
    </ContextMenuItem>

    <ContextMenuSeparator />

    <!-- Move to folder picker -->
    <ContextMenuItem onSelect={openMoveTo}>
      <Icon icon="lucide:folder-input" class="mr-2 h-4 w-4" />
      {$_('shortcuts.action.moveTo')}
      <ShortcutHint id="mail.moveTo" />
    </ContextMenuItem>

    <!-- Copy to folder picker -->
    <ContextMenuItem onSelect={openCopyTo}>
      <Icon icon="lucide:copy" class="mr-2 h-4 w-4" />
      {$_('shortcuts.action.copyTo')}
      <ShortcutHint id="mail.copyTo" />
    </ContextMenuItem>

    <!-- Filter creation derives from the single message/reply target. -->
    <ContextMenuItem disabled={!replyTargetMessageId} onSelect={() => { showFilterDialog = true }}>
      <Icon icon="lucide:funnel" class="mr-2 h-4 w-4" />
      {$_('filters.createMenu')}
    </ContextMenuItem>

    <ContextMenuSeparator />

    <!-- Flag actions -->
    <ContextMenuItem onSelect={handleToggleStar}>
      <Icon
        icon="lucide:star" class="mr-2 h-4 w-4 {isStarred ? 'text-yellow-500 icon-filled' : ''}"
      />
      {$_(isStarred ? 'contextMenu.removeStar' : 'contextMenu.star')}
      <ShortcutHint id="mail.star" />
    </ContextMenuItem>
    <ContextMenuItem onSelect={handleToggleRead}>
      <Icon
        icon={isRead ? 'lucide:mail' : 'lucide:mail-open'}
        class="mr-2 h-4 w-4"
      />
      {$_(isRead ? 'shortcuts.action.markUnread' : 'shortcuts.action.markRead')}
      <ShortcutHint id={isRead ? 'mail.markUnread' : 'mail.markRead'} />
    </ContextMenuItem>
    {#if onShowPerson}
      <ContextMenuSeparator />
      <ContextMenuItem onSelect={() => onShowPerson?.()}>
        <Icon icon="lucide:user-round-search" class="mr-2 h-4 w-4" />
        {$_('person.showMail')}
        <ShortcutHint id="viewer.person" />
      </ContextMenuItem>
    {/if}
    {#if onShowSource}
      <ContextMenuSeparator />
      <ContextMenuItem onSelect={() => onShowSource?.()}>
        <Icon icon="lucide:code" class="mr-2 h-4 w-4" />
        {$_('viewer.viewSource')}
        <ShortcutHint id="viewer.source" />
      </ContextMenuItem>
    {/if}
  </ContextMenuContent>
</ContextMenuPrimitive.Root>

{#if dialogsMade}
<SnoozeDialog bind:open={showSnoozeDialog} targets={snoozeTargets} onDone={(autoSelectNext) => onActionComplete?.(autoSelectNext)} />

<!-- Permanent Delete Confirmation Dialog -->
<ConfirmDialog
  bind:open={showDeleteConfirm}
  title={$_('dialog.deletePermanently')}
  description={$_('dialog.deleteDescription')}
  confirmLabel={$_('dialog.confirmDeletePermanently')}
  variant="destructive"
  onConfirm={handleConfirmPermanentDelete}
  onCancel={() => (showDeleteConfirm = false)}
/>

<!-- Folder Picker Dialog -->
<FolderPickerDialog
  bind:open={showFolderPicker}
  title={$_(folderPickerMode === 'move' ? 'shortcuts.action.moveTo' : 'shortcuts.action.copyTo')}
  initialAccountId={accountId}
  {accounts}
  excludeFolderId={currentFolderId}
  onSelect={handleFolderSelected}
/>
{/if}

{#if showFilterDialog}
  <FilterDialog bind:open={showFilterDialog} messageId={replyTargetMessageId} {accountId} />
{/if}
