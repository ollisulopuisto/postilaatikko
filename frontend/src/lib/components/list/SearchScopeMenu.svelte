<script lang="ts">
  // The first thing in the search field: where the search looks. A folder
  // search can widen to all mail; all mail can narrow to one account.
  import Icon from '@iconify/svelte'
  import { DropdownMenu } from 'bits-ui'
  import { _ } from '$lib/i18n'
  import { accountStore } from '$lib/stores/accounts.svelte'

  interface Props {
    allMailSearch: boolean
    folderName: string
    /** The one account an all-mail search is limited to, or ''. */
    accountId: string
    onAccount: (accountId: string) => void
    onAllMail: () => void
  }
  let { allMailSearch, folderName, accountId, onAccount, onAllMail }: Props = $props()

  const scope = $derived.by(() => {
    if (!allMailSearch) return folderName
    if (!accountId) return $_('searchUI.allMail')
    return accountStore.accounts.find(item => item.account.id === accountId)?.account.name || $_('searchUI.selectedScope')
  })
</script>

<DropdownMenu.Root>
  <DropdownMenu.Trigger class="inline-flex max-w-[45%] shrink-0 items-center gap-1 rounded-md bg-primary/15 px-2 py-1 text-xs font-semibold text-primary focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring" aria-label={`${$_('searchUI.scope')}: ${scope}`}>
    <span class="truncate">{scope}</span>
    <Icon icon="lucide:chevron-down" class="h-3.5 w-3.5 shrink-0" />
  </DropdownMenu.Trigger>
  <DropdownMenu.Portal>
    <DropdownMenu.Content side="bottom" align="start" sideOffset={4} class="z-50 min-w-[200px] rounded-md border bg-popover p-1 text-popover-foreground shadow-md">
      {#if !allMailSearch}
        <DropdownMenu.Item class="relative flex cursor-default select-none items-center rounded-sm px-2 py-1.5 text-sm outline-none focus:bg-accent focus:text-accent-foreground">
          <Icon icon="lucide:check" class="mr-2 h-4 w-4" />{folderName}
        </DropdownMenu.Item>
        <DropdownMenu.Item onSelect={() => onAllMail()} class="relative flex cursor-default select-none items-center rounded-sm px-2 py-1.5 text-sm outline-none focus:bg-accent focus:text-accent-foreground">
          <Icon icon="lucide:check" class="mr-2 h-4 w-4 invisible" />{$_('searchUI.allMail')}
        </DropdownMenu.Item>
      {:else}
        <DropdownMenu.Item onSelect={() => onAccount('')} class="relative flex cursor-default select-none items-center rounded-sm px-2 py-1.5 text-sm outline-none focus:bg-accent focus:text-accent-foreground">
          <Icon icon="lucide:check" class="mr-2 h-4 w-4 {accountId ? 'invisible' : ''}" />{$_('searchUI.allMail')}
        </DropdownMenu.Item>
        {#each accountStore.accounts as item (item.account.id)}
          <DropdownMenu.Item onSelect={() => onAccount(item.account.id)} class="relative flex cursor-default select-none items-center rounded-sm px-2 py-1.5 text-sm outline-none focus:bg-accent focus:text-accent-foreground">
            <Icon icon="lucide:check" class="mr-2 h-4 w-4 {accountId === item.account.id ? '' : 'invisible'}" />{item.account.name || item.account.email}
          </DropdownMenu.Item>
        {/each}
      {/if}
    </DropdownMenu.Content>
  </DropdownMenu.Portal>
</DropdownMenu.Root>
