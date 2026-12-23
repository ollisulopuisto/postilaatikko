<script lang="ts">
  // Fail state for the message list and search. Calm, not alarming: most
  // failures are a busy or briefly unreachable mailbox service that recovers
  // on its own, so the list keeps retrying and says when it will try again.
  // With earlier messages on screen it shows a slim banner above them
  // (compact) instead of replacing the list.
  import Icon from '@iconify/svelte'
  import { Button } from '$lib/components/ui/button'
  import { _ } from '$lib/i18n'
  import type { LoadFailureKind } from '$lib/list/loadFailure'

  interface Props {
    kind: LoadFailureKind
    context?: 'list' | 'search'
    compact?: boolean
    retryInSeconds?: number | null
    retrying?: boolean
    onRetry: () => void
  }

  let { kind, context = 'list', compact = false, retryInSeconds = null, retrying = false, onRetry }: Props = $props()

  const icon = $derived(kind === 'timeout' ? 'lucide:hourglass' : kind === 'unreachable' ? 'lucide:cloud-off' : 'lucide:refresh-cw')
  const title = $derived(
    context === 'search'
      ? kind === 'timeout' ? $_('viewer.searchTimedOut') : kind === 'unreachable' ? $_('viewer.searchHelperUnreachable') : $_('messageList.loadErrorOtherTitle')
      : kind === 'timeout' ? $_('messageList.loadErrorTimeoutTitle') : kind === 'unreachable' ? $_('messageList.loadErrorUnreachableTitle') : $_('messageList.loadErrorOtherTitle')
  )
  const body = $derived(
    context === 'search'
      ? ''
      : kind === 'timeout' ? $_('messageList.loadErrorTimeoutBody') : kind === 'unreachable' ? $_('messageList.loadErrorUnreachableBody') : ''
  )
</script>

{#if compact}
  <div data-list-load-error role="status" class="mx-2 mt-2 flex items-center gap-2 rounded-md border border-border bg-muted/50 px-3 py-2 text-xs text-muted-foreground">
    <Icon {icon} class="h-4 w-4 shrink-0" aria-hidden="true" />
    <span class="min-w-0 flex-1">
      <span class="block">{$_('messageList.loadErrorStale')}</span>
      {#if retryInSeconds}<span class="block opacity-80">{$_('messageList.loadErrorAutoRetry', { values: { seconds: retryInSeconds } })}</span>{/if}
    </span>
    <button type="button" class="shrink-0 rounded px-1 font-medium text-primary hover:underline focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring disabled:opacity-50" onclick={onRetry} disabled={retrying}>
      {$_('messageList.tryAgain')}
    </button>
  </div>
{:else}
  <div data-list-load-error role="status" class="flex flex-col items-center justify-center gap-3 px-6 py-12 text-center">
    <div class="flex h-12 w-12 items-center justify-center rounded-full bg-muted">
      <Icon {icon} class="h-6 w-6 text-muted-foreground" aria-hidden="true" />
    </div>
    <div class="max-w-[18rem] space-y-1">
      <p class="text-sm font-medium text-foreground">{title}</p>
      {#if body}<p class="text-xs leading-relaxed text-muted-foreground">{body}</p>{/if}
    </div>
    <Button variant="outline" size="sm" onclick={onRetry} disabled={retrying}>
      {#if retrying}<Icon icon="lucide:loader-circle" class="mr-1 h-4 w-4 animate-spin" aria-hidden="true" />{/if}
      {$_('messageList.tryAgain')}
    </Button>
    {#if retryInSeconds}
      <p class="text-xs text-muted-foreground" aria-live="polite">{$_('messageList.loadErrorAutoRetry', { values: { seconds: retryInSeconds } })}</p>
    {/if}
  </div>
{/if}
