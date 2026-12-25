<!-- Bring the sent mail back if nobody replies: a bell, or the chosen time. -->
<script lang="ts">
  import Icon from '@iconify/svelte'
  import * as DropdownMenu from '$lib/components/ui/dropdown-menu'
  import * as Dialog from '$lib/components/ui/dialog'
  import { Button } from '$lib/components/ui/button'
  import { dialogGuardOpen, dialogGuardClose } from '$lib/stores/dialogGuard'
  import { reminderPresets } from '$lib/composer/replyReminder'
  import { toDatetimeLocal } from '$lib/snooze/presets'
  import { formatComingTime } from '$lib/utils/date'
  import { _ } from '$lib/i18n'

  let { remindAt = $bindable(''), disabled = false, compact = false }: { remindAt: string; disabled?: boolean; compact?: boolean } = $props()

  let menuOpen = $state(false)
  let customOpen = $state(false)
  let custom = $state('')
  let error = $state('')
  let now = $state(new Date())
  const presets = $derived(reminderPresets(now))

  $effect(() => {
    if (!customOpen) return
    dialogGuardOpen()
    return () => dialogGuardClose()
  })

  function openCustom() {
    custom = toDatetimeLocal(presets[1].at)
    error = ''
    customOpen = true
  }

  function setCustom(event: Event) {
    event.preventDefault()
    const at = new Date(custom)
    if (!(at.getTime() > Date.now())) {
      error = $_('replyReminder.tooEarly')
      return
    }
    remindAt = at.toISOString()
    customOpen = false
  }
</script>

{#if remindAt}
  <span data-reply-reminder class="inline-flex shrink-0 items-center gap-1 rounded-full bg-primary/15 py-1 pl-2.5 pr-1 text-xs text-foreground">
    <Icon icon="lucide:bell" class="h-3.5 w-3.5" />
    <span class="whitespace-nowrap">{$_('replyReminder.chip', { values: { when: formatComingTime(new Date(remindAt)) } })}</span>
    <button type="button" {disabled} onclick={() => remindAt = ''} class="rounded-full p-0.5 hover:bg-muted disabled:opacity-50" title={$_('replyReminder.remove')} aria-label={$_('replyReminder.remove')}>
      <Icon icon="lucide:x" class="h-3.5 w-3.5" />
    </button>
  </span>
{:else}
  <DropdownMenu.Root bind:open={menuOpen} onOpenChange={open => { if (open) now = new Date() }}>
    <DropdownMenu.Trigger {disabled} data-reply-reminder title={$_('replyReminder.title')} aria-label={$_('replyReminder.title')}
      class="{compact ? 'h-9 w-9 rounded-full' : 'h-8 w-8 rounded-md'} inline-flex shrink-0 items-center justify-center hover:bg-muted disabled:opacity-50">
      <Icon icon="lucide:bell" class="h-4 w-4" />
    </DropdownMenu.Trigger>
    <DropdownMenu.Content align="end" class="min-w-64">
      <div class="px-2 py-1.5 text-xs text-muted-foreground">{$_('replyReminder.title')}</div>
      {#each presets as preset (preset.id)}
        <DropdownMenu.Item onSelect={() => remindAt = preset.at.toISOString()}>
          <span class="flex w-full items-center justify-between gap-6"><span>{$_(`replyReminder.${preset.id}`)}</span><span class="text-xs text-muted-foreground">{formatComingTime(preset.at)}</span></span>
        </DropdownMenu.Item>
      {/each}
      <DropdownMenu.Item onSelect={openCustom}>{$_('replyReminder.custom')}</DropdownMenu.Item>
    </DropdownMenu.Content>
  </DropdownMenu.Root>
{/if}

<Dialog.Root bind:open={customOpen}>
  <Dialog.Content class="max-w-sm">
    <Dialog.Header>
      <Dialog.Title>{$_('replyReminder.customTitle')}</Dialog.Title>
      <Dialog.Description>{$_('replyReminder.customHelp')}</Dialog.Description>
    </Dialog.Header>
    <form class="grid gap-3" onsubmit={setCustom}>
      <label class="grid gap-1 text-sm" for="reply-reminder-time">
        {$_('replyReminder.time')}
        <input id="reply-reminder-time" type="datetime-local" bind:value={custom} aria-invalid={error ? 'true' : undefined} aria-describedby={error ? 'reply-reminder-error' : undefined}
          class="rounded-md border border-input bg-background px-3 py-2" />
      </label>
      {#if error}<p id="reply-reminder-error" role="alert" class="text-xs text-destructive">{error}</p>{/if}
      <Dialog.Footer>
        <Button type="button" variant="outline" onclick={() => customOpen = false}>{$_('common.cancel')}</Button>
        <Button type="submit">{$_('replyReminder.set')}</Button>
      </Dialog.Footer>
    </form>
  </Dialog.Content>
</Dialog.Root>
