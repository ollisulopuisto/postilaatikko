<script lang="ts">
  import { setContext, tick } from 'svelte'
  import Icon from '@iconify/svelte'
  import * as Dialog from '$lib/components/ui/dialog'
  import * as Tabs from '$lib/components/ui/tabs'
  import { Button } from '$lib/components/ui/button'
  import ConfirmDialog from '$lib/components/ui/confirm-dialog/ConfirmDialog.svelte'
  // @ts-ignore - wailsjs path
  import { GetWindowDecorationStatus, RequestQuitApp } from '../../../../wailsjs/go/app/App.js'
  import { openAppSettings } from '$lib/settings/appSettings.svelte'
  import { PANES, findSettings, lastPane, nextMatch, rememberPane, type PaneID } from '$lib/settings/panes'
  import { dialogGuardOpen, dialogGuardClose } from '$lib/stores/dialogGuard'
  import { _ } from '$lib/i18n'
  import GeneralPane from './GeneralPane.svelte'
  import AppearancePane from './AppearancePane.svelte'
  import InboxPane from './InboxPane.svelte'
  import WritingPane from './WritingPane.svelte'
  import NotificationsPane from './NotificationsPane.svelte'
  import PrivacyPane from './PrivacyPane.svelte'
  import AccountsPane from './AccountsPane.svelte'

  interface Props {
    open?: boolean
    onClose?: () => void
  }

  let { open = $bindable(false), onClose }: Props = $props()

  const settings = openAppSettings()
  let pane = $state<PaneID>(lastPane())
  let loading = $state(true)
  let failed = $state(false)
  let titleBarFallback = $state(false)
  let showRestartDialog = $state(false)
  let query = $state('')
  let content = $state<HTMLElement>()

  const matches = $derived(findSettings(query, $_))
  const nothingFound = $derived(query.trim() !== '' && matches.length === 0)
  setContext('settings-search', { found: (id: string) => matches.some(match => match.pane === pane && match.id === id) })

  $effect(() => {
    if (!open) return
    void load()
    // Suppresses background refreshes and keeps the keyboard in this window.
    dialogGuardOpen()
    return dialogGuardClose
  })

  async function load() {
    loading = true
    GetWindowDecorationStatus().then((status: { native_fallback_required?: boolean }) => { titleBarFallback = !!status.native_fallback_required }).catch(() => {})
    const reading = settings.load().then(names => { failed = names.length > 0 })
    // One slow answer must not keep the whole window empty.
    await Promise.race([reading, new Promise(resolve => setTimeout(resolve, 400))])
    loading = false
  }

  function choose(next: PaneID) {
    pane = next
    rememberPane(next)
  }

  function search(value: string) {
    query = value
    if (matches.length > 0 && !matches.some(match => match.pane === pane)) pane = matches[0].pane
    void showMatch()
  }

  async function showMatch() {
    await tick()
    content?.querySelector('.settings-row-found')?.scrollIntoView({ block: 'nearest' })
  }

  function searchKeys(event: KeyboardEvent) {
    if (event.key === 'ArrowDown' || event.key === 'ArrowUp') {
      event.preventDefault()
      pane = nextMatch(matches, pane, event.key === 'ArrowDown' ? 1 : -1)
      void showMatch()
    } else if (event.key === 'Escape' && query) {
      event.preventDefault()
      event.stopPropagation()
      search('')
    }
  }

  // ⌘1 to ⌘7 choose a pane, unless something is open on top of the window.
  function windowKeys(event: KeyboardEvent) {
    if (!open || !(event.metaKey || event.ctrlKey) || event.altKey || event.shiftKey) return
    const next = PANES[Number(event.key) - 1]
    const top = Array.from(document.querySelectorAll('[role="dialog"], [role="alertdialog"]')).at(-1)
    if (!next || !top?.contains(content ?? null)) return
    event.preventDefault()
    event.stopPropagation()
    choose(next.id)
    void tick().then(focusPane)
  }

  // The arrow keys move between the panes from the start.
  function focusPane() {
    content?.querySelector<HTMLElement>('[role="tab"][data-state="active"]')?.focus()
  }

  function handleOpenChange(isOpen: boolean) {
    open = isOpen
    if (isOpen) return
    query = ''
    onClose?.()
  }
</script>

<svelte:window onkeydowncapture={windowKeys} />

<Dialog.Root bind:open onOpenChange={handleOpenChange}>
  <Dialog.Content class="settings-window bg-[var(--surface-panel)]" onOpenAutoFocus={event => { event.preventDefault(); focusPane() }} preventCloseAutoFocus onInteractOutside={event => event.preventDefault()}>
    <div bind:this={content} class="contents">
      <div class="settings-title">
        <Dialog.Title>{$_(`settingsPanes.${pane}`)}</Dialog.Title>
        <Dialog.Description class="sr-only">{$_('settings.description')}</Dialog.Description>
        <input type="search" class="settings-search" value={query} placeholder={$_('settingsPanes.search')} aria-label={$_('settingsPanes.search')} oninput={event => search(event.currentTarget.value)} onkeydown={searchKeys} />
      </div>
      <Tabs.Root value={pane} onValueChange={value => choose(value as PaneID)} class="settings-body">
        <Tabs.List class="settings-panes bg-transparent">
          {#each PANES as item (item.id)}
            <Tabs.Trigger value={item.id} class="settings-pane-button data-[state=active]:bg-[var(--surface-active)]">
              <Icon icon={item.icon} width="26" height="26" />
              <span>{$_(`settingsPanes.${item.id}`)}</span>
            </Tabs.Trigger>
          {/each}
        </Tabs.List>
        <Tabs.Content value={pane} class="settings-pane">
          {#if failed}
            <div role="alert" class="settings-problem">
              <p>{$_('settingsPanes.loadFailed')}</p>
              <Button size="sm" variant="outline" onclick={() => void load()}>{$_('common.retry')}</Button>
            </div>
          {/if}
          {#if nothingFound}
            <p class="settings-help py-8 text-center" role="status">{$_('settingsPanes.noMatch', { values: { query: query.trim() } })}</p>
          {:else if loading}
            <Icon icon="lucide:loader-circle" class="mx-auto my-8 h-6 w-6 animate-spin text-muted-foreground" />
          {:else if pane === 'general'}
            <GeneralPane {settings} />
          {:else if pane === 'appearance'}
            <AppearancePane {settings} {titleBarFallback} onNativeTitleBar={() => { showRestartDialog = true }} />
          {:else if pane === 'inbox'}
            <InboxPane {settings} />
          {:else if pane === 'writing'}
            <WritingPane {settings} />
          {:else if pane === 'notifications'}
            <NotificationsPane />
          {:else if pane === 'privacy'}
            <PrivacyPane {settings} />
          {:else}
            <AccountsPane />
          {/if}
        </Tabs.Content>
      </Tabs.Root>
    </div>
  </Dialog.Content>
</Dialog.Root>

<ConfirmDialog
  bind:open={showRestartDialog}
  title={$_('settingsGeneral.restartRequired')}
  description={$_('settingsGeneral.restartRequiredDescription')}
  confirmLabel={$_('settingsGeneral.quitNow')}
  cancelLabel={$_('settingsGeneral.restartLater')}
  onConfirm={() => RequestQuitApp()}
/>
