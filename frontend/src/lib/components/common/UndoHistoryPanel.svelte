<script lang="ts">
  // What was done to mail, newest first and by day, each with its own Undo. What
  // can no longer be undone stays, with the reason in place of the button.
  import { onMount, untrack } from 'svelte'
  import Icon from '@iconify/svelte'
  import * as Dialog from '$lib/components/ui/dialog'
  import { _, locale } from '$lib/i18n'
  import { addToast } from '$lib/stores/toast'
  import { undoOperation } from '$lib/components/list/undoToast'
  import { historyAction, historyDays, historyStatus, type HistoryEntry, type HistoryStatus } from '$lib/undoHistory'
  // @ts-ignore - wailsjs path
  import { GetUndoHistory } from '../../../../wailsjs/go/app/App.js'
  // @ts-ignore - wailsjs runtime
  import { EventsOn } from '../../../../wailsjs/runtime/runtime'

  let { open = $bindable(false) } = $props<{ open?: boolean }>()
  let entries = $state<HistoryEntry[]>([])
  let loading = $state(false)
  let error = $state(false)
  let busyIds = $state<string[]>([])
  let onlyUndoable = $state(false)
  let openRuns = $state<string[]>([])
  let refreshQueued = false

  const shown = $derived(onlyUndoable ? entries.filter(entry => historyStatus(entry) === 'undoable') : entries)
  const days = $derived(historyDays(shown))

  const STATUS_ICON: Record<HistoryStatus, string> = {
    undoable: '',
    undone: 'lucide:undo-2',
    changed: 'lucide:layers',
    expired: 'lucide:hourglass',
    unknown: 'lucide:circle-alert',
    unavailable: 'lucide:ban',
  }

  function titleFor(entry: HistoryEntry): string {
    const { key, folder, inbox } = historyAction(entry)
    if (!key) return entry.description || entry.action
    return $_(key, { values: { folder: inbox ? $_('sidebar.inbox') : folder ?? '' } })
  }

  /** The first mail by name. */
  function mailLine(entry: HistoryEntry): string {
    const first = entry.mails?.[0]
    if (!first) return entry.messageCount > 0 ? $_('undoHistory.messages', { values: { count: entry.messageCount } }) : ''
    return [first.from, first.subject || $_('viewer.noSubject')].filter(Boolean).join(' · ')
  }

  async function refresh() {
    if (loading) {
      refreshQueued = true
      return
    }
    loading = true
    error = false
    try {
      entries = (await GetUndoHistory(100) ?? []) as HistoryEntry[]
    } catch (err) {
      console.error('Failed to load undo history:', err)
      error = true
    } finally {
      loading = false
      if (refreshQueued) {
        refreshQueued = false
        void refresh()
      }
    }
  }

  async function undo(entry: HistoryEntry) {
    if (busyIds.includes(entry.operationId)) return
    busyIds = [...busyIds, entry.operationId]
    try {
      await undoOperation(entry.operationId)
      addToast({ type: 'success', message: $_('toast.undone', { values: { description: titleFor(entry) } }) })
    } catch (err) {
      console.error('Undo history action failed:', err)
      addToast({ type: 'error', message: $_('toast.undoFailed') })
    } finally {
      // Undoing one can make an older one possible again, so all are read anew.
      await refresh()
      busyIds = busyIds.filter(id => id !== entry.operationId)
    }
  }

  function dayLabel(date: Date): string {
    if (Number.isNaN(date.getTime())) return ''
    const today = new Date()
    const daysAgo = Math.round((new Date(today.getFullYear(), today.getMonth(), today.getDate()).getTime() - new Date(date.getFullYear(), date.getMonth(), date.getDate()).getTime()) / 86_400_000)
    if (daysAgo === 0) return $_('inbox.today')
    if (daysAgo === 1) return $_('inbox.yesterday')
    return date.toLocaleDateString($locale || undefined, { weekday: 'long', day: 'numeric', month: 'long' })
  }

  function clock(value: string): string {
    const date = new Date(value)
    return Number.isNaN(date.getTime()) ? '' : date.toLocaleTimeString($locale || undefined, { hour: '2-digit', minute: '2-digit' })
  }

  function remainingLabel(value: string): string {
    const expires = new Date(value).getTime()
    if (Number.isNaN(expires)) return ''
    const minutes = Math.max(0, Math.ceil((expires - Date.now()) / 60_000))
    if (minutes < 60) return $_('undoHistory.minutesLeft', { values: { count: minutes } })
    return $_('undoHistory.hoursLeft', { values: { count: Math.ceil(minutes / 60) } })
  }

  function toggleRun(id: string) {
    openRuns = openRuns.includes(id) ? openRuns.filter(item => item !== id) : [...openRuns, id]
  }

  // The menu, the palette and the button open it from outside, where onOpenChange is silent.
  $effect(() => { if (open) untrack(() => void refresh()) })

  onMount(() => {
    const offs = [
      EventsOn('undo:history-changed', () => { if (open) void refresh() }),
      EventsOn('undo:completed', () => { if (open) void refresh() }),
    ]
    return () => { for (const off of offs) off?.() }
  })
</script>

{#snippet row(entry: HistoryEntry, inRun: boolean)}
  {@const status = historyStatus(entry)}
  {@const mails = mailLine(entry)}
  <li class="flex items-center gap-3 px-5 py-2.5 {inRun ? 'pl-12' : ''}" data-history-entry={entry.operationId} data-status={status}>
    {#if !inRun}
      <Icon icon={historyAction(entry).icon} class="h-4 w-4 shrink-0 text-muted-foreground" aria-hidden="true" />
    {/if}
    <div class="min-w-0 flex-1">
      {#if !inRun}
        <p class="truncate text-sm font-medium {status === 'undone' ? 'line-through' : ''}" title={titleFor(entry)}>{titleFor(entry)}</p>
      {/if}
      <p class="flex gap-1.5 text-xs text-muted-foreground">
        <time class="shrink-0 tabular-nums" datetime={entry.createdAt}>{clock(entry.createdAt)}</time>
        <span class="truncate" title={(entry.mails ?? []).map(mail => `${mail.from} · ${mail.subject}`).join('\n') || undefined}>{mails}</span>
        {#if entry.mails?.length && entry.messageCount > 1}
          <span class="shrink-0">{$_('undoHistory.more', { values: { count: entry.messageCount - 1 } })}</span>
        {/if}
      </p>
    </div>
    {#if status === 'undoable'}
      <button
        type="button"
        class="inline-flex shrink-0 items-center gap-1.5 rounded-md border border-border px-2.5 py-1 text-sm hover:bg-muted disabled:opacity-50"
        title={remainingLabel(entry.expiresAt)}
        aria-label={`${$_('undoHistory.undo')}: ${titleFor(entry)}, ${mails}`}
        disabled={busyIds.length > 0}
        onclick={() => void undo(entry)}
      >
        <Icon icon={busyIds.includes(entry.operationId) ? 'lucide:loader-circle' : 'lucide:undo-2'} class="h-4 w-4 {busyIds.includes(entry.operationId) ? 'animate-spin' : ''}" />
        {$_('undoHistory.undo')}
      </button>
    {:else}
      <span class="inline-flex shrink-0 items-center gap-1.5 text-xs text-muted-foreground" title={$_(`undoHistory.why.${status}`)}>
        <Icon icon={STATUS_ICON[status]} class="h-3.5 w-3.5" aria-hidden="true" />
        {$_(`undoHistory.status.${status}`)}
        <span class="sr-only">. {$_(`undoHistory.why.${status}`)}</span>
      </span>
    {/if}
  </li>
{/snippet}

<Dialog.Root bind:open>
  <Dialog.Content class="ml-auto flex h-full max-w-md flex-col gap-0 self-stretch overflow-hidden border-y-0 border-r-0 p-0 sm:rounded-none">
    <Dialog.Header class="border-b border-border px-5 pb-4 pt-5">
      <Dialog.Title>{$_('undoHistory.title')}</Dialog.Title>
      <Dialog.Description>{$_('undoHistory.description')}</Dialog.Description>
      <div class="!mt-3 inline-flex self-start rounded-md border border-border p-0.5" role="group" aria-label={$_('undoHistory.filter')}>
        {#each [false, true] as only (only)}
          <button
            type="button"
            class="rounded px-3 py-1 text-sm {onlyUndoable === only ? 'bg-primary text-primary-foreground' : 'hover:bg-muted'}"
            aria-pressed={onlyUndoable === only}
            onclick={() => { onlyUndoable = only }}
          >{$_(only ? 'undoHistory.filterUndoable' : 'undoHistory.filterAll')}</button>
        {/each}
      </div>
    </Dialog.Header>

    <div class="min-h-0 flex-1 overflow-y-auto pb-4 scrollbar-thin" aria-live="polite" aria-busy={loading}>
      {#if error}
        <div class="px-5 py-8 text-center">
          <p class="text-sm text-destructive">{$_('undoHistory.loadFailed')}</p>
          <button type="button" class="mt-3 text-sm text-primary hover:underline" onclick={() => void refresh()}>{$_('undoHistory.retry')}</button>
        </div>
      {:else if loading && entries.length === 0}
        <p class="px-5 py-8 text-center text-sm text-muted-foreground">{$_('undoHistory.loading')}</p>
      {:else if shown.length === 0}
        <p class="px-5 py-8 text-center text-sm text-muted-foreground">{$_(onlyUndoable ? 'undoHistory.emptyUndoable' : 'undoHistory.empty')}</p>
      {:else}
        {#each days as day (day.key)}
          <section>
            <h3 class="sticky top-0 z-[1] bg-background px-5 pb-1 pt-4 text-xs font-semibold text-muted-foreground">{dayLabel(day.date)}</h3>
            <ol>
              {#each day.rows as item (item.id)}
                {#if item.kind === 'entry'}
                  {@render row(item.entry, false)}
                {:else}
                  {@const expanded = openRuns.includes(item.id)}
                  <li>
                    <button type="button" class="flex w-full items-center gap-3 px-5 py-2.5 text-left hover:bg-muted" aria-expanded={expanded} onclick={() => toggleRun(item.id)}>
                      <Icon icon={historyAction(item.entries[0]).icon} class="h-4 w-4 shrink-0 text-muted-foreground" aria-hidden="true" />
                      <span class="min-w-0 flex-1">
                        <span class="block truncate text-sm font-medium">{titleFor(item.entries[0])}</span>
                        <span class="block text-xs tabular-nums text-muted-foreground">{clock(item.entries[item.entries.length - 1].createdAt)}–{clock(item.entries[0].createdAt)} · {$_('undoHistory.times', { values: { count: item.entries.length } })}</span>
                      </span>
                      <Icon icon={expanded ? 'lucide:chevron-down' : 'lucide:chevron-right'} class="h-4 w-4 shrink-0 text-muted-foreground" aria-hidden="true" />
                    </button>
                    {#if expanded}
                      <ol>{#each item.entries as entry (entry.operationId)}{@render row(entry, true)}{/each}</ol>
                    {/if}
                  </li>
                {/if}
              {/each}
            </ol>
          </section>
        {/each}
      {/if}
    </div>
  </Dialog.Content>
</Dialog.Root>
