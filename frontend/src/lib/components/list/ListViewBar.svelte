<script lang="ts">
  // The bar under the list header: which messages (⌘D), how they are grouped
  // (⌘⇧D), the rarer filters and a help card. It only shows and asks; the list
  // decides.
  import Icon from '@iconify/svelte'
  import { DropdownMenu } from 'bits-ui'
  import { _ } from '$lib/i18n'
  import { formatShortcut, withShortcut } from '$lib/keyboard/format'
  import type { InboxDisplayMode } from '$lib/stores/inboxDisplay.svelte'

  interface Props {
    filterMode: string
    counts: { unread: number | null; readLater: number | null }
    groupingMode: InboxDisplayMode
    /** One of the views on the bar: '', 'unread' or 'readLater'. */
    onView: (mode: string) => void
    /** One of the filters in the menu, or '' for none. */
    onFilter: (mode: string) => void
    onToggleGrouping: () => void
  }
  let { filterMode, counts, groupingMode, onView, onFilter, onToggleGrouping }: Props = $props()

  const triageSegments = $derived([
    { value: '', label: $_('triage.all'), shortcut: 'list.filterAll', active: !filterMode || (filterMode !== 'unread' && filterMode !== 'readLater'), count: null as number | null },
    { value: 'unread', label: $_('messageList.filterUnread'), shortcut: 'list.filterUnread', active: filterMode === 'unread', count: counts.unread },
    { value: 'readLater', label: $_('messageList.filterNeedsMe'), shortcut: 'list.filterReadLater', active: filterMode === 'readLater', count: counts.readLater },
  ])
  const extraFilterOptions = $derived([
    { value: 'starred', label: $_('messageList.filterStarred') },
    { value: 'attachments', label: $_('messageList.filterAttachments') },
  ])
  const extraFilterLabel = $derived(extraFilterOptions.find(option => option.value === filterMode)?.label)

  const inboxDisplayOptions = $derived<Array<{ id: InboxDisplayMode; label: string; description: string; icon: string }>>([
    { id: 'categories', label: $_('listHeader.bySender'), description: $_('inbox.categoriesDescription'), icon: 'lucide:users-round' },
    { id: 'chronological', label: $_('listHeader.byDay'), description: $_('inbox.chronologicalDescription'), icon: 'lucide:calendar' },
  ])
  const inboxDisplayLabel = $derived(inboxDisplayOptions.find(option => option.id === groupingMode)?.label ?? $_('inbox.categories'))
</script>

<!-- #448 header: which messages (⌘D, the main control), then how they are
     grouped (⌘⇧D, a quiet link). Extra filters and the help card follow. -->
<div class="border-b border-border px-4 pb-2 pt-3" aria-label={$_('messageList.quickFilters')}>
  <div class="flex gap-1 rounded-[10px] p-0.5 ring-1 ring-inset ring-border" role="group" aria-label={withShortcut($_('listHeader.show'), 'list.triageCycle')} data-list-view-bar>
    {#each triageSegments as segment (segment.value)}
      <button
        type="button"
        class="min-w-0 flex-auto truncate rounded-[7px] px-1.5 py-1.5 text-[13px] transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring {segment.active ? 'bg-foreground/10 font-semibold text-foreground' : 'text-muted-foreground hover:bg-muted hover:text-foreground'}"
        aria-pressed={segment.active}
        title={withShortcut(segment.count ? `${segment.label} · ${segment.count}` : segment.label, segment.shortcut)}
        aria-label={segment.count ? `${segment.label}, ${segment.count}` : segment.label}
        onclick={() => onView(segment.value)}
      >{segment.label}{#if segment.count}<span class="ml-1.5 text-[11px] font-normal tabular-nums opacity-75" data-view-count={segment.value} aria-hidden="true">{segment.count}</span>{/if}</button>
    {/each}
  </div>
  <div class="mt-1.5 flex h-6 min-w-0 items-center gap-2">
    <button
      type="button"
      class="inline-flex min-w-0 items-center gap-1.5 rounded text-xs text-muted-foreground hover:text-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
      data-list-grouping
      data-native-action="list.group"
      title={withShortcut($_('listHeader.groupingHint'), 'list.groupToggle')}
      aria-label={`${$_('listHeader.grouping')}: ${inboxDisplayLabel}`}
      onclick={onToggleGrouping}
    >
      <Icon icon={groupingMode === 'categories' ? 'lucide:users-round' : 'lucide:calendar'} class="h-3.5 w-3.5 shrink-0" />
      <span class="truncate">{inboxDisplayLabel}</span>
      <Icon icon="lucide:chevron-down" class="h-3.5 w-3.5 shrink-0" />
    </button>
    {#if extraFilterLabel}
      <span class="inline-flex h-6 items-center rounded-md bg-primary/15 pl-2 text-xs text-primary">
        {extraFilterLabel}
        <button
          type="button"
          class="rounded-md p-0.5 hover:bg-muted/60 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
          aria-label={$_('messageList.clearFilter')}
          title={$_('messageList.clearFilter')}
          onclick={() => onFilter('')}
        ><Icon icon="lucide:x" class="h-3.5 w-3.5" /></button>
      </span>
    {/if}
    <div class="-mr-1 ml-auto flex shrink-0 items-center gap-0.5">
      <DropdownMenu.Root>
        <DropdownMenu.Trigger
          class="rounded p-1 text-muted-foreground hover:bg-muted hover:text-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring {extraFilterLabel ? 'text-primary' : ''}"
          data-native-action="list.filters"
          aria-label={$_('listHeader.moreFilters')}
          title={$_('listHeader.moreFilters')}
        ><Icon icon="lucide:list-filter" class="h-4 w-4" /></DropdownMenu.Trigger>
        <DropdownMenu.Portal>
          <DropdownMenu.Content side="bottom" align="end" sideOffset={4} class="z-50 min-w-[180px] rounded-md border bg-popover p-1 text-popover-foreground shadow-md">
            {#each extraFilterOptions as opt (opt.value)}
              <DropdownMenu.Item
                onSelect={() => onFilter(filterMode === opt.value ? '' : opt.value)}
                class="relative flex cursor-default select-none items-center rounded-sm px-2 py-1.5 text-sm outline-none focus:bg-accent focus:text-accent-foreground"
              >
                <Icon icon="lucide:check" class="mr-2 h-4 w-4 {filterMode === opt.value ? '' : 'invisible'}" />
                {opt.label}
              </DropdownMenu.Item>
            {/each}
          </DropdownMenu.Content>
        </DropdownMenu.Portal>
      </DropdownMenu.Root>
      <DropdownMenu.Root>
        <DropdownMenu.Trigger
          class="rounded p-1 text-muted-foreground hover:bg-muted hover:text-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
          aria-label={$_('listHeader.help')}
          title={$_('listHeader.help')}
        ><Icon icon="lucide:info" class="h-4 w-4" /></DropdownMenu.Trigger>
        <DropdownMenu.Portal>
          <DropdownMenu.Content side="bottom" align="end" sideOffset={4} class="z-50 w-[300px] space-y-2 rounded-md border bg-popover p-3 text-xs text-popover-foreground shadow-md">
            <p class="text-sm font-semibold">{$_('listHeader.show')}</p>
            {#each triageSegments as segment (segment.value)}
              <p class="flex justify-between gap-2"><span>{segment.label}</span><kbd class="text-muted-foreground">{formatShortcut(segment.shortcut)}</kbd></p>
            {/each}
            <p class="flex justify-between gap-2 text-muted-foreground"><span>{$_('listHeader.cycle')}</span><kbd>{formatShortcut('list.triageCycle')}</kbd></p>
            <div class="h-px bg-border"></div>
            <p class="text-sm font-semibold">{$_('listHeader.grouping')}</p>
            {#each inboxDisplayOptions as option (option.id)}
              <p><span class="font-medium">{option.label}</span> – <span class="text-muted-foreground">{option.description}</span></p>
            {/each}
            <p class="flex justify-between gap-2 text-muted-foreground"><span>{$_('listHeader.switch')}</span><kbd>{formatShortcut('list.groupToggle')}</kbd></p>
            <div class="h-px bg-border"></div>
            <p class="text-muted-foreground">{$_('listHeader.appliesEverywhere')}</p>
          </DropdownMenu.Content>
        </DropdownMenu.Portal>
      </DropdownMenu.Root>
    </div>
  </div>
</div>
