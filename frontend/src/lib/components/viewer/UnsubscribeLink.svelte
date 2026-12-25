<script lang="ts" module>
  import { SvelteSet } from 'svelte/reactivity'
  // Lists the user has asked to leave in this session, by message. A message
  // that is drawn again must not offer the same request twice.
  const sent = new SvelteSet<string>()
</script>

<script lang="ts">
  // Leaving a mailing list from its mail. Shown only when the mail says how;
  // nothing is sent before the click.
  import Icon from '@iconify/svelte'
  import { GetInboxIDsFromSameSender, GetUnsubscribe, OpenURL, Unsubscribe } from '../../../../wailsjs/go/app/App'
  import type { unsubscribe } from '../../../../wailsjs/go/models'
  import { _ } from '$lib/i18n'
  import { toasts } from '$lib/stores/toast'

  interface Props {
    messageId: string
    accountId: string
    sender: string
    /** The message's To and Cc, as stored: the answer comes from that address. */
    recipients: string
    onArchive: (messageIds: string[]) => void
  }
  let { messageId, accountId, sender, recipients, onArchive }: Props = $props()

  let way = $state.raw<unsubscribe.Way | null>(null)
  let busy = $state(false)

  $effect(() => {
    const id = messageId
    let stale = false
    way = null
    GetUnsubscribe(id)
      .then((found) => { if (!stale) way = found })
      // An older helper cannot answer; then there is simply no link.
      .catch((err: unknown) => console.warn('[UnsubscribeLink]', err))
    return () => { stale = true }
  })

  function openPage(url: string) {
    OpenURL(url).catch((err: unknown) => toasts.error(String(err)))
  }

  async function leave() {
    if (busy || !way) return
    const id = messageId
    const { url } = way
    busy = true
    try {
      const done = await Unsubscribe(accountId, id, recipients)
      if (done.kind === 'page') {
        openPage(done.url ?? '')
        return
      }
      sent.add(id)
      const older = await GetInboxIDsFromSameSender(id).catch(() => [])
      toasts.success($_('viewer.unsubscribeSentTo', { values: { name: sender } }), older?.length
        ? [{ label: $_('viewer.archiveFromSender', { values: { count: older.length } }), onClick: () => onArchive(older) }]
        : undefined)
    } catch (err) {
      console.error('Failed to unsubscribe:', err)
      toasts.error($_('viewer.unsubscribeFailed'), url ? [{ label: $_('viewer.openUnsubscribePage'), onClick: () => openPage(url) }] : undefined)
    } finally {
      busy = false
    }
  }
</script>

{#if sent.has(messageId)}
  <span class="inline-flex shrink-0 items-center gap-1 whitespace-nowrap text-xs text-muted-foreground" role="status">
    <Icon icon="lucide:check" class="h-3.5 w-3.5" />{$_('viewer.unsubscribeSent')}
  </span>
{:else if way?.kind}
  <button type="button" class="shrink-0 whitespace-nowrap rounded text-xs text-primary hover:underline focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring disabled:opacity-50"
    data-unsubscribe disabled={busy} title={$_(`viewer.unsubscribeHow.${way.kind}`, { values: { address: way.address ?? '' } })}
    onkeydown={(event) => event.stopPropagation()}
    onclick={(event) => { event.stopPropagation(); void leave() }}>{$_('viewer.unsubscribe')}</button>
{/if}
