<script lang="ts">
  import { _ } from '../../i18n'
  import type { PendingSummary } from '../../composer/pendingSummary'
  let { dispatchAt, now, dispatching = false, manualRecovery = false, summary, onSendNow, onUndo, onEditRecipients }: {
    dispatchAt: string
    now: number
    manualRecovery?: boolean
    dispatching?: boolean
    onSendNow: () => void
    summary?: PendingSummary
    onUndo: () => void
    onEditRecipients?: () => void
  } = $props()
  // Presentation only. The existing pending-send owner decides when to dispatch.
  const fraction = $derived(Math.max(0, Math.min(1, (new Date(dispatchAt).getTime() - now) / 30_000)) || 0)

  // At rest one line: who it goes to, and Undo. The pointer or the keyboard
  // brings the rest; a send that needs an answer shows it all at once.
  let pointed = $state(false)
  let focused = $state(false)
  const open = $derived(pointed || focused || manualRecovery)
  const people = $derived(summary?.people ?? [])
  const status = $derived.by(() => {
    if (dispatching) return $_('pendingSend.sending')
    if (manualRecovery) return $_('pendingSend.recoveryRequired')
    if (people.length === 0) return $_('pendingSend.queued')
    if (people.length === 1) return $_('pendingSend.goesTo', { values: { name: people[0] } })
    return $_('pendingSend.goesToMany', { values: { name: people[0], count: people.length - 1 } })
  })
  const button = 'whitespace-nowrap rounded px-2 py-0.5 font-medium hover:bg-muted disabled:opacity-50 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring'
  const RING = 2 * Math.PI * 6.5
</script>

<!-- The right edge is what stays: opening grows to the left and upwards, so
     that Undo never moves from under the pointer. -->
<div
  data-pending-send-toast
  role="group"
  aria-label={$_('pendingSend.queued')}
  class="fixed bottom-4 right-[calc(50%-8rem)] z-50 flex max-h-[calc(100dvh-2rem)] max-w-[calc(50vw+7rem)] flex-col rounded-md border border-border bg-popover py-1 pl-3 pr-1 text-[13px] text-muted-foreground shadow-md"
  onpointerenter={() => { pointed = true }}
  onpointerleave={() => { pointed = false }}
  onfocusin={() => { focused = true }}
  onfocusout={event => { focused = event.currentTarget.contains(event.relatedTarget as Node | null) }}
>
  {#if open && summary && people.length > 1}
    <div data-pending-send-recipients class="mb-1 max-h-[min(8rem,30dvh)] min-h-0 overflow-y-auto break-words pr-2 pt-1 text-xs">
      {#if summary.mode === 'reply-all'}<strong>{$_('pendingSend.replyAll')}</strong>{:else if summary.mode === 'reply'}<strong>{$_('pendingSend.reply')}</strong>{/if}
      {#if summary.to}<p><span class="font-medium">{$_('pendingSend.to')}:</span> {summary.to}</p>{/if}
      {#if summary.cc}<p><span class="font-medium">{$_('pendingSend.cc')}:</span> {summary.cc}</p>{/if}
      {#if summary.bcc}<p><span class="font-medium">{$_('pendingSend.bcc')}:</span> {summary.bcc}</p>{/if}
    </div>
  {/if}
  <div class="flex items-end gap-1">
    <div class="flex min-w-0 flex-1 flex-wrap items-center gap-x-1">
      <svg class="mr-1 size-4 shrink-0 -rotate-90" viewBox="0 0 16 16" fill="none" stroke-width="2" aria-hidden="true">
        <circle cx="8" cy="8" r="6.5" class="stroke-border" />
        <circle
          data-pending-send-progress
          cx="8" cy="8" r="6.5"
          class="stroke-muted-foreground transition-[stroke-dashoffset] duration-1000 ease-linear motion-reduce:transition-none"
          stroke-dasharray={RING}
          stroke-dashoffset={RING * (1 - (dispatching ? 0 : fraction))}
        />
      </svg>
      <span class="min-w-0 flex-1 py-0.5 {manualRecovery ? 'text-foreground' : 'truncate'}" role="status" aria-live="polite" aria-atomic="true" title={people.length === 1 ? summary?.to || summary?.cc || summary?.bcc : undefined}>{status}</span>
      <div class={open ? 'flex flex-wrap items-center gap-x-1 text-foreground' : 'sr-only'}>
        {#if onEditRecipients}
          <button type="button" data-pending-send-edit-recipients class={button} disabled={dispatching} onclick={onEditRecipients}>{$_('pendingSend.editRecipients')}</button>
        {/if}
        <button type="button" class={button} disabled={dispatching} onclick={onSendNow}>{$_('pendingSend.sendNow')}</button>
      </div>
    </div>
    <button type="button" class="shrink-0 text-primary {button}" disabled={dispatching} onclick={onUndo}>{$_('pendingSend.undo')}</button>
  </div>
</div>
