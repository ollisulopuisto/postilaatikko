<script lang="ts">
  // Over the list when it shows all mail with one person.
  import Icon from '@iconify/svelte'
  import { _ } from '$lib/i18n'
  import Avatar from '$lib/components/kit/Avatar.svelte'
  import type { Person } from './personRows'

  interface Props {
    person: Person
    /** null while the first answer is on its way. */
    conversationCount: number | null
    tab: 'threads' | 'files'
    onTab: (tab: 'threads' | 'files') => void
    onClose: () => void
  }
  let { person, conversationCount, tab, onTab, onClose }: Props = $props()
</script>

<section class="shrink-0 space-y-2 border-b border-border p-3" aria-label={$_('person.mailWith', { values: { name: person.name || person.email } })}>
  <div class="flex min-w-0 items-center gap-3">
    <Avatar email={person.email} name={person.name} size={32} />
    <div class="min-w-0 flex-1">
      <h2 class="truncate text-sm font-semibold">{person.name || person.email}</h2>
      <p class="truncate text-xs text-muted-foreground"><span title={person.email}>{person.email}</span> · <span role="status">{conversationCount === null ? $_('searchUI.searching') : $_('person.threadCount', { values: { count: conversationCount } })}</span></p>
    </div>
    <button type="button" class="shrink-0 rounded-md p-2 text-muted-foreground hover:bg-muted focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring" aria-label={$_('person.close')} title={$_('person.close')} onclick={onClose}><Icon icon="lucide:x" class="h-4 w-4" /></button>
  </div>
  <div class="flex gap-1 rounded-lg bg-muted/40 p-1" role="group" aria-label={$_('person.show')}>
    {#each [['threads', 'person.threads'], ['files', 'person.files']] as const as [value, label] (value)}
      <button type="button" aria-pressed={tab === value} class="flex-1 rounded-md px-2 py-1 text-sm focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring {tab === value ? 'bg-background font-medium text-foreground shadow-sm' : 'text-muted-foreground hover:text-foreground'}" onclick={() => onTab(value)}>{$_(label)}</button>
    {/each}
  </div>
</section>
