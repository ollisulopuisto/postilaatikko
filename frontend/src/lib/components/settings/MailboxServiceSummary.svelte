<script lang="ts">
  import { onMount } from 'svelte'
  import Icon from '@iconify/svelte'
  import { _ } from '$lib/i18n'
  import { describeMailboxService, type MailboxServiceSummary } from '$lib/settings/mailboxServiceSummary'
  // @ts-ignore - Wails binding path
  import { GetMailboxServiceEndpoint, GetMailboxServiceStatus } from '../../../../wailsjs/go/app/App.js'

  let summary = $state<MailboxServiceSummary | null>(null)
  onMount(async () => {
    let endpoint = ''
    try { endpoint = await GetMailboxServiceEndpoint() } catch { /* shown as this computer */ }
    const connected = await GetMailboxServiceStatus().then((status: { connected?: boolean }) => !!status?.connected, () => false)
    summary = describeMailboxService(endpoint, connected)
  })
</script>

{#if summary}
  <div data-mailbox-service-summary class="flex items-center gap-3 rounded-lg border p-3 {summary.where === 'remote' ? 'border-primary/40 bg-primary/10' : 'border-border bg-muted/40'}" role="status">
    <Icon icon={summary.where === 'remote' ? 'mdi:server-network' : 'mdi:laptop'} class="h-6 w-6 shrink-0 {summary.where === 'remote' ? 'text-primary' : 'text-muted-foreground'}" />
    <div class="min-w-0 flex-1">
      <p class="text-sm font-medium">
        {summary.where === 'remote' ? $_('mailboxServiceSummary.remote', { values: { host: summary.host } }) : $_('mailboxServiceSummary.local')}
      </p>
      <p class="text-xs text-muted-foreground">{summary.where === 'remote' ? $_('mailboxServiceSummary.remoteHelp') : $_('mailboxServiceSummary.localHelp')}</p>
    </div>
    <span class="flex shrink-0 items-center gap-1.5 text-xs {summary.connected ? 'text-green-500' : 'text-destructive'}">
      <span class="h-2 w-2 rounded-full {summary.connected ? 'bg-green-500' : 'bg-destructive'}"></span>
      {summary.connected ? $_('mailboxServiceSummary.connected') : $_('mailboxServiceSummary.disconnected')}
    </span>
  </div>
{/if}
