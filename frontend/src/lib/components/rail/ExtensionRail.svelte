<script lang="ts">
  let { onSearch = () => {}, onAddVirtualFolder = () => {}, onEditVirtualFolder = () => {}, onRevealContext = () => {}, onHideContext = () => {}, foldersOpen = false, currentAccountId = null, currentFolderId = null }: { onSearch?: () => void; onAddVirtualFolder?: () => void; onEditVirtualFolder?: (id: string) => void; onRevealContext?: () => void; onHideContext?: () => void; foldersOpen?: boolean; currentAccountId?: string | null; currentFolderId?: string | null } = $props()
  import RailButton from './RailButton.svelte'
  import RailBadgeDialog from './RailBadgeDialog.svelte'
  import { getRailTabs } from '$lib/stores/extensionRegistry.svelte'
  import { getActiveExtension, setActiveExtension } from '$lib/stores/uiState.svelte'
  import { navigationCards as nav } from '$lib/stores/navigationCards.svelte'
  import { shortcutIndex, isMissingFolderEntry, isCurrentEntry, type NavigationEntry } from '$lib/sidebar/cards'
  import { removeFavorite } from '$lib/sidebar/favorites'
  import { accountStore } from '$lib/stores/accounts.svelte'
  import { ContextMenu } from 'bits-ui'
  import { ConfirmDialog } from '$lib/components/ui/confirm-dialog'
  import { _ } from '$lib/i18n'
  import { executeCommand } from '$lib/stores/commandPalette.svelte'
  import { withShortcut } from '$lib/keyboard/format'
  let draggedQuickId = $state<string | null>(null)
  let missingToRemove = $state<NavigationEntry | null>(null)
  let badgeEntry = $state<NavigationEntry | null>(null)
  let badgeOpen = $state(false)
  const defaultInitial = (entry: NavigationEntry) => entry.kind === 'folder' || entry.kind === 'virtual' ? favoriteInitial(entry.name) : undefined
  // A custom badge (Muokkaa kuvaketta) wins over the derived initials and colour.
  const entryInitial = (entry: NavigationEntry) => nav.state.badges?.[entry.id]?.text || defaultInitial(entry)
  const entryColor = (entry: NavigationEntry) => nav.state.badges?.[entry.id]?.color || (entryInitial(entry) ? favoriteColor(entry.id) : undefined)
  const accountIds = $derived(accountStore.accounts.map(item => item.account.id))
  const missing = (entry: NavigationEntry) => isMissingFolderEntry(entry, accountStore.folderCatalog, accountIds)
  // A missing folder would only fail to load: offer to remove it instead.
  function openQuick(entry: NavigationEntry) {
    if (missing(entry)) { missingToRemove = entry; return }
    nav.navigate(entry)
  }
  // One highlight only (owner 2026-12-18): a current favourite takes it from Mail.
  const isCurrent = (entry: NavigationEntry) => getActiveExtension() === 'mail' && isCurrentEntry(entry, { accountId: currentAccountId, folderId: currentFolderId })
  const favouriteIsCurrent = $derived(nav.quick.some(isCurrent))
  const mac = /Mac|iPhone|iPad/.test(navigator.platform)
  const systemIcons: Record<string, string> = {
    inbox: 'mdi:inbox-outline', starred: 'mdi:pin-outline', drafts: 'mdi:file-outline',
    sent: 'mdi:send-outline', trash: 'mdi:delete-outline', archive: 'mdi:archive-outline',
    replyLater: 'mdi:clock-outline', spam: 'mdi:alert-octagon-outline', snoozed: 'mdi:clock-outline', all: 'mdi:email-multiple-outline',
  }
  function quickIcon(entry: { kind: string; folderType?: string }): string | null {
    if (entry.kind === 'inboxes') return 'mdi:inbox-multiple-outline'
    if (entry.kind === 'system') return systemIcons[entry.folderType || ''] || 'mdi:folder-outline'
    return null
  }
  function favoriteInitial(name: string): string {
    const words = name.trim().split(/\s+/).filter(Boolean)
    const letters = words.length > 1 ? words.slice(0, 2).map(word => Array.from(word)[0]) : Array.from(words[0] || '')
    return letters.join('').toLocaleUpperCase().slice(0, 2)
  }
  function favoriteColor(id: string): string {
    let hash = 0
    for (const character of id) hash = (hash * 31 + character.charCodeAt(0)) | 0
    return `hsl(${Math.abs(hash) % 360} 54% 40%)`
  }
  function keydown(event: KeyboardEvent) {
    if (event.defaultPrevented || document.querySelector('[role="dialog"], [role="alertdialog"]')) return
    const target = event.target as HTMLElement | null
    if (target instanceof Element && target.closest('input, textarea, select, [contenteditable="true"]')) return
    const index = shortcutIndex(event, mac), entry = nav.quick[index]
    if (entry) { event.preventDefault(); event.stopPropagation(); openQuick(entry) }
  }
  function startQuickDrag(id: string, event: DragEvent) {
    draggedQuickId = id
    event.dataTransfer?.setData('text/plain', id)
    if (event.dataTransfer) event.dataTransfer.effectAllowed = 'move'
  }
  function dropQuick(id: string, event: DragEvent) {
    event.preventDefault()
    const moving = event.dataTransfer?.getData('text/plain') || draggedQuickId
    if (!moving || moving === id) return
    const bounds = (event.currentTarget as HTMLElement).getBoundingClientRect()
    nav.moveQuick(moving, id, event.clientY >= bounds.top + bounds.height / 2)
    draggedQuickId = null
  }
</script>
<svelte:window onkeydown={keydown} />
<nav class="flex flex-col items-stretch w-12 pt-2 flex-shrink-0 bg-muted/30 border-r border-border" aria-label={$_('navigation.quickAccess')} onmouseenter={onRevealContext} onmouseleave={onHideContext}>
  <div data-search-anchor><RailButton icon="mdi:magnify" label={$_('searchUI.searchAll')} active={false} onclick={onSearch} /></div>
  <RailButton icon="mdi:email" label={$_('rail.mail')} active={getActiveExtension() === 'mail' && !favouriteIsCurrent} onclick={() => setActiveExtension('mail')} />
  <RailButton icon="mdi:folder-multiple-outline" label={withShortcut($_('shortcuts.action.folders'), 'app.folders')} active={foldersOpen} onclick={() => void executeCommand('app.folders')} />
  {#each nav.quick as entry, index (entry.id)}
    {@const gone = missing(entry)}
    <ContextMenu.Root>
    <ContextMenu.Trigger class="block {gone ? 'opacity-40' : ''}">
    <RailButton
      icon={quickIcon(entry)}
      initial={entryInitial(entry)}
      color={entryColor(entry)}
      label={gone ? `${entry.name} · ${$_('navigation.favoriteMissing')}` : index < 9 ? `${entry.name} (${mac ? '⌘' : 'Ctrl+'}${index + 1}) · ${$_('navigation.dragQuick')}` : `${entry.name} · ${$_('navigation.dragQuick')}`}
      active={isCurrent(entry)}
      quickId={entry.id}
      draggable
      ondragstart={event => startQuickDrag(entry.id, event)}
      ondragover={event => event.preventDefault()}
      ondrop={event => dropQuick(entry.id, event)}
      ondragend={() => draggedQuickId = null}
      onclick={() => openQuick(entry)}
    />
    </ContextMenu.Trigger>
    <ContextMenu.Portal>
      <ContextMenu.Content class="z-50 min-w-[180px] rounded-md border bg-popover p-1 text-popover-foreground shadow-md">
        <ContextMenu.Item onSelect={() => { badgeEntry = entry; badgeOpen = true }} class="relative flex cursor-default select-none items-center rounded-sm px-2 py-1.5 text-sm outline-none focus:bg-accent focus:text-accent-foreground">
          {$_('navigation.editBadge')}
        </ContextMenu.Item>
        {#if entry.kind === 'virtual' && entry.folderId && !gone}
          <ContextMenu.Item onSelect={() => onEditVirtualFolder(entry.folderId!)} class="relative flex cursor-default select-none items-center rounded-sm px-2 py-1.5 text-sm outline-none focus:bg-accent focus:text-accent-foreground">
            {$_('sidebar.editVirtualFolder')}
          </ContextMenu.Item>
        {/if}
        <ContextMenu.Item onSelect={() => removeFavorite(entry, gone)} class="relative flex cursor-default select-none items-center rounded-sm px-2 py-1.5 text-sm outline-none focus:bg-accent focus:text-accent-foreground">
          {$_('navigation.removeFavorite')}
        </ContextMenu.Item>
      </ContextMenu.Content>
    </ContextMenu.Portal>
    </ContextMenu.Root>
  {/each}
  {#if nav.state.showApps}
    {#each getRailTabs() as tab (tab.extensionId)}
      <RailButton icon={tab.icon || 'mdi:puzzle'} label={tab.label} active={getActiveExtension() === tab.extensionId} onclick={() => setActiveExtension(tab.extensionId)} />
    {/each}
  {/if}
  <div class="mt-auto border-t border-border pt-2"><RailButton icon="mdi:plus" label={$_('sidebar.newVirtualFolder')} active={false} onclick={onAddVirtualFolder} /></div>
</nav>
<ConfirmDialog
  open={missingToRemove !== null}
  title={$_('navigation.favoriteMissing')}
  description={$_('navigation.favoriteMissingConfirm', { values: { name: missingToRemove?.name || '' } })}
  confirmLabel={$_('navigation.removeFavorite')}
  onConfirm={() => { if (missingToRemove) removeFavorite(missingToRemove, true); missingToRemove = null }}
  onCancel={() => (missingToRemove = null)}
/>
{#if badgeEntry}
  {@const target = badgeEntry}
  <RailBadgeDialog
    bind:open={badgeOpen}
    name={target.name}
    current={nav.state.badges?.[target.id]}
    fallbackText={defaultInitial(target) || '?'}
    fallbackColor={favoriteColor(target.id)}
    onSave={badge => nav.setBadge(target.id, badge)}
  />
{/if}
