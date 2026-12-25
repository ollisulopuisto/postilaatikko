<script lang="ts">
  // The attachments in the mail between you and one person. What is already
  // downloaded shows at once; the names of the rest come from the mail
  // provider, a page at a time. No file is downloaded from here.
  import { shownName } from '$lib/utils/shownName'
  import { tick } from 'svelte'
  import Icon from '@iconify/svelte'
  import { GetPersonAttachments } from '../../../../wailsjs/go/app/App'
  // @ts-ignore - wailsjs path
  import type { message } from '../../../../wailsjs/go/models'
  import { formatFileSize } from '../composer/composerUtils'
  import { formatRelativeDate } from '$lib/utils/date'
  import { _ } from '$lib/i18n'
  import { mergeAttachments, fileTile, attachmentKey } from './personAttachments'

  interface Props {
    email: string
    /** The message whose attachment was opened last. */
    openMessageId?: string
    onOpen: (item: message.PersonAttachment) => void
  }
  let { email, openMessageId = '', onOpen }: Props = $props()

  let items = $state<message.PersonAttachment[]>([])
  let pending = $state(0)
  let cursor = $state('')
  let issues = $state<message.PersonIssue[]>([])
  let loading = $state(false)
  let failed = $state(false)
  let active = $state(0)
  let container = $state<HTMLElement | null>(null)
  let generation = 0

  $effect(() => { void load(email) })

  async function load(address: string) {
    const mine = ++generation
    items = []; pending = 0; cursor = ''; issues = []; active = 0
    loading = true; failed = false
    try {
      const known = await GetPersonAttachments(address, '', false)
      if (mine !== generation) return
      items = known.items || []
      pending = known.pending
      const all = await GetPersonAttachments(address, '', true)
      if (mine !== generation) return
      take(all)
      pending = all.pending
      issues = all.issues || []
    } catch (err) {
      if (mine !== generation) return
      console.error('Failed to list attachments:', err)
      failed = true
    } finally {
      if (mine === generation) loading = false
    }
  }

  async function loadMore() {
    if (loading || !cursor) return
    const mine = generation
    loading = true; failed = false
    try {
      const page = await GetPersonAttachments(email, cursor, true)
      if (mine !== generation) return
      take(page)
      issues = page.issues || []
    } catch (err) {
      if (mine !== generation) return
      console.error('Failed to list more attachments:', err)
      failed = true
    } finally {
      if (mine === generation) loading = false
    }
  }

  // The active row stays on its file while others arrive around it.
  function take(page: message.PersonAttachments) {
    const current = items[active] && attachmentKey(items[active])
    items = mergeAttachments(items, page.items || [])
    cursor = page.cursor || ''
    active = Math.max(0, items.findIndex(item => attachmentKey(item) === current))
  }

  /** Moves the active row; used by the list's keyboard commands. */
  export async function move(step: number) {
    if (!items.length) return
    active = Math.min(items.length - 1, Math.max(0, active + step))
    await tick()
    container?.querySelectorAll('[data-person-file]')[active]?.scrollIntoView({ block: 'nearest' })
  }
  export function openActive() {
    if (items[active]) onOpen(items[active])
  }
</script>

<div bind:this={container} class="p-1" aria-busy={loading}>
  {#each items as item, index (attachmentKey(item))}
    <button
      type="button"
      data-person-file
      class="grid w-full grid-cols-[2.5rem_minmax(0,1fr)] items-center gap-3 rounded-md px-3 py-2 text-left focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring {index === active ? 'bg-accent text-accent-foreground' : 'hover:bg-muted/50'}"
      aria-current={openMessageId === item.messageId ? 'true' : undefined}
      onfocus={() => active = index}
      onclick={() => { active = index; onOpen(item) }}
    >
      <span class="grid h-8 place-items-center rounded-md bg-muted text-[11px] font-semibold text-muted-foreground" aria-hidden="true">
        {#if fileTile(item.filename)}{fileTile(item.filename)}{:else}<Icon icon="lucide:file" class="h-4 w-4" />{/if}
      </span>
      <span class="min-w-0">
        <span class="block truncate text-sm font-medium">{shownName(item.filename)}</span>
        <span class="block truncate text-xs text-muted-foreground">{formatFileSize(item.size)} · {formatRelativeDate(new Date(item.date))} · {item.subject || $_('viewer.noSubject')}</span>
      </span>
    </button>
  {/each}

  <div class="px-3 py-2 text-xs text-muted-foreground" role="status">
    {#if loading}
      <span class="inline-flex items-center gap-2"><Icon icon="lucide:loader-circle" class="h-4 w-4 animate-spin" />{$_('person.findingFiles')}</span>
    {:else if failed}
      <span>{$_('person.filesFailed')}</span>
      <button type="button" class="ml-1 text-primary hover:underline" onclick={() => items.length && cursor ? loadMore() : load(email)}>{$_('common.retry')}</button>
    {:else}
      {#if !items.length && !issues.length && !pending}<p>{$_('person.noFiles')}</p>{/if}
      {#each issues as issue (issue.accountName)}
        <p>{$_(issue.reauthorize ? 'person.accountNeedsSignIn' : 'person.accountFailed', { values: { account: issue.accountName } })}</p>
      {/each}
      {#if pending}<p>{$_('person.unknownFiles', { values: { count: pending } })}</p>{/if}
    {/if}
  </div>
  {#if cursor && !loading}
    <div class="flex justify-center pb-3">
      <button type="button" class="rounded px-2 py-1 text-sm text-primary hover:underline focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring" onclick={loadMore}>{$_('person.moreFiles')}</button>
    </div>
  {/if}
</div>
