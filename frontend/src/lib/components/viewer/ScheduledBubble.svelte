<script lang="ts">
  import Icon from '@iconify/svelte'
  import { _ } from '$lib/i18n'
  import { parseRepeatSummary } from '$lib/scheduledRepeat'
  import { sendLaterBackend, type ScheduledThreadMessage } from '$lib/scheduledSendApi'
  import { toDatetimeLocal } from '$lib/snooze/presets'

  // A scheduled reply where it will land in the thread: dashed until it is sent.
  let { item, when, beside = false, onEdit, onChanged }: {
    item: ScheduledThreadMessage
    when: string
    /** Leaves room for the avatar column beside sent bubbles. */
    beside?: boolean
    /** Opens the draft the message was turned back into; absent when that cannot be done now. */
    onEdit: (item: ScheduledThreadMessage) => Promise<void>
    onChanged: () => void
  } = $props()

  let changingTime = $state(false)
  let due = $state('')
  let busy = $state(false)
  let error = $state('')
  const waiting = $derived(['queued', 'retry'].includes(item.job.state))
  const repeat = $derived(parseRepeatSummary(item.job.repeat))
  const text = $derived(item.bodyText || new DOMParser().parseFromString(item.bodyHtml || '', 'text/html').body.textContent || '')

  async function run(action: () => Promise<void>) {
    if (busy) return
    busy = true
    error = ''
    try { await action() } catch (err) { error = String(err) } finally { busy = false }
  }

  function startTimeChange() {
    due = toDatetimeLocal(new Date(item.job.dueAt))
    error = ''
    changingTime = true
  }

  function changeTime(event: SubmitEvent) {
    event.preventDefault()
    const date = new Date(due)
    if (!Number.isFinite(date.getTime()) || date.getTime() <= Date.now()) { error = $_('sendLater.futureTime'); return }
    void run(async () => {
      const result = await sendLaterBackend().RescheduleMessage(item.job.id, date.toISOString())
      if (result.error) throw new Error(result.error)
      changingTime = false
      onChanged()
    })
  }
</script>

<article class="scheduled-bubble rounded-2xl border border-dashed" class:beside data-scheduled-id={item.job.id} aria-label={$_('sendLater.inThread.label', { values: { when } })}>
  <header class="flex flex-wrap items-center gap-2 px-4 pt-3 text-xs text-muted-foreground">
    <Icon icon="lucide:clock" class="h-4 w-4 text-primary" />
    <span class="font-medium text-foreground">{$_('sendLater.inThread.label', { values: { when } })}</span>
    {#if item.job.state !== 'queued'}<span>{$_(`sendLater.status.${item.job.state}`)}</span>{/if}
    {#if repeat}<span class="flex items-center gap-1"><Icon icon="lucide:repeat" class="h-3.5 w-3.5" />{$_(`sendLater.repeatSummary.${repeat.unit}`, { values: { count: repeat.every } })}</span>{/if}
    {#if waiting}
      <div class="ml-auto flex gap-1">
        <button type="button" class="rounded px-2 py-1 text-primary hover:bg-muted disabled:opacity-50" disabled={busy} onclick={startTimeChange}>{$_('sendLater.inThread.changeTime')}</button>
        {#if !repeat && item.contentAvailable}
          <button type="button" class="inline-flex items-center gap-1 rounded px-2 py-1 text-primary hover:bg-muted disabled:opacity-50" disabled={busy} title={$_('sendLater.inThread.editHint')} onclick={() => run(() => onEdit(item))}>
            <Icon icon={busy ? 'lucide:loader-circle' : 'lucide:pencil'} class="h-3.5 w-3.5 {busy ? 'animate-spin' : ''}" />{$_('sendLater.inThread.edit')}
          </button>
        {/if}
      </div>
    {/if}
  </header>
  {#if changingTime}
    <form class="flex flex-wrap items-end gap-2 px-4 pt-3" onsubmit={changeTime}>
      <label class="text-xs text-muted-foreground">{$_('sendLater.newTime')}<input type="datetime-local" bind:value={due} required class="mt-1 block rounded border border-border bg-background p-2 text-sm text-foreground" /></label>
      <button type="submit" disabled={busy} class="rounded bg-primary px-3 py-2 text-xs text-primary-foreground disabled:opacity-50">{$_('sendLater.reschedule')}</button>
      <button type="button" class="px-3 py-2 text-xs" onclick={() => { changingTime = false; error = '' }}>{$_('common.cancel')}</button>
    </form>
  {/if}
  {#if error}<p class="px-4 pt-2 text-xs text-destructive" role="alert">{error}</p>{/if}
  <div class="whitespace-pre-wrap break-words px-4 pb-4 pt-3 text-sm text-foreground">{item.contentAvailable ? text.trim() : $_('sendLater.inThread.textUnavailable')}</div>
  {#if item.attachmentCount > 0}
    <p class="flex items-center gap-1 px-4 pb-3 text-xs text-muted-foreground"><Icon icon="lucide:paperclip" class="h-3.5 w-3.5" />{$_('sendLater.inThread.attachments', { values: { count: item.attachmentCount } })}</p>
  {/if}
</article>

<style>
  .scheduled-bubble {
    width: min(82%, 76rem);
    max-width: calc(100% - 3.125rem);
    min-width: 0;
    margin-left: auto;
    border-color: color-mix(in srgb, var(--primary) 60%, var(--border));
    background: transparent;
  }
  .scheduled-bubble.beside { margin-right: 3.875rem; }
</style>
