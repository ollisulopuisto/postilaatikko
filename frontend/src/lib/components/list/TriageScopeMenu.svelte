<script lang="ts">
  // All folders scope token (#448): which accounts, and whether to leave out
  // the folders the user marked as notifications.
  import { DropdownMenu } from 'bits-ui'
  import Icon from '@iconify/svelte'
  import { _ } from '$lib/i18n'
  import { accountStore } from '$lib/stores/accounts.svelte'
  import type { TriageScope } from '$lib/list/triageScope'
  import NotificationFoldersDialog from './NotificationFoldersDialog.svelte'

  let { scope, onChange, onFoldersSaved }: { scope: TriageScope; onChange: (scope: TriageScope) => void; onFoldersSaved?: () => void } = $props()
  let pickerOpen = $state(false)

  const accountName = $derived(
    scope.accountId
      ? (accountStore.accounts.find(item => item.account.id === scope.accountId)?.account.name
        || accountStore.accounts.find(item => item.account.id === scope.accountId)?.account.email
        || $_('triageScope.allAccounts'))
      : $_('triageScope.allAccounts'),
  )
  const label = $derived(scope.quiet ? $_('triageScope.labelQuiet', { values: { scope: accountName } }) : accountName)
  const itemClass = 'relative flex cursor-default select-none items-center rounded-sm px-2 py-1.5 text-sm outline-none focus:bg-accent focus:text-accent-foreground'
</script>

<DropdownMenu.Root>
  <DropdownMenu.Trigger
    class="inline-flex min-w-0 max-w-full items-center gap-1 rounded-md bg-primary/15 px-2 py-0.5 text-xs font-semibold text-primary focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
    aria-label={`${$_('triageScope.title')}: ${label}`}
  >
    <span class="truncate">{label}</span>
    <Icon icon="lucide:chevron-down" class="h-3.5 w-3.5 shrink-0" />
  </DropdownMenu.Trigger>
  <DropdownMenu.Portal>
    <DropdownMenu.Content side="bottom" align="start" sideOffset={4} class="z-50 min-w-[220px] rounded-md border bg-popover p-1 text-popover-foreground shadow-md">
      <DropdownMenu.Item class={itemClass} onSelect={() => onChange({ ...scope, accountId: '' })}>
        <Icon icon="lucide:check" class="mr-2 h-4 w-4 {scope.accountId ? 'invisible' : ''}" />{$_('triageScope.allAccounts')}
      </DropdownMenu.Item>
      {#each accountStore.accounts.filter(item => item.account.enabled !== false) as item (item.account.id)}
        <DropdownMenu.Item class={itemClass} onSelect={() => onChange({ ...scope, accountId: item.account.id })}>
          <Icon icon="lucide:check" class="mr-2 h-4 w-4 {scope.accountId === item.account.id ? '' : 'invisible'}" />{item.account.name || item.account.email}
        </DropdownMenu.Item>
      {/each}
      <DropdownMenu.Separator class="-mx-1 my-1 h-px bg-border" />
      <DropdownMenu.CheckboxItem class={itemClass} checked={scope.quiet} onCheckedChange={(checked) => onChange({ ...scope, quiet: checked === true })}>
        <Icon icon="lucide:check" class="mr-2 h-4 w-4 {scope.quiet ? '' : 'invisible'}" />{$_('triageScope.quiet')}
      </DropdownMenu.CheckboxItem>
      <DropdownMenu.Item class="{itemClass} pl-8 text-xs text-primary" onSelect={() => (pickerOpen = true)}>
        {$_('triageScope.chooseFolders')}
      </DropdownMenu.Item>
    </DropdownMenu.Content>
  </DropdownMenu.Portal>
</DropdownMenu.Root>

<NotificationFoldersDialog bind:open={pickerOpen} onSaved={() => { if (scope.quiet) onFoldersSaved?.() }} />
